package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/markusressel/arch-zfs-builder/internal/config"
	"github.com/markusressel/arch-zfs-builder/internal/k8s"
	"github.com/markusressel/arch-zfs-builder/internal/repo"
)

func setupTestServer(t *testing.T) (*Server, string) {
	tempDir := t.TempDir()
	repoArchDir := filepath.Join(tempDir, "zfslocal", "x86_64")
	if err := os.MkdirAll(repoArchDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Create test files
	pkgFile := filepath.Join(repoArchDir, "zfs-linux-2.4.4_7.2.8.arch1.2-1-x86_64.pkg.tar.zst")
	dbFile := filepath.Join(repoArchDir, "zfslocal.db.tar.zst")
	if err := os.WriteFile(pkgFile, []byte("pkg-bytes"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dbFile, []byte("db-bytes"), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{
		RepoDir:   tempDir,
		RepoName:  "zfslocal",
		Namespace: "arch-repo",
	}

	srv := NewServer(cfg, k8s.NewMockClient())
	// Background work (log classification, upstream checks) must end before the temp dir is removed.
	t.Cleanup(srv.Close)
	return srv, tempDir
}

func TestAPIPackages(t *testing.T) {
	srv, _ := setupTestServer(t)

	req := httptest.NewRequest("GET", "/api/packages", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}

	if resp["repoName"] != "zfslocal" {
		t.Errorf("expected repoName zfslocal, got %v", resp["repoName"])
	}
	if resp["packageCount"].(float64) != 1 {
		t.Errorf("expected 1 package, got %v", resp["packageCount"])
	}
}

func TestAPIBuilds(t *testing.T) {
	srv, _ := setupTestServer(t)

	// 1. List builds
	req := httptest.NewRequest("GET", "/api/builds", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}

	var builds []k8s.JobSummary
	if err := json.Unmarshal(w.Body.Bytes(), &builds); err != nil {
		t.Fatal(err)
	}

	if len(builds) == 0 {
		t.Fatal("expected at least 1 mock build job")
	}

	// 2. Trigger build
	body, _ := json.Marshal(k8s.BuildRequest{
		KernelVersion: "7.2.8.arch1-2",
		ForceBuild:    true,
	})
	postReq := httptest.NewRequest("POST", "/api/builds", bytes.NewReader(body))
	postW := httptest.NewRecorder()
	srv.ServeHTTP(postW, postReq)

	if postW.Code != http.StatusAccepted {
		t.Fatalf("expected status 202, got %d", postW.Code)
	}

	var created k8s.JobSummary
	if err := json.Unmarshal(postW.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	if created.Status != "Running" {
		t.Errorf("expected status Running, got %s", created.Status)
	}
}

func TestPacmanStaticFiles(t *testing.T) {
	srv, _ := setupTestServer(t)

	// Test .db has no-cache
	dbReq := httptest.NewRequest("GET", "/zfslocal/x86_64/zfslocal.db.tar.zst", nil)
	dbW := httptest.NewRecorder()
	srv.ServeHTTP(dbW, dbReq)

	if dbW.Code != http.StatusOK {
		t.Fatalf("expected status 200 for DB, got %d", dbW.Code)
	}

	cc := dbW.Header().Get("Cache-Control")
	if cc == "" || !bytes.Contains([]byte(cc), []byte("no-cache")) {
		t.Errorf("expected no-cache header on DB, got: %s", cc)
	}

	// Test .pkg.tar.zst has immutable cache
	pkgReq := httptest.NewRequest("GET", "/zfslocal/x86_64/zfs-linux-2.4.4_7.2.8.arch1.2-1-x86_64.pkg.tar.zst", nil)
	pkgW := httptest.NewRecorder()
	srv.ServeHTTP(pkgW, pkgReq)

	if pkgW.Code != http.StatusOK {
		t.Fatalf("expected status 200 for pkg, got %d", pkgW.Code)
	}

	pkgCC := pkgW.Header().Get("Cache-Control")
	if !bytes.Contains([]byte(pkgCC), []byte("immutable")) {
		t.Errorf("expected immutable cache header on pkg, got: %s", pkgCC)
	}
}

func TestAPISettings(t *testing.T) {
	srv, _ := setupTestServer(t)

	// 1. GET /api/settings
	req := httptest.NewRequest("GET", "/api/settings", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}

	var settings map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &settings); err != nil {
		t.Fatal(err)
	}
	if settings["repoName"] != "zfslocal" {
		t.Errorf("expected repoName zfslocal, got %v", settings["repoName"])
	}

	// 2. POST /api/settings update valid
	body, _ := json.Marshal(map[string]interface{}{
		"autoCheckInterval": "12h",
		"buildNode":         "worker-node-1",
	})
	postReq := httptest.NewRequest("POST", "/api/settings", bytes.NewReader(body))
	postW := httptest.NewRecorder()
	srv.ServeHTTP(postW, postReq)

	if postW.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", postW.Code, postW.Body.String())
	}

	// 3. GET /api/settings again to verify changes
	getReq := httptest.NewRequest("GET", "/api/settings", nil)
	getW := httptest.NewRecorder()
	srv.ServeHTTP(getW, getReq)

	var updated map[string]interface{}
	json.Unmarshal(getW.Body.Bytes(), &updated)
	if updated["autoCheckInterval"] != "12h" {
		t.Errorf("expected autoCheckInterval 12h, got %v", updated["autoCheckInterval"])
	}
	if updated["buildNode"] != "worker-node-1" {
		t.Errorf("expected buildNode worker-node-1, got %v", updated["buildNode"])
	}

	// 4. POST /api/settings invalid interval
	badBody, _ := json.Marshal(map[string]interface{}{
		"autoCheckInterval": "invalid-duration",
	})
	badReq := httptest.NewRequest("POST", "/api/settings", bytes.NewReader(badBody))
	badW := httptest.NewRecorder()
	srv.ServeHTTP(badW, badReq)

	if badW.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400 for bad interval, got %d", badW.Code)
	}
}

func TestAPIUpstream(t *testing.T) {
	srv, _ := setupTestServer(t)
	useUpstream(t, srv, map[string]string{"linux": "7.2.8.arch1-2"})

	// GET /api/upstream
	req := httptest.NewRequest("GET", "/api/upstream", nil)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}

	// POST /api/upstream/check
	postReq := httptest.NewRequest("POST", "/api/upstream/check", nil)
	postW := httptest.NewRecorder()
	srv.ServeHTTP(postW, postReq)

	if postW.Code != http.StatusAccepted {
		t.Fatalf("expected status 202, got %d", postW.Code)
	}
}

