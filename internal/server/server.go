package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/markusressel/arch-zfs-builder/internal/compat"
	"github.com/markusressel/arch-zfs-builder/internal/config"
	"github.com/markusressel/arch-zfs-builder/internal/history"
	"github.com/markusressel/arch-zfs-builder/internal/k8s"
	"github.com/markusressel/arch-zfs-builder/internal/kernel"
	"github.com/markusressel/arch-zfs-builder/internal/repo"
	"github.com/markusressel/arch-zfs-builder/internal/scheduler"
	"github.com/markusressel/arch-zfs-builder/internal/ui"
	"github.com/markusressel/arch-zfs-builder/internal/zfs"
)

// arch is the only architecture the repository is built for.
const arch = "x86_64"

// Server handles HTTP API, UI, and pacman repository file serving.
type Server struct {
	cfg       *config.Config
	indexer   *repo.Indexer
	k8sClient k8s.K8sClient
	scheduler *scheduler.Scheduler
	compat    *compat.Tracker
	history   *history.Store
	kernels   *kernel.Lister
	zfsLister *zfs.Lister
	mux       *http.ServeMux

	// jobPollInterval and jobWaitTimeout pace waiting for maintenance jobs.
	jobPollInterval time.Duration
	jobWaitTimeout  time.Duration

	// Background work started by requests; cancelled and awaited by Close.
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewServer initializes the HTTP server and routes.
func NewServer(cfg *config.Config, k8sClient k8s.K8sClient) *Server {
	checkDuration, err := time.ParseDuration(cfg.AutoCheckInterval)
	if err != nil {
		checkDuration = 6 * time.Hour
	}

	indexer := repo.NewIndexer(cfg.RepoDir, cfg.RepoName)
	sched := scheduler.NewScheduler(indexer, k8sClient, checkDuration)
	tracker := compat.NewTracker(cfg.RepoDir)
	sched.SetCompat(tracker)

	s := &Server{
		cfg:       cfg,
		indexer:   indexer,
		k8sClient: k8sClient,
		scheduler: sched,
		compat:    tracker,
		history:   history.NewStore(cfg.RepoDir),
		kernels:   kernel.NewLister(),
		zfsLister: zfs.NewLister(),
		mux:       http.NewServeMux(),

		jobPollInterval: 3 * time.Second,
		jobWaitTimeout:  15 * time.Minute,
	}

	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.setupRoutes()
	return s
}

// background runs fn outside of the request, in a goroutine that Close cancels and waits for.
func (s *Server) background(fn func(ctx context.Context)) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		fn(s.ctx)
	}()
}

// observeInBackground lets the compat tracker learn from failed builds right away, so the
// kernel verdict does not wait for the next scheduler run (hours apart). Classification reads
// the build log, so it runs off the request path, on a copy because callers keep using jobs.
func (s *Server) observeInBackground(jobs []k8s.JobSummary) {
	snapshot := append([]k8s.JobSummary(nil), jobs...)
	s.background(func(context.Context) { s.compat.Observe(snapshot) })
}

// Close cancels background work started by requests and waits until it has ended.
func (s *Server) Close() {
	s.cancel()
	s.wg.Wait()
}

