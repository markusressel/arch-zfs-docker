package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/markusressel/arch-zfs-builder/internal/k8s"
)

func at(sec int64) *time.Time {
	t := time.Unix(sec, 0).UTC()
	return &t
}

func TestMergeKeepsDeletedBuilds(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	jobs := []k8s.JobSummary{
		{Name: "zfs-build-300-c", Status: k8s.StatusRunning, StartTime: at(300)},
		{Name: "zfs-build-200-b", Status: k8s.StatusFailed, StartTime: at(200), EndTime: at(260), PodName: "pod-b"},
		{Name: "zfs-build-100-a", Status: k8s.StatusSucceeded, StartTime: at(100), EndTime: at(160), ResolvedKernel: "7.2.9.arch1-1"},
		{Name: "zfs-build-150-rm", Status: k8s.StatusSucceeded, StartTime: at(150), Task: "remove-package"},
	}
	if got := s.Merge(jobs); len(got) != 4 {
		t.Fatalf("live jobs only: %+v", got)
	}

	// The failed and the successful build are deleted; a new store reads them from disk.
	got := NewStore(dir).Merge(jobs[:1])
	if len(got) != 3 {
		t.Fatalf("want the live job and two archived builds: %+v", got)
	}
	if got[0].Name != "zfs-build-300-c" || got[0].Archived {
		t.Errorf("live job first: %+v", got[0])
	}
	if b := got[1]; b.Name != "zfs-build-200-b" || !b.Archived || b.PodName != "" {
		t.Errorf("archived failure: %+v", b)
	}
	if a := got[2]; a.Name != "zfs-build-100-a" || !a.Archived || a.ResolvedKernel != "7.2.9.arch1-1" {
		t.Errorf("archived success keeps its annotations: %+v", a)
	}
}

func TestMergeReadsOrphanLogs(t *testing.T) {
	dir := t.TempDir()
	logs := filepath.Join(dir, "logs")
	os.MkdirAll(logs, 0o755)
	write := func(name, text string, end int64) {
		p := filepath.Join(logs, name+".log")
		os.WriteFile(p, []byte(text), 0o644)
		os.Chtimes(p, time.Unix(end, 0), time.Unix(end, 0))
	}
	write("zfs-build-1000", "==> Latest available linux-lts in official repos: 6.18.5-1\n==> Repository successfully updated for linux-lts (6.18.5-1)!\n", 1240)
	write("zfs-build-2000-abc", "==> Requested linux version: 7.2.8.arch1-2\nERROR: boom\n", 2030)
	write("zfs-build-3000-rm", "==> Removing zfs-linux-x.pkg.tar.zst\n", 3010)
	write("zfs-build-4000-live", "==> Latest available linux in official repos: 7.2.9.arch1-1\n", 4100)

	got := NewStore(dir).Merge([]k8s.JobSummary{{Name: "zfs-build-4000-live", Status: k8s.StatusRunning, StartTime: at(4000)}})
	if len(got) != 3 {
		t.Fatalf("want the live job and two builds from logs, no maintenance task: %+v", got)
	}
	failed, ok := got[1], got[2]
	if failed.Name != "zfs-build-2000-abc" || failed.Status != k8s.StatusFailed || failed.Variant != "" || failed.DurationSec != 30 || !failed.Archived {
		t.Errorf("failed build from its log: %+v", failed)
	}
	if ok.Name != "zfs-build-1000" || ok.Status != k8s.StatusSucceeded || ok.Variant != "lts" || ok.DurationSec != 240 {
		t.Errorf("successful build from its log: %+v", ok)
	}

	// Recorded once: a new store has them without the logs.
	os.RemoveAll(logs)
	if got := NewStore(dir).Merge(nil); len(got) != 2 {
		t.Errorf("records persisted: %+v", got)
	}
}
