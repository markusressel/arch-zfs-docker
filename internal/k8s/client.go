package k8s

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/markusressel/arch-zfs-builder/internal/builder"
	"github.com/markusressel/arch-zfs-builder/internal/config"
	"github.com/markusressel/arch-zfs-builder/internal/kernel"
)

// RealClient implements K8sClient talking directly to the Kubernetes API.
type RealClient struct {
	mu sync.RWMutex
	// builderImage is the image build jobs copy the builder from; resolved on first use when empty.
	builderImage string
	httpClient   *http.Client
	baseURL      string
	token        string
	namespace    string
	buildNode    string
	repoName     string
	repoDir      string
	// signingSecret names the Secret with the repository signing key (key.asc); empty: unsigned.
	signingSecret string
	// inCluster is set when the service runs in a pod and can look up its own image.
	inCluster bool
}

// SetBuildNode dynamically updates the target build node.
func (c *RealClient) SetBuildNode(node string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.buildNode = node
}

func (c *RealClient) getBuildNode() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.buildNode
}

// NewClient initializes a Kubernetes API client (in-cluster or local kubeconfig).
func NewClient(cfg *config.Config) (K8sClient, error) {
	if cfg.DevMode {
		log.Println("[k8s] Running in dev mode with mock client")
		cfg.SetActiveRunner("mock")
		return NewMockClient(), nil
	}

	runner := cfg.BuildRunner
	switch runner {
	case "", "auto", "kubernetes", "docker":
	default:
		return nil, fmt.Errorf("unknown build runner %q (use auto, kubernetes or docker)", runner)
	}

	if runner != "docker" {
		client, err := newKubernetesClient(cfg)
		if err != nil {
			return nil, err
		}
		if client != nil {
			cfg.SetActiveRunner("kubernetes")
			return client, nil
		}
		if runner == "kubernetes" {
			return nil, fmt.Errorf("build runner kubernetes requested, but no Kubernetes credentials were found")
		}
	}

	dockerClient, err := newDockerRunner(cfg)
	if err == nil {
		log.Printf("[docker] No Kubernetes available, running builds in the local Docker engine (mounting %s at /repo)\n", dockerClient.repoMount)
		cfg.SetActiveRunner("docker")
		return dockerClient, nil
	}
	if runner == "docker" {
		return nil, err
	}
	log.Printf("[k8s] Warning: no Kubernetes credentials and %v. Falling back to mock client.\n", err)
	cfg.SetActiveRunner("mock")
	return NewMockClient(), nil
}

// newKubernetesClient returns nil (and no error) when no cluster credentials are available.
func newKubernetesClient(cfg *config.Config) (K8sClient, error) {
	// 1. Try In-cluster ServiceAccount
	const (
		tokenPath = "/var/run/secrets/kubernetes.io/serviceaccount/token"
		caPath    = "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
	)

	if tokenBytes, err := os.ReadFile(tokenPath); err == nil {
		caBytes, _ := os.ReadFile(caPath)
		client, err := buildHTTPClient(caBytes)
		if err != nil {
			return nil, fmt.Errorf("in-cluster tls config: %w", err)
		}
		log.Println("[k8s] Connected via in-cluster ServiceAccount")
		return &RealClient{
			httpClient:    client,
			baseURL:       "https://kubernetes.default.svc",
			token:         strings.TrimSpace(string(tokenBytes)),
			namespace:     cfg.Namespace,
			buildNode:     cfg.BuildNode,
			repoName:      cfg.RepoName,
			repoDir:       cfg.RepoDir,
			signingSecret: cfg.SigningSecret,
			builderImage:  cfg.BuilderImage,
			inCluster:     true,
		}, nil
	}

	// 2. Try Kubeconfig file
	if cfg.Kubeconfig != "" {
		if kc, err := parseKubeconfig(cfg.Kubeconfig); err == nil {
			client, err := buildHTTPClient(kc.caData)
			if err != nil {
				return nil, fmt.Errorf("kubeconfig tls config: %w", err)
			}
			log.Printf("[k8s] Connected via kubeconfig to %s\n", kc.server)
			return &RealClient{
				httpClient:    client,
				baseURL:       kc.server,
				token:         kc.token,
				namespace:     cfg.Namespace,
				buildNode:     cfg.BuildNode,
				repoName:      cfg.RepoName,
				repoDir:       cfg.RepoDir,
				signingSecret: cfg.SigningSecret,
				builderImage:  cfg.BuilderImage,
			}, nil
		}
	}
	return nil, nil
}

