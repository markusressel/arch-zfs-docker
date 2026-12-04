package k8s

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"

	"github.com/markusressel/arch-zfs-builder/internal/builder"
)

// BuildRequest defines parameters for triggering a new build.
type BuildRequest struct {
	KernelVersion     string `json:"kernelVersion"`        // specific version, or empty for latest
	Variant           string `json:"variant"`              // "" for normal, "lts" for LTS
	ZfsVersion        string `json:"zfsVersion,omitempty"` // OpenZFS release (X.Y.Z), or empty for the AUR default
	ForceBuild        bool   `json:"forceBuild"`
	ForceRebuildUtils bool   `json:"forceRebuildUtils,omitempty"`
	// AllowUnsupportedKernel builds even if the kernel is newer than the OpenZFS release supports
	// (its META Linux-Maximum). Off by default: such modules are untested by OpenZFS.
	AllowUnsupportedKernel bool `json:"allowUnsupportedKernel,omitempty"`

	// Task selects what the job does: "" builds packages, TaskRemovePackage removes Package.
	Task    string `json:"task,omitempty"`
	Package string `json:"package,omitempty"` // package file name for TaskRemovePackage
}

// TaskRemovePackage is the job task that deletes a package file and refreshes the database.
const TaskRemovePackage = "remove-package"

// JobStatus is the lifecycle state of a job, the same for all runners.
type JobStatus string

const (
	StatusPending   JobStatus = "Pending"
	StatusRunning   JobStatus = "Running"
	StatusSucceeded JobStatus = "Succeeded"
	StatusFailed    JobStatus = "Failed"
)

// JobSummary represents a build job status in Kubernetes.
type JobSummary struct {
	Name          string     `json:"name"`
	Namespace     string     `json:"namespace"`
	Status        JobStatus  `json:"status"`
	StartTime     *time.Time `json:"startTime,omitempty"`
	EndTime       *time.Time `json:"endTime,omitempty"`
	DurationSec   int64      `json:"durationSec"`
	PodName       string     `json:"podName,omitempty"`
	Variant       string     `json:"variant"`
	KernelVersion string     `json:"kernelVersion,omitempty"` // requested version, empty for latest
	ZfsVersion    string     `json:"zfsVersion,omitempty"`
	Task          string     `json:"task,omitempty"`    // "" for builds, e.g. TaskRemovePackage
	Package       string     `json:"package,omitempty"` // package file a maintenance task works on
	// UnsupportedKernel is set when the build was allowed to target a kernel OpenZFS does not support.
	UnsupportedKernel bool `json:"unsupportedKernel,omitempty"`
	// Failure says why a failed job failed, classified from its log (nil when unknown).
	Failure *Failure `json:"failure,omitempty"`
	// ResolvedKernel and ResolvedZfs are the versions the build used or tried to build, read from its
	// log: for "latest" the version the official repositories had at the time. Empty until the build
	// has printed them.
	ResolvedKernel string `json:"resolvedKernel,omitempty"`
	ResolvedZfs    string `json:"resolvedZfs,omitempty"`
	// Archived is set on builds whose job is gone; the build history still knows them.
	Archived bool `json:"archived,omitempty"`
}

// Failure is the classified cause of a failed job.
type Failure struct {
	// Category is "environment", "kernel" or "build" (see compat.Category).
	Category string `json:"category"`
	Reason   string `json:"reason"`
	// Evidence is the log line the classification is based on.
	Evidence string `json:"evidence,omitempty"`
}

// IsActive reports whether the job is pending or running.
func (j JobSummary) IsActive() bool { return j.Status == StatusPending || j.Status == StatusRunning }

// IsFinished reports whether the job succeeded or failed.
func (j JobSummary) IsFinished() bool { return j.Status == StatusSucceeded || j.Status == StatusFailed }

// IsBuild reports whether the job builds packages; maintenance tasks never count as builds.
func (j JobSummary) IsBuild() bool { return j.Task == "" }

// K8sClient interface for interacting with cluster builds.
type K8sClient interface {
	ListJobs() ([]JobSummary, error)
	TriggerBuild(req BuildRequest) (*JobSummary, error)
	DeleteJob(name string) error
	StreamLogs(ctx context.Context, jobName string) (<-chan string, error)
	SetBuildNode(node string)
}

// buildEnv returns the environment of the build script (check_and_build.sh).
func buildEnv(jobName, repoName string, req BuildRequest) []map[string]string {
	return []map[string]string{
		{"name": "JOB_NAME", "value": jobName},
		{"name": "REPO_NAME", "value": repoName},
		{"name": "VARIANT", "value": req.Variant},
		{"name": "FORCE_BUILD", "value": strconv.FormatBool(req.ForceBuild)},
		{"name": "FORCE_REBUILD_UTILS", "value": strconv.FormatBool(req.ForceRebuildUtils)},
		{"name": "KERNEL_VERSION", "value": req.KernelVersion},
		{"name": "ZFS_VERSION", "value": req.ZfsVersion},
		{"name": "PACKAGE_FILE", "value": req.Package},
		{"name": "ALLOW_UNSUPPORTED_KERNEL", "value": strconv.FormatBool(req.AllowUnsupportedKernel)},
	}
}

// builderPath is where build containers find this service's binary, which they run in builder mode
// (`arch-repo builder ...`, see internal/builder).
const builderPath = "/scripts/arch-repo"

// serverBinaryInImage is the path of the binary in the service's image (see Dockerfile).
const serverBinaryInImage = "/app/arch-repo"

// defaultBuilderImage is used when the service cannot tell its own image (e.g. outside the cluster).
const defaultBuilderImage = "ghcr.io/markusressel/arch-zfs-builder:latest"

// jobCommand returns what a job runs inside the builder container.
func jobCommand(req BuildRequest) []string {
	if req.Task == TaskRemovePackage {
		return []string{builderPath, builder.Command, "remove-package"}
	}
	return []string{builderPath, builder.Command, "build"}
}

// ErrJobNotFound is returned when a job to delete does not exist.
var ErrJobNotFound = errors.New("job not found")

var jobNameRe = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`)

// ValidJobName reports whether name can be a job created by this service (a DNS subdomain name),
// which also rules out path separators and query characters.
func ValidJobName(name string) bool {
	return len(name) <= 253 && jobNameRe.MatchString(name)
}

// newJobName returns a unique job name. The random suffix keeps jobs created within
// the same second (e.g. by the scheduler for several variants) from colliding.
func newJobName() string {
	suffix := make([]byte, 3)
	_, _ = rand.Read(suffix)
	return fmt.Sprintf("zfs-build-%d-%s", time.Now().Unix(), hex.EncodeToString(suffix))
}