func TestAPILogsSSE(t *testing.T) {
	srv, _ := setupTestServer(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req := httptest.NewRequest("GET", "/api/builds/zfs-repo-builder-scheduled-demo/logs", nil).WithContext(ctx)
	w := httptest.NewRecorder()

	done := make(chan struct{})
	go func() {
		srv.ServeHTTP(w, req)
		close(done)
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()
	<-done

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", w.Code)
	}
	if w.Header().Get("Content-Type") != "text/event-stream" {
		t.Errorf("expected text/event-stream content type, got %s", w.Header().Get("Content-Type"))
	}
}

func TestTriggerBuildConflictsWhenAlreadyBuilt(t *testing.T) {
	srv, _ := setupTestServer(t)

	post := func(req k8s.BuildRequest) *httptest.ResponseRecorder {
		body, _ := json.Marshal(req)
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, httptest.NewRequest("POST", "/api/builds", bytes.NewReader(body)))
		return w
	}

	// Hyphenated user input must match the dotted package file name.
	if w := post(k8s.BuildRequest{KernelVersion: "7.2.8-arch1-2"}); w.Code != http.StatusConflict {
		t.Fatalf("expected 409 for existing build, got %d", w.Code)
	}
	if w := post(k8s.BuildRequest{KernelVersion: "7.2.8-arch1-2", ForceBuild: true}); w.Code != http.StatusAccepted {
		t.Fatalf("expected 202 when overwrite confirmed, got %d", w.Code)
	}
	if w := post(k8s.BuildRequest{KernelVersion: "7.2.9-arch1-1"}); w.Code != http.StatusAccepted {
		t.Fatalf("expected 202 for a new kernel, got %d", w.Code)
	}
}