func (s *Server) setupRoutes() {
	// 1. Health check
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// 2. UI static files
	uiFileServer := http.FileServer(ui.GetFileSystem())
	s.mux.Handle("GET /ui/", http.StripPrefix("/ui/", uiFileServer))
	s.mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/ui/", http.StatusFound)
			return
		}
		// If path doesn't start with /ui/ or /api/, pass to pacman static file handler
		s.handlePacmanFiles(w, r)
	})

	// 3. JSON API
	s.mux.HandleFunc("GET /api/packages", s.handleAPIPackages)
	s.mux.HandleFunc("DELETE /api/packages/{filename}", s.handleAPIDeletePackage)
	s.mux.HandleFunc("GET /api/builds", s.handleAPIListBuilds)
	s.mux.HandleFunc("POST /api/builds", s.handleAPITriggerBuild)
	s.mux.HandleFunc("DELETE /api/builds", s.handleAPIDeleteFinishedBuilds)
	s.mux.HandleFunc("DELETE /api/builds/{name}", s.handleAPIDeleteBuild)
	s.mux.HandleFunc("GET /api/kernels", s.handleAPIKernels)
	s.mux.HandleFunc("GET /api/zfs-versions", s.handleAPIZfsVersions)
	s.mux.HandleFunc("GET /api/builds/{name}/logs", s.handleAPILogsSSE)
	s.mux.HandleFunc("GET /api/upstream", s.handleAPIUpstreamStatus)
	s.mux.HandleFunc("POST /api/upstream/check", s.handleAPITriggerUpstreamCheck)
	s.mux.HandleFunc("GET /api/settings", s.handleAPIGetSettings)
	s.mux.HandleFunc("POST /api/settings", s.handleAPIUpdateSettings)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	s.mux.ServeHTTP(w, r)
	if !strings.HasSuffix(r.URL.Path, "/logs") { // Don't log endless SSE requests
		log.Printf("%s %s %s (%s)\n", r.Method, r.URL.Path, r.RemoteAddr, time.Since(start))
	}
}

// Start runs the HTTP server.
func (s *Server) Start(ctx context.Context) error {
	srv := &http.Server{
		Addr:    s.cfg.ListenAddr,
		Handler: s,
	}

	// Start background scheduler
	s.scheduler.Start(ctx)

	var metricsSrv *http.Server
	if s.cfg.MetricsAddr != "" {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /metrics", s.handleMetrics)
		metricsSrv = &http.Server{Addr: s.cfg.MetricsAddr, Handler: mux}
		go func() {
			log.Printf("[server] Metrics on %s/metrics\n", s.cfg.MetricsAddr)
			if err := metricsSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Printf("[server] Metrics server failed: %v\n", err)
			}
		}()
	}

	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx)
		if metricsSrv != nil {
			metricsSrv.Shutdown(shutdownCtx)
		}
	}()

	log.Printf("[server] Listening on %s serving repo %s from %s\n", s.cfg.ListenAddr, s.cfg.RepoName, s.cfg.RepoDir)
	log.Printf("[server] Web UI: %s\n", uiURL(s.cfg.ListenAddr))
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	// Requests are drained first, so no new background work starts while closing.
	<-shutdownDone
	s.Close()
	return nil
}

// uiURL turns a listen address such as ":8080" or "0.0.0.0:8080" into a
// clickable URL for the web UI.
func uiURL(listenAddr string) string {
	host, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return "http://" + listenAddr + "/ui/"
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port) + "/ui/"
}

// writeJSON sends v as a JSON response with the given status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("[server] Writing response failed: %v\n", err)
	}
}

// --- Handlers ---

func (s *Server) handleAPIUpstreamStatus(w http.ResponseWriter, r *http.Request) {
	status := s.scheduler.GetStatus()
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleAPITriggerUpstreamCheck(w http.ResponseWriter, r *http.Request) {
	s.background(func(context.Context) { s.scheduler.CheckAllAndTrigger() })
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "check_started"})
}

// settingsResponse is GET /api/settings: the settings plus the state of package signing.
type settingsResponse struct {
	config.SettingsDTO
	Signing signingInfo `json:"signing"`
}

