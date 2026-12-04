// Package history keeps finished builds after their Kubernetes jobs are gone.
//
// Build jobs are deleted by hand ("Clear finished") or by a cleanup, but their logs stay in
// <repo>/logs. The history records every finished build it sees in <repo>/builds.json, so the
// build list and the analytics keep them. A log of a build that was deleted before the history
// saw it (for example before the history existed) becomes a record read from the log itself.
package history

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/markusressel/arch-zfs-builder/internal/k8s"
)

var (
	// The line that names the kernel package and version a build resolved to; only builds print it.
	kernelLineRe = regexp.MustCompile(`(?m)^==> (?:Latest available (\S+) in official repos|Requested (\S+) version): `)
	// The last line of a successful build.
	successRe = regexp.MustCompile(`(?m)^==> Repository successfully updated for `)
	// Job names carry their creation time: zfs-build-<unix seconds>[-<suffix>].
	jobTimeRe = regexp.MustCompile(`^zfs-build-(\d+)(?:-|$)`)
)

// Store is the build history. Safe for concurrent use.
type Store struct {
	path    string
	logsDir string

	mu      sync.Mutex
	builds  map[string]k8s.JobSummary
	scanned map[string]bool // log files read for a record already, with or without one
}

// NewStore loads the history kept in repoDir/builds.json; repoDir/logs holds the build logs.
func NewStore(repoDir string) *Store {
	s := &Store{
		path:    filepath.Join(repoDir, "builds.json"),
		logsDir: filepath.Join(repoDir, "logs"),
		builds:  map[string]k8s.JobSummary{},
		scanned: map[string]bool{},
	}
	b, err := os.ReadFile(s.path)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("[history] Could not read %s: %v\n", s.path, err)
		}
		return s
	}
	var list []k8s.JobSummary
	if err := json.Unmarshal(b, &list); err != nil {
		log.Printf("[history] Could not parse %s: %v\n", s.path, err)
		return s
	}
	for _, j := range list {
		s.builds[j.Name] = j
	}
	return s
}

// Merge records the finished builds among jobs (the live job list, annotated) and returns jobs
// followed by the recorded builds whose job is gone, marked as archived, newest first overall.
func (s *Store) Merge(jobs []k8s.JobSummary) []k8s.JobSummary {
	s.mu.Lock()
	defer s.mu.Unlock()

	live := make(map[string]bool, len(jobs))
	changed := false
	for _, j := range jobs {
		live[j.Name] = true
		if !j.IsBuild() || !j.IsFinished() {
			continue
		}
		j.PodName = "" // the pod goes with the job
		if old, ok := s.builds[j.Name]; !ok || !sameRecord(old, j) {
			s.builds[j.Name] = j
			changed = true
		}
	}
	if s.recordOrphanLogs(live) {
		changed = true
	}
	if changed {
		s.saveLocked()
	}

	out := append([]k8s.JobSummary(nil), jobs...)
	for name, j := range s.builds {
		if !live[name] {
			j.Archived = true
			out = append(out, j)
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return started(out[a]).After(started(out[b])) })
	return out
}

func started(j k8s.JobSummary) time.Time {
	if j.StartTime != nil {
		return *j.StartTime
	}
	if j.EndTime != nil {
		return *j.EndTime
	}
	return time.Time{}
}

// sameRecord reports whether a record needs no update. Annotations arrive later than the job
// (the failure classification, the versions from the log), so they count.
func sameRecord(a, b k8s.JobSummary) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

// recordOrphanLogs turns the logs of builds that are neither live nor recorded into records.
// Each log is read once. Logs of maintenance tasks name no kernel and are skipped.
func (s *Store) recordOrphanLogs(live map[string]bool) bool {
	entries, err := os.ReadDir(s.logsDir)
	if err != nil {
		return false
	}
	changed := false
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".log")
		if !ok || e.IsDir() || live[name] || s.scanned[name] {
			continue
		}
		if _, ok := s.builds[name]; ok {
			continue
		}
		s.scanned[name] = true
		if j, ok := s.fromLog(name); ok {
			s.builds[name] = j
			changed = true
		}
	}
	return changed
}

// fromLog reads a record from a build log: the job name gives the start, the file's last change
// the end, the log the kernel, the versions and whether the build succeeded.
func (s *Store) fromLog(name string) (k8s.JobSummary, bool) {
	m := jobTimeRe.FindStringSubmatch(name)
	if m == nil || !k8s.ValidJobName(name) {
		return k8s.JobSummary{}, false
	}
	path := filepath.Join(s.logsDir, name+".log")
	info, err := os.Stat(path)
	if err != nil {
		return k8s.JobSummary{}, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return k8s.JobSummary{}, false
	}
	text := string(b)
	km := kernelLineRe.FindStringSubmatch(text)
	if km == nil {
		return k8s.JobSummary{}, false // a maintenance task, or a build that never got that far
	}
	pkg := km[1] + km[2]
	sec, _ := strconv.ParseInt(m[1], 10, 64)
	start := time.Unix(sec, 0).UTC()
	end := info.ModTime().UTC()
	if end.Before(start) {
		end = start
	}
	j := k8s.JobSummary{
		Name:        name,
		Status:      k8s.StatusFailed,
		StartTime:   &start,
		EndTime:     &end,
		DurationSec: int64(end.Sub(start).Seconds()),
		Variant:     strings.TrimPrefix(strings.TrimPrefix(pkg, "linux"), "-"),
	}
	if successRe.MatchString(text) {
		j.Status = k8s.StatusSucceeded
	}
	return j, true
}

func (s *Store) saveLocked() {
	list := make([]k8s.JobSummary, 0, len(s.builds))
	for _, j := range s.builds {
		list = append(list, j)
	}
	sort.Slice(list, func(a, b int) bool { return list[a].Name < list[b].Name })
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return
	}
	tmp := s.path + ".tmp"
	if err = os.WriteFile(tmp, b, 0o644); err == nil {
		if err = os.Rename(tmp, s.path); err == nil {
			return
		}
	}
	log.Printf("[history] Could not persist %s: %v\n", s.path, err)
}