func TestDeleteBuilds(t *testing.T) {
	srv, _ := setupTestServer(t)

	w := httptest.NewRecorder()
	srv.ServeHTTP(w, httptest.NewRequest("DELETE", "/api/builds/zfs-repo-builder-scheduled-demo", nil))
	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", w.Code)
	}

	w = httptest.NewRecorder()
	srv.ServeHTTP(w, httptest.NewRequest("DELETE", "/api/builds/zfs-repo-builder-scheduled-demo", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing job, got %d", w.Code)
	}

	// Bulk clear leaves running jobs alone.
	body, _ := json.Marshal(k8s.BuildRequest{KernelVersion: "7.2.9-arch1-1"})
	srv.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/builds", bytes.NewReader(body)))
	w = httptest.NewRecorder()
	srv.ServeHTTP(w, httptest.NewRequest("DELETE", "/api/builds", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	listW := httptest.NewRecorder()
	srv.ServeHTTP(listW, httptest.NewRequest("GET", "/api/builds", nil))
	var jobs []k8s.JobSummary
	json.Unmarshal(listW.Body.Bytes(), &jobs)
	var live []k8s.JobSummary
	for _, j := range jobs {
		if !j.Archived {
			live = append(live, j)
		}
	}
	if len(live) != 1 || live[0].Status != "Running" {
		t.Fatalf("expected only the running job to remain, got %+v", jobs)
	}
	// The deleted builds stay in the build history.
	if len(jobs) < 2 || !jobs[len(jobs)-1].Archived || jobs[len(jobs)-1].Name != "zfs-repo-builder-scheduled-demo" {
		t.Fatalf("expected the deleted build in the history, got %+v", jobs)
	}
}

func TestTriggerBuildZfsVersion(t *testing.T) {
	srv, _ := setupTestServer(t)

	post := func(req k8s.BuildRequest) int {
		body, _ := json.Marshal(req)
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, httptest.NewRequest("POST", "/api/builds", bytes.NewReader(body)))
		return w.Code
	}

	// The fixture package is zfs 2.4.4 for kernel 7.2.8.arch1.2.
	if code := post(k8s.BuildRequest{KernelVersion: "7.2.8.arch1-2", ZfsVersion: "zfs-2.4.4"}); code != http.StatusConflict {
		t.Fatalf("same kernel and zfs version should conflict, got %d", code)
	}
	if code := post(k8s.BuildRequest{KernelVersion: "7.2.8.arch1-2", ZfsVersion: "2.3.9"}); code != http.StatusAccepted {
		t.Fatalf("different zfs version should be accepted, got %d", code)
	}
	if code := post(k8s.BuildRequest{KernelVersion: "7.2.9.arch1-1", ZfsVersion: "2.4.4; rm -rf /"}); code != http.StatusBadRequest {
		t.Fatalf("invalid zfs version should be rejected, got %d", code)
	}
	// Another variant would build the AUR package zfs-linux-<variant> of someone else; the kernel version
	// ends up in URLs and file patterns.
	for _, req := range []k8s.BuildRequest{
		{Variant: "zen"},
		{Variant: "../../x"},
		{KernelVersion: "7.2.8.arch1-2/../../x"},
		{KernelVersion: "7.2.8 x"},
	} {
		if code := post(req); code != http.StatusBadRequest {
			t.Errorf("%+v should be rejected, got %d", req, code)
		}
	}
	if code := post(k8s.BuildRequest{Variant: "lts", KernelVersion: "6.18.55-1", ForceBuild: true}); code != http.StatusAccepted {
		t.Errorf("an LTS kernel version should be accepted, got %d", code)
	}
}

func TestDirectoryListing(t *testing.T) {
	srv, tempDir := setupTestServer(t)
	if err := os.MkdirAll(filepath.Join(tempDir, "logs"), 0755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(tempDir, "zfslocal", "x86_64", ".repo-db.lock"), nil, 0644)

	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}

	w := get("/zfslocal/x86_64/")
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", w.Code)
	}
	body := w.Body.String()
	for _, want := range []string{"Index of /zfslocal/x86_64/", "zfs-linux-2.4.4_7.2.8.arch1.2-1-x86_64.pkg.tar.zst", "zfslocal.db.tar.zst"} {
		if !strings.Contains(body, want) {
			t.Errorf("listing is missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, ".repo-db.lock") {
		t.Error("dotfiles must be hidden")
	}

	if w := get("/zfslocal"); w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/zfslocal/" {
		t.Errorf("expected redirect to /zfslocal/, got %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := get("/zfslocal/"); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "x86_64/") {
		t.Errorf("repo root listing should show the arch dir, got %d", w.Code)
	}
	if w := get("/logs/"); w.Code != http.StatusNotFound {
		t.Errorf("non-repo directories must not be listed, got %d", w.Code)
	}
}

func TestAPILogsRejectsInvalidJobNames(t *testing.T) {
	srv, _ := setupTestServer(t)
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, httptest.NewRequest("GET", "/api/builds/..%2F..%2Fsecret/logs", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", w.Code)
	}
}

func TestAPISettingsSigning(t *testing.T) {
	srv, dir := setupTestServer(t)
	get := func() map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, httptest.NewRequest("GET", "/api/settings", nil))
		var body struct {
			Signing map[string]any `json:"signing"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.Signing
	}
	if got := get(); got["enabled"] != false || got["fingerprint"] != nil {
		t.Errorf("unsigned server: got %v", got)
	}

	srv.cfg.SigningSecret = "zfslocal-signing-key"
	if got := get(); got["enabled"] != true || got["fingerprint"] != nil {
		t.Errorf("before the first signed build there is no key: got %v", got)
	}

	// A v4 public key packet (old format, tag 6); its fingerprint is SHA-1 over 0x99, length and body.
	keyFile := filepath.Join(dir, "zfslocal", "x86_64", "zfslocal.asc")
	armored := "-----BEGIN PGP PUBLIC KEY BLOCK-----\n\nmQAGBAAAAAAB\n-----END PGP PUBLIC KEY BLOCK-----\n"
	if err := os.WriteFile(keyFile, []byte(armored), 0o644); err != nil {
		t.Fatal(err)
	}
	want, err := repo.ArmoredKeyFingerprint(armored)
	if err != nil {
		t.Fatal(err)
	}
	if got := get(); got["fingerprint"] != want || got["keyPath"] != "/zfslocal/x86_64/zfslocal.asc" {
		t.Errorf("got %v, want fingerprint %s", got, want)
	}
}