func buildHTTPClient(caData []byte) (*http.Client, error) {
	tlsConfig := &tls.Config{
		MinVersion: tls.VersionTLS12,
	}

	if len(caData) > 0 {
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM(caData)
		tlsConfig.RootCAs = pool
	} else {
		// When developing against local cluster without CA
		tlsConfig.InsecureSkipVerify = true
	}

	return &http.Client{
		Timeout: 0, // No timeout for streaming log connections
		Transport: &http.Transport{
			TLSClientConfig: tlsConfig,
		},
	}, nil
}

func (c *RealClient) doReq(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, err
	}

	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	return c.httpClient.Do(req)
}

const (
	annotationVariant = "zfs-repo-builder/variant"
	annotationKernel  = "zfs-repo-builder/kernel-version"
	annotationZfs     = "zfs-repo-builder/zfs-version"
	annotationTask    = "zfs-repo-builder/task"
	annotationPackage = "zfs-repo-builder/package"
	// "true" when the build may target a kernel the OpenZFS release does not support.
	annotationUnsupported = "zfs-repo-builder/unsupported-kernel"
)

// DeleteJob removes a build job and its pods from the cluster.
func (c *RealClient) DeleteJob(name string) error {
	if !ValidJobName(name) {
		return fmt.Errorf("invalid job name %q", name)
	}
	path := fmt.Sprintf("/apis/batch/v1/namespaces/%s/jobs/%s?propagationPolicy=Background", c.namespace, name)
	resp, err := c.doReq(context.Background(), "DELETE", path, nil)
	if err != nil {
		return fmt.Errorf("delete job: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return ErrJobNotFound
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		b, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("delete job error (%d): %s", resp.StatusCode, string(b))
	}
	return nil
}

// kubernetesJobStatus maps the pod counters of a Job's status to a JobStatus. Failed pods
// only make the job failed once nothing runs anymore (the job retries up to its backoffLimit).
func kubernetesJobStatus(active, succeeded, failed int) JobStatus {
	switch {
	case active > 0:
		return StatusRunning
	case succeeded > 0:
		return StatusSucceeded
	case failed > 0:
		return StatusFailed
	default:
		return StatusPending
	}
}

// ListJobs fetches all build jobs in the namespace.
func (c *RealClient) ListJobs() ([]JobSummary, error) {
	path := fmt.Sprintf("/apis/batch/v1/namespaces/%s/jobs?labelSelector=app.kubernetes.io/name=zfs-repo-builder", c.namespace)
	resp, err := c.doReq(context.Background(), "GET", path, nil)
	if err != nil {
		return nil, fmt.Errorf("list jobs: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("k8s api error (%d): %s", resp.StatusCode, string(b))
	}

	var jobList struct {
		Items []struct {
			Metadata struct {
				Name              string            `json:"name"`
				CreationTimestamp time.Time         `json:"creationTimestamp"`
				Annotations       map[string]string `json:"annotations"`
			} `json:"metadata"`
			Status struct {
				StartTime      *time.Time `json:"startTime"`
				CompletionTime *time.Time `json:"completionTime"`
				Active         int        `json:"active"`
				Succeeded      int        `json:"succeeded"`
				Failed         int        `json:"failed"`
				Conditions     []struct {
					Type               string     `json:"type"`
					Status             string     `json:"status"`
					LastTransitionTime *time.Time `json:"lastTransitionTime"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&jobList); err != nil {
		return nil, err
	}

	summaries := make([]JobSummary, 0, len(jobList.Items))
	for _, j := range jobList.Items {
		status := kubernetesJobStatus(j.Status.Active, j.Status.Succeeded, j.Status.Failed)

		startTime := j.Status.StartTime
		if startTime == nil {
			startTime = &j.Metadata.CreationTimestamp
		}

		// Kubernetes sets completionTime only for jobs that succeeded. A failed job ends when its
		// Failed condition is set; without that, its duration would grow until the job is deleted.
		endTime := j.Status.CompletionTime
		if endTime == nil {
			for _, c := range j.Status.Conditions {
				if (c.Type == "Failed" || c.Type == "Complete") && c.Status == "True" && c.LastTransitionTime != nil {
					endTime = c.LastTransitionTime
					break
				}
			}
		}

		var duration int64
		if endTime != nil && startTime != nil {
			duration = int64(endTime.Sub(*startTime).Seconds())
		} else if startTime != nil && status != StatusFailed && status != StatusSucceeded {
			duration = int64(time.Since(*startTime).Seconds())
		}

		summaries = append(summaries, JobSummary{
			Name:              j.Metadata.Name,
			Namespace:         c.namespace,
			Status:            status,
			StartTime:         startTime,
			EndTime:           endTime,
			DurationSec:       duration,
			Variant:           j.Metadata.Annotations[annotationVariant],
			KernelVersion:     j.Metadata.Annotations[annotationKernel],
			ZfsVersion:        j.Metadata.Annotations[annotationZfs],
			Task:              j.Metadata.Annotations[annotationTask],
			Package:           j.Metadata.Annotations[annotationPackage],
			UnsupportedKernel: j.Metadata.Annotations[annotationUnsupported] == "true",
		})
	}

	// Sort newest first
	sort.Slice(summaries, func(i, j int) bool {
		if summaries[i].StartTime == nil || summaries[j].StartTime == nil {
			return false
		}
		return summaries[i].StartTime.After(*summaries[j].StartTime)
	})

	return summaries, nil
}

// Paths inside job pods.
const (
	// indexBuilderPath is the builder binary of the index container, on a volume the build container
	// cannot write: the build container runs AUR code as a user that may use sudo.
	indexBuilderPath = "/index-scripts/arch-repo"
	handoffFile      = "/handoff/published"
	signingKeyFile   = "/run/signing/key.asc"
)

// jobPodSpec returns the pod of a build or remove-package job. The step itself runs in the init container
// "builder" and hands the packages it published to the container "index", which signs them and rebuilds
// the database. Only "index" mounts the signing key: the builder runs AUR code, and its build user may
// use sudo.
func (c *RealClient) jobPodSpec(jobName string, req BuildRequest) map[string]interface{} {
	envVars := append(buildEnv(jobName, c.repoName, req), map[string]string{"name": "HANDOFF_FILE", "value": handoffFile})
	indexEnv := []map[string]string{
		{"name": "JOB_NAME", "value": jobName},
		{"name": "REPO_NAME", "value": c.repoName},
		{"name": "HANDOFF_FILE", "value": handoffFile},
	}
	indexMounts := []map[string]interface{}{
		{"name": "repo-data", "mountPath": "/repo"},
		{"name": "index-scripts", "mountPath": "/index-scripts", "readOnly": true},
		{"name": "handoff", "mountPath": "/handoff", "readOnly": true},
	}
	volumes := []map[string]interface{}{
		{
			"name": "repo-data",
			"persistentVolumeClaim": map[string]string{
				"claimName": "arch-repo-data",
			},
		},
		{"name": "builder-scripts", "emptyDir": map[string]interface{}{}},
		{"name": "index-scripts", "emptyDir": map[string]interface{}{}},
		{"name": "handoff", "emptyDir": map[string]interface{}{}},
	}
	if c.signingSecret != "" {
		indexEnv = append(indexEnv, map[string]string{"name": "SIGNING_KEY_FILE", "value": signingKeyFile})
		indexMounts = append(indexMounts, map[string]interface{}{"name": "signing-key", "mountPath": "/run/signing", "readOnly": true})
		// Not optional: without the key the index step would publish an unsigned database, which clients
		// that require signatures reject. A missing Secret keeps the job pending instead.
		volumes = append(volumes, map[string]interface{}{
			"name": "signing-key",
			"secret": map[string]interface{}{
				"secretName":  c.signingSecret,
				"defaultMode": 0o400,
				"items":       []map[string]string{{"key": "key.asc", "path": "key.asc"}},
			},
		})
	}

	return map[string]interface{}{
		"restartPolicy": "OnFailure",
		// The jobs do not talk to the API, and the build runs AUR code.
		"automountServiceAccountToken": false,
		"initContainers": []map[string]interface{}{
			{
				// The service's own image provides the builder binary, so job and service always match.
				"name":    "install-scripts",
				"image":   c.jobBuilderImage(context.Background()),
				"command": []string{"/bin/sh", "-c"},
				"args": []string{
					"cp " + serverBinaryInImage + " " + builderPath + " && cp " + serverBinaryInImage + " " + indexBuilderPath,
				},
				"volumeMounts": []map[string]string{
					{"name": "builder-scripts", "mountPath": "/scripts"},
					{"name": "index-scripts", "mountPath": "/index-scripts"},
				},
			},
			{
				"name":            "builder",
				"image":           "archlinux:base-devel",
				"imagePullPolicy": "IfNotPresent",
				"command":         jobCommand(req),
				"env":             envVars,
				"volumeMounts": []map[string]string{
					{"name": "repo-data", "mountPath": "/repo"},
					{"name": "builder-scripts", "mountPath": "/scripts"},
					{"name": "handoff", "mountPath": "/handoff"},
				},
			},
		},
		"containers": []map[string]interface{}{
			{
				"name":            "index",
				"image":           "archlinux:base-devel",
				"imagePullPolicy": "IfNotPresent",
				"command":         []string{indexBuilderPath, builder.Command, "index"},
				"env":             indexEnv,
				"volumeMounts":    indexMounts,
			},
		},
		"volumes": volumes,
	}
}

// TriggerBuild creates a new Kubernetes Job.
func (c *RealClient) TriggerBuild(req BuildRequest) (*JobSummary, error) {
	jobName := newJobName()
	req.KernelVersion = kernel.Normalize(req.KernelVersion)

	podSpec := c.jobPodSpec(jobName, req)

	if node := c.getBuildNode(); node != "" {
		podSpec["nodeSelector"] = map[string]string{
			"kubernetes.io/hostname": node,
		}
	}

	jobPayload := map[string]interface{}{
		"apiVersion": "batch/v1",
		"kind":       "Job",
		"metadata": map[string]interface{}{
			"name":      jobName,
			"namespace": c.namespace,
			"annotations": map[string]string{
				annotationVariant:     req.Variant,
				annotationKernel:      req.KernelVersion,
				annotationZfs:         req.ZfsVersion,
				annotationTask:        req.Task,
				annotationPackage:     req.Package,
				annotationUnsupported: strconv.FormatBool(req.AllowUnsupportedKernel),
			},
			"labels": map[string]string{
				"app.kubernetes.io/name":       "zfs-repo-builder",
				"app.kubernetes.io/managed-by": "arch-repo-server",
			},
		},
		"spec": map[string]interface{}{
			"backoffLimit": 2,
			"template": map[string]interface{}{
				"metadata": map[string]interface{}{
					"labels": map[string]string{
						"app.kubernetes.io/name": "zfs-repo-builder",
					},
				},
				"spec": podSpec,
			},
		},
	}

	payloadBytes, err := json.Marshal(jobPayload)
	if err != nil {
		return nil, err
	}

	path := fmt.Sprintf("/apis/batch/v1/namespaces/%s/jobs", c.namespace)
	resp, err := c.doReq(context.Background(), "POST", path, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("create job: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("create job error (%d): %s", resp.StatusCode, string(b))
	}

	now := time.Now()
	return &JobSummary{
		Name:              jobName,
		Namespace:         c.namespace,
		Status:            StatusPending,
		StartTime:         &now,
		Variant:           req.Variant,
		KernelVersion:     req.KernelVersion,
		ZfsVersion:        req.ZfsVersion,
		Task:              req.Task,
		Package:           req.Package,
		UnsupportedKernel: req.AllowUnsupportedKernel,
	}, nil
}

// Pod phases in which a pod's log can be followed.
const (
	podPending = "Pending"
	podRunning = "Running"
)

// findPod returns the pod of a job and its phase, or an empty name if there is none (yet).
func (c *RealClient) findPod(ctx context.Context, jobName string) (name, phase string, err error) {
	q := url.Values{"labelSelector": {"job-name=" + jobName}}
	resp, err := c.doReq(ctx, "GET", fmt.Sprintf("/api/v1/namespaces/%s/pods?%s", c.namespace, q.Encode()), nil)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("list pods (%d)", resp.StatusCode)
	}
	var podList struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Status struct {
				Phase string `json:"phase"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&podList); err != nil {
		return "", "", err
	}
	if len(podList.Items) == 0 {
		return "", "", nil
	}
	return podList.Items[0].Metadata.Name, podList.Items[0].Status.Phase, nil
}

// StreamLogs follows the log of a job's pod, or replays the persisted log file of a finished build.
func (c *RealClient) StreamLogs(ctx context.Context, jobName string) (<-chan string, error) {
	// The name ends up in a file path and in API queries.
	if !ValidJobName(jobName) {
		return nil, ErrJobNotFound
	}
	logFilePath := filepath.Join(c.repoDir, "logs", jobName+".log")

	// A finished build's pod may be gone already; its log file is complete.
	if _, err := os.Stat(logFilePath); err == nil {
		if _, phase, err := c.findPod(ctx, jobName); err != nil || (phase != podRunning && phase != podPending) {
			return streamFromFile(ctx, logFilePath)
		}
	}

	// Wait for the pod of a just created job (or for its log file to show up).
	timeout := time.After(10 * time.Second)
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	var podName string
	for {
		if name, _, err := c.findPod(ctx, jobName); err == nil && name != "" {
			podName = name
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timeout:
			if fileLines, fileErr := streamFromFile(ctx, logFilePath); fileErr == nil {
				return fileLines, nil
			}
			return nil, fmt.Errorf("timeout waiting for pod of job %s to be created", jobName)
		case <-ticker.C:
			if fileLines, fileErr := streamFromFile(ctx, logFilePath); fileErr == nil {
				return fileLines, nil
			}
		}
	}

	first, err := c.openContainerLog(ctx, podName, jobContainers[0])
	if err != nil {
		if fileLines, fileErr := streamFromFile(ctx, logFilePath); fileErr == nil {
			return fileLines, nil
		}
		return nil, fmt.Errorf("stream logs: %w", err)
	}
	lines := make(chan string, 100)
	go func() {
		defer close(lines)
		if !forwardLines(ctx, streamLines(ctx, first), lines) {
			return
		}
		for _, name := range jobContainers[1:] {
			body, err := c.waitContainerLog(ctx, podName, name)
			if err != nil {
				return
			}
			if !forwardLines(ctx, streamLines(ctx, body), lines) {
				return
			}
		}
	}()
	return lines, nil
}

// jobContainers are the containers of a job pod whose logs make up the job's log, in the order they run:
// the build step (an init container) and the index step. Pods of older jobs have only "builder".
var jobContainers = []string{"builder", "index"}

// openContainerLog follows the log of one container of a pod.
func (c *RealClient) openContainerLog(ctx context.Context, podName, container string) (io.ReadCloser, error) {
	q := url.Values{"follow": {"true"}, "container": {container}}
	logPath := fmt.Sprintf("/api/v1/namespaces/%s/pods/%s/log?%s", c.namespace, url.PathEscape(podName), q.Encode())
	resp, err := c.doReq(ctx, "GET", logPath, nil)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
		return nil, fmt.Errorf("log error (%d): %s", resp.StatusCode, string(b))
	}
	return resp.Body, nil
}

// waitContainerLog follows the log of a container that may not have started yet (the index step starts
// after the build step). It gives up after a minute, or at once when the pod has no such container.
func (c *RealClient) waitContainerLog(ctx context.Context, podName, container string) (io.ReadCloser, error) {
	deadline := time.Now().Add(time.Minute)
	for {
		body, err := c.openContainerLog(ctx, podName, container)
		if err == nil {
			return body, nil
		}
		waiting := strings.Contains(err.Error(), "PodInitializing") || strings.Contains(err.Error(), "waiting to start")
		if !waiting || time.Now().After(deadline) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(logRetryInterval):
		}
	}
}

// logRetryInterval is how often waitContainerLog asks again; tests shorten it.
var logRetryInterval = 2 * time.Second

// forwardLines copies lines until in ends; false when ctx was cancelled.
func forwardLines(ctx context.Context, in <-chan string, out chan<- string) bool {
	for line := range in {
		select {
		case <-ctx.Done():
			return false
		case out <- line:
		}
	}
	return ctx.Err() == nil
}

// jobBuilderImage returns the image build jobs copy the builder binary from: the configured one, else
// the image of the pod this service runs in, else the published image.
func (c *RealClient) jobBuilderImage(ctx context.Context) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.builderImage != "" {
		return c.builderImage
	}
	image, err := c.ownImage(ctx)
	if err != nil {
		log.Printf("[k8s] Cannot determine this service's image (%v), build jobs use %s; set BUILDER_IMAGE to override\n", err, defaultBuilderImage)
		return defaultBuilderImage
	}
	c.builderImage = image
	return image
}

// ownImage reads the image of the pod this service runs in (its name is the hostname).
func (c *RealClient) ownImage(ctx context.Context) (string, error) {
	if !c.inCluster {
		return "", fmt.Errorf("not running in a pod")
	}
	pod, err := os.Hostname()
	if err != nil {
		return "", err
	}
	resp, err := c.doReq(ctx, http.MethodGet, fmt.Sprintf("/api/v1/namespaces/%s/pods/%s", c.namespace, url.PathEscape(pod)), nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("get pod %s: status %d", pod, resp.StatusCode)
	}
	var p struct {
		Spec struct {
			Containers []struct {
				Image string `json:"image"`
			} `json:"containers"`
		} `json:"spec"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		return "", err
	}
	if len(p.Spec.Containers) == 0 || p.Spec.Containers[0].Image == "" {
		return "", fmt.Errorf("pod %s has no container image", pod)
	}
	return p.Spec.Containers[0].Image, nil
}

// newDockerRunner connects to Docker; build containers run this very binary in builder mode.
func newDockerRunner(cfg *config.Config) (*DockerClient, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("locate own binary: %w", err)
	}
	if err := CheckStaticBinary(exe); err != nil {
		return nil, err
	}
	return NewDockerClient(cfg.DockerHost, cfg.RepoName, cfg.RepoDir, cfg.DockerRepoMount, exe)
}