// signingInfo tells clients how to trust the repository. Enabled says the build jobs sign (SIGNING_SECRET is
// set); KeyPath and Fingerprint appear once the index step has published the public key.
type signingInfo struct {
	Enabled     bool   `json:"enabled"`
	KeyPath     string `json:"keyPath,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

func (s *Server) signingInfo() signingInfo {
	info := signingInfo{Enabled: s.cfg.SigningSecret != ""}
	repoName := s.cfg.RepoName
	if fpr, ok := repo.SigningKey(filepath.Join(s.cfg.RepoDir, repoName, arch), repoName); ok && info.Enabled {
		info.KeyPath = "/" + repoName + "/" + arch + "/" + repo.SigningKeyFile(repoName)
		info.Fingerprint = fpr
	}
	return info
}

func (s *Server) handleAPIGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, settingsResponse{SettingsDTO: s.cfg.GetSettings(), Signing: s.signingInfo()})
}

type updateSettingsRequest struct {
	AutoCheckInterval *string `json:"autoCheckInterval"`
	BuildNode         *string `json:"buildNode"`
}

func (s *Server) handleAPIUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req updateSettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if req.AutoCheckInterval != nil {
		val := strings.TrimSpace(*req.AutoCheckInterval)
		var dur time.Duration
		if val != "0" && val != "0s" && val != "" {
			var err error
			dur, err = time.ParseDuration(val)
			if err != nil {
				http.Error(w, fmt.Sprintf("invalid autoCheckInterval format: %v", err), http.StatusBadRequest)
				return
			}
			if dur < 0 {
				http.Error(w, "autoCheckInterval cannot be negative", http.StatusBadRequest)
				return
			}
		}
		s.cfg.SetAutoCheckInterval(val)
		s.scheduler.SetInterval(dur)
	}

	if req.BuildNode != nil {
		node := strings.TrimSpace(*req.BuildNode)
		s.cfg.SetBuildNode(node)
		s.k8sClient.SetBuildNode(node)
	}

	writeJSON(w, http.StatusOK, settingsResponse{SettingsDTO: s.cfg.GetSettings(), Signing: s.signingInfo()})
}

func (s *Server) handleAPIPackages(w http.ResponseWriter, r *http.Request) {
	a := r.URL.Query().Get("arch")
	if a == "" {
		a = arch
	}

	summary, err := s.indexer.GetSummary(a)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, summary)
}

var packageFileRe = regexp.MustCompile(`^[A-Za-z0-9@._+-]+\.pkg\.tar\.(zst|xz|gz)$`)

// handleAPIDeletePackage removes a package from the repository by starting a maintenance job
// (it runs next to the pacman tools that regenerate the database, and with the same file
// permissions as the builds that created the file). Once it succeeded, the upstream check runs,
// which rebuilds the package if it is the one for the current upstream kernel.
func (s *Server) handleAPIDeletePackage(w http.ResponseWriter, r *http.Request) {
	filename := r.PathValue("filename")
	if !packageFileRe.MatchString(filename) || strings.Contains(filename, "..") {
		http.Error(w, "invalid package file name", http.StatusBadRequest)
		return
	}

	summary, err := s.indexer.GetSummary(arch)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	known := false
	for _, p := range summary.Packages {
		if p.Filename == filename {
			known = true
			break
		}
	}
	if !known {
		http.Error(w, "package not found", http.StatusNotFound)
		return
	}

	job, err := s.k8sClient.TriggerBuild(k8s.BuildRequest{Task: k8s.TaskRemovePackage, Package: filename})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	log.Printf("[server] Removing package %s (job %s)\n", filename, job.Name)
	s.background(func(ctx context.Context) { s.syncAfterJob(ctx, job.Name) })

	writeJSON(w, http.StatusAccepted, job)
}

// syncAfterJob waits for a maintenance job and then runs the upstream check, so that a removed
// package for the current kernel is rebuilt right away instead of at the next poll.
func (s *Server) syncAfterJob(ctx context.Context, jobName string) {
	timeout := time.After(s.jobWaitTimeout)
	ticker := time.NewTicker(s.jobPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timeout:
			return
		case <-ticker.C:
		}
		jobs, err := s.k8sClient.ListJobs()
		if err != nil {
			continue
		}
		for _, j := range jobs {
			if j.Name != jobName {
				continue
			}
			switch j.Status {
			case k8s.StatusSucceeded:
				s.scheduler.CheckAllAndTrigger()
				return
			case k8s.StatusFailed:
				return
			}
		}
	}
}

func (s *Server) handleAPIListBuilds(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.k8sClient.ListJobs()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	s.observeInBackground(jobs)
	// Why each failed build failed; every log is read once, later requests come from the cache.
	s.compat.Annotate(jobs)
	// Builds whose job was deleted stay in the list; records read from a log get annotated too.
	all := s.history.Merge(jobs)
	s.compat.Annotate(all)

	writeJSON(w, http.StatusOK, all)
}

// existingBuild returns the zfs-linux package already built for the requested
// kernel version (latest upstream if empty) and ZFS version (any if empty), or nil if there is none.
func (s *Server) existingBuild(variant, version, zfsVersion string) (*repo.PackageInfo, string) {
	pkg := kernel.PackageName(variant)
	if version == "" {
		up, err := s.scheduler.FetchUpstreamKernel(pkg)
		if err != nil {
			return nil, ""
		}
		version = kernel.StripEpoch(up.FullVersion())
		if i := strings.Index(version, ":"); i >= 0 {
			version = version[i+1:]
		}
	}

	summary, err := s.indexer.GetSummary(arch)
	if err != nil {
		return nil, version
	}
	for i, p := range summary.Packages {
		if p.PackageName == "zfs-"+pkg && kernel.Matches(p.KernelVersion, version) && (zfsVersion == "" || p.Version == zfsVersion) {
			return &summary.Packages[i], version
		}
	}
	return nil, version
}

func (s *Server) handleAPITriggerBuild(w http.ResponseWriter, r *http.Request) {
	var req k8s.BuildRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	// Maintenance tasks have their own validated endpoint; this one only starts builds.
	req.Task, req.Package = "", ""
	req.KernelVersion = kernel.Normalize(req.KernelVersion)
	req.ZfsVersion = zfs.Normalize(req.ZfsVersion)
	if !kernel.ValidVariant(req.Variant) {
		http.Error(w, `invalid variant: expected "" or "lts"`, http.StatusBadRequest)
		return
	}
	if !kernel.ValidVersion(req.KernelVersion) {
		http.Error(w, "invalid kernelVersion: expected a version like 7.2.8.arch1-2", http.StatusBadRequest)
		return
	}
	if !zfs.Valid(req.ZfsVersion) {
		http.Error(w, "invalid zfsVersion: expected a release like 2.4.4", http.StatusBadRequest)
		return
	}

	// Without an explicit overwrite confirmation, refuse to rebuild what already exists.
	if !req.ForceBuild {
		if existing, version := s.existingBuild(req.Variant, req.KernelVersion, req.ZfsVersion); existing != nil {
			writeJSON(w, http.StatusConflict, map[string]any{
				"error":         "already_built",
				"kernelVersion": version,
				"package":       existing,
			})
			return
		}
	}

	job, err := s.k8sClient.TriggerBuild(req)
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to trigger build: %v", err), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) handleAPIKernels(w http.ResponseWriter, r *http.Request) {
	versions, err := s.kernels.Versions(r.URL.Query().Get("variant"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": versions})
}

func (s *Server) handleAPIZfsVersions(w http.ResponseWriter, r *http.Request) {
	versions, err := s.zfsLister.Versions()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": versions})
}

func (s *Server) handleAPIDeleteBuild(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	s.recordHistory()
	if err := s.k8sClient.DeleteJob(name); err != nil {
		if errors.Is(err, k8s.ErrJobNotFound) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// recordHistory lets the build history see the current jobs, so a job about to be deleted is
// recorded with everything known about it.
func (s *Server) recordHistory() {
	if jobs, err := s.k8sClient.ListJobs(); err == nil {
		s.compat.Annotate(jobs)
		s.history.Merge(jobs)
	}
}

// handleAPIDeleteFinishedBuilds removes all succeeded and failed jobs.
func (s *Server) handleAPIDeleteFinishedBuilds(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.k8sClient.ListJobs()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.compat.Annotate(jobs)
	s.history.Merge(jobs) // the history keeps the builds
	deleted := 0
	for _, j := range jobs {
		if !j.IsFinished() {
			continue
		}
		if err := s.k8sClient.DeleteJob(j.Name); err != nil && !errors.Is(err, k8s.ErrJobNotFound) {
			http.Error(w, fmt.Sprintf("deleted %d jobs, then failed on %s: %v", deleted, j.Name, err), http.StatusInternalServerError)
			return
		}
		deleted++
	}
	writeJSON(w, http.StatusOK, map[string]int{"deleted": deleted})
}

func (s *Server) handleAPILogsSSE(w http.ResponseWriter, r *http.Request) {
	jobName := r.PathValue("name")
	if !k8s.ValidJobName(jobName) {
		http.Error(w, "invalid job name", http.StatusBadRequest)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	lines, err := s.k8sClient.StreamLogs(r.Context(), jobName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	flusher.Flush()

	notify := r.Context().Done()
	for {
		select {
		case <-notify:
			return
		case line, ok := <-lines:
			if !ok {
				fmt.Fprintf(w, "event: close\ndata: end\n\n")
				flusher.Flush()
				return
			}
			fmt.Fprintf(w, "data: %s\n\n", line)
			flusher.Flush()
		}
	}
}

func (s *Server) handlePacmanFiles(w http.ResponseWriter, r *http.Request) {
	// Map clean URL paths: e.g. /zfslocal/x86_64/... or /x86_64/... to disk
	cleanPath := strings.TrimPrefix(r.URL.Path, "/")
	cleanPath = filepath.Clean(cleanPath)

	filePath := filepath.Join(s.cfg.RepoDir, cleanPath)

	// If not found, try stripping repo name prefix if repo dir is already pointing to repo/arch
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		trimmed := strings.TrimPrefix(cleanPath, s.cfg.RepoName+"/")
		altPath := filepath.Join(s.cfg.RepoDir, trimmed)
		if _, err := os.Stat(altPath); err == nil {
			filePath = altPath
		}
	}

	fi, err := os.Stat(filePath)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if fi.IsDir() {
		s.serveDirListing(w, r, cleanPath, filePath)
		return
	}

	filename := fi.Name()

	// Pacman Cache Control Headers
	if strings.Contains(filename, ".db") || strings.Contains(filename, ".files") {
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, proxy-revalidate, max-age=0")
		w.Header().Set("Expires", "0")
	} else if strings.Contains(filename, ".pkg.tar") {
		w.Header().Set("Cache-Control", "public, max-age=2592000, immutable")
	}

	http.ServeFile(w, r, filePath)
}

// isBrowsable reports whether a request path (relative, cleaned) may be listed:
// only the repository itself and its architecture directories, not logs or caches.
func (s *Server) isBrowsable(cleanPath string) bool {
	repo := s.cfg.RepoName
	if cleanPath == repo {
		return true
	}
	rest, ok := strings.CutPrefix(cleanPath, repo+"/")
	return ok && rest != "" && !strings.Contains(rest, "/")
}

// serveDirListing renders a plain index page for browsing the package files in a browser.
func (s *Server) serveDirListing(w http.ResponseWriter, r *http.Request, cleanPath, dirPath string) {
	if !s.isBrowsable(cleanPath) {
		http.NotFound(w, r)
		return
	}
	if !strings.HasSuffix(r.URL.Path, "/") {
		http.Redirect(w, r, r.URL.Path+"/", http.StatusMovedPermanently)
		return
	}

	entries, err := os.ReadDir(dirPath)
	if err != nil {
		http.Error(w, "cannot read directory", http.StatusInternalServerError)
		return
	}

	var b strings.Builder
	title := html.EscapeString(r.URL.Path)
	fmt.Fprintf(&b, "<!DOCTYPE html>\n<html><head><meta charset=\"utf-8\"><title>Index of %s</title></head>\n<body>\n<h1>Index of %s</h1>\n<hr><pre>\n", title, title)
	fmt.Fprintf(&b, "<a href=\"../\">../</a>\n")
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue // lock files etc.
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		display, size := name, fmt.Sprintf("%d", info.Size())
		if e.IsDir() {
			display, size = name+"/", "-"
		}
		link := url.PathEscape(name)
		if e.IsDir() {
			link += "/"
		}
		pad := ""
		if n := 60 - len(display); n > 0 {
			pad = strings.Repeat(" ", n)
		}
		fmt.Fprintf(&b, "<a href=\"%s\">%s</a>%s %s %20s\n", link, html.EscapeString(display), pad, info.ModTime().UTC().Format("02-Jan-2006 15:04"), size)
	}
	b.WriteString("</pre><hr></body></html>\n")

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(b.String()))
}
