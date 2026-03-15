package sandbox

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/image"
	dockerclient "github.com/docker/docker/client"
)

type DockerConfig struct {
	Image        string
	Timeout      time.Duration
	NetworkAllow []string
	CPUQuota     int64
	MemoryLimit  int64
}

type dockerRunner struct {
	client    *dockerclient.Client
	sessionID string
	config    DockerConfig
	execCfg   Config
	result    ExecutionResult
	graph     *ExecutionGraph
	running   bool
	mu        sync.Mutex
	container string
	waitCh    <-chan container.WaitResponse
	errCh     <-chan error
	completed bool
}

func NewDockerRunner(ctx context.Context, cfg DockerConfig) (SandboxRunner, error) {
	dockerClient, err := dockerclient.NewClientWithOpts(dockerclient.FromEnv, dockerclient.WithAPIVersionNegotiation())
	if err != nil {
		return nil, fmt.Errorf("failed to create Docker client: %w", err)
	}

	return &dockerRunner{
		client: dockerClient,
		config: cfg,
		result: ExecutionResult{
			Processes:    []ProcessInfo{},
			FileOps:      []FileOperation{},
			NetworkCalls: []NetworkCall{},
		},
		graph: &ExecutionGraph{
			StartTime: time.Now(),
		},
	}, nil
}

func (r *dockerRunner) SetSessionID(id string) {
	r.sessionID = id
}

func (r *dockerRunner) Run(ctx context.Context, cfg Config, command []string) (ExecutionResult, error) {
	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return ExecutionResult{}, ErrAlreadyRun
	}

	r.execCfg = cfg
	r.running = true
	r.graph = &ExecutionGraph{
		SessionID: r.sessionID,
		StartTime: time.Now(),
	}

	r.mu.Unlock()

	pullCtx, pullCancel := context.WithTimeout(ctx, cfg.Timeout)
	defer pullCancel()

	reader, err := r.client.ImagePull(pullCtx, cfg.Image, image.PullOptions{})
	if err != nil {
		r.mu.Lock()
		r.running = false
		r.mu.Unlock()
		return ExecutionResult{}, fmt.Errorf("failed to pull image %s: %w", cfg.Image, err)
	}
	io.Copy(io.Discard, reader)
	reader.Close()

	hostConfig := &container.HostConfig{
		Resources: container.Resources{
			Memory: r.config.MemoryLimit,
		},
	}

	if cfg.NetworkAllow != nil && len(cfg.NetworkAllow) > 0 {
		hostConfig.NetworkMode = "none"
	}

	resp, err := r.client.ContainerCreate(ctx, &container.Config{
		Image:        cfg.Image,
		Cmd:          command,
		AttachStdout: true,
		AttachStderr: true,
		Tty:          false,
	}, hostConfig, nil, nil, "")
	if err != nil {
		r.mu.Lock()
		r.running = false
		r.mu.Unlock()
		return ExecutionResult{}, fmt.Errorf("failed to create container: %w", err)
	}

	r.mu.Lock()
	r.container = resp.ID
	r.graph.RootProcess = &ProcessNode{
		Info: ProcessInfo{
			PID:    1,
			PPID:   0,
			CMD:    command,
			Start:  time.Now(),
			Status: "RUNNING",
		},
	}
	r.mu.Unlock()

	err = r.client.ContainerStart(ctx, r.container, container.StartOptions{})
	if err != nil {
		r.mu.Lock()
		r.running = false
		r.mu.Unlock()
		return ExecutionResult{}, fmt.Errorf("failed to start container: %w", err)
	}

	r.mu.Lock()
	r.waitCh, r.errCh = r.client.ContainerWait(ctx, r.container, container.WaitConditionNotRunning)
	r.mu.Unlock()

	go r.waitForCompletion(ctx)

	return r.result, nil
}

func (r *dockerRunner) waitForCompletion(ctx context.Context) {
	r.mu.Lock()
	waitCh := r.waitCh
	errCh := r.errCh
	r.mu.Unlock()

	var status container.WaitResponse

	select {
	case s := <-waitCh:
		status = s
	case e := <-errCh:
		r.mu.Lock()
		r.graph.RootProcess.Info.Status = "FAILED"
		r.result.Error = e.Error()
		r.result.ExitCode = 1
		r.mu.Unlock()
		r.completeExecution()
		return
	case <-ctx.Done():
		r.client.ContainerKill(ctx, r.container, "SIGKILL")
		r.mu.Lock()
		r.graph.RootProcess.Info.Status = "KILLED"
		r.result.ExitCode = -1
		r.mu.Unlock()
		r.completeExecution()
		return
	}

	r.mu.Lock()
	if status.StatusCode == 0 {
		r.graph.RootProcess.Info.Status = "SUCCEEDED"
	} else {
		r.graph.RootProcess.Info.Status = "FAILED"
	}
	r.result.ExitCode = int(status.StatusCode)
	r.mu.Unlock()

	r.completeExecution()
}

func (r *dockerRunner) completeExecution() {
	r.mu.Lock()
	defer r.mu.Unlock()

	logs, err := r.getLogsUnsafe()
	if err == nil {
		r.result.Output = logs
	}

	r.graph.RootProcess.Info.End = time.Now()
	r.graph.EndTime = time.Now()
	r.result.Duration = r.graph.EndTime.Sub(r.graph.StartTime)
	r.result.Processes = append(r.result.Processes, r.graph.RootProcess.Info)
	r.completed = true
	r.running = false
}

func (r *dockerRunner) getLogsUnsafe() (string, error) {
	if r.container == "" {
		return "", fmt.Errorf("no container")
	}

	reader, err := r.client.ContainerLogs(context.Background(), r.container, container.LogsOptions{
		ShowStdout: true,
		ShowStderr: true,
	})
	if err != nil {
		return "", fmt.Errorf("failed to get logs: %w", err)
	}
	defer reader.Close()

	var buf bytes.Buffer
	io.Copy(&buf, reader)
	return buf.String(), nil
}

func (r *dockerRunner) Wait(ctx context.Context) error {
	r.mu.Lock()
	if !r.running && !r.completed {
		r.mu.Unlock()
		return ErrNotRunning
	}
	waitCh := r.waitCh
	r.mu.Unlock()

	if waitCh == nil {
		return nil
	}

	select {
	case status := <-waitCh:
		r.mu.Lock()
		if status.StatusCode == 0 {
			r.graph.RootProcess.Info.Status = "SUCCEEDED"
		} else {
			r.graph.RootProcess.Info.Status = "FAILED"
		}
		r.graph.RootProcess.Info.End = time.Now()
		r.graph.EndTime = time.Now()
		r.result.Duration = r.graph.EndTime.Sub(r.graph.StartTime)
		r.result.Processes = append(r.result.Processes, r.graph.RootProcess.Info)
		r.completed = true
		r.running = false
		r.mu.Unlock()
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *dockerRunner) Kill(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.running && !r.completed {
		return ErrNotRunning
	}

	if r.container == "" {
		r.running = false
		r.completed = true
		return ErrNotRunning
	}

	err := r.client.ContainerKill(ctx, r.container, "SIGKILL")
	if err != nil {
		return fmt.Errorf("failed to kill container: %w", err)
	}

	r.graph.RootProcess.Info.Status = "KILLED"
	r.graph.RootProcess.Info.End = time.Now()
	r.graph.EndTime = time.Now()

	r.result.ExitCode = -1
	r.result.Duration = r.graph.EndTime.Sub(r.graph.StartTime)
	r.result.Processes = append(r.result.Processes, r.graph.RootProcess.Info)

	r.running = false
	r.completed = true

	return nil
}

func (r *dockerRunner) Status(ctx context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.running {
		return "STOPPED", nil
	}

	if r.container == "" {
		return "STOPPED", nil
	}

	info, err := r.client.ContainerInspect(ctx, r.container)
	if err != nil {
		return "UNKNOWN", nil
	}

	if info.State.Running {
		return "RUNNING", nil
	}

	return "STOPPED", nil
}

func (r *dockerRunner) Graph(ctx context.Context) (*ExecutionGraph, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.graph == nil {
		return nil, ErrNotFound
	}

	graphCopy := &ExecutionGraph{
		SessionID:    r.graph.SessionID,
		RootProcess:  r.graph.RootProcess,
		FileDiffs:    r.graph.FileDiffs,
		NetworkCalls: r.graph.NetworkCalls,
		StartTime:    r.graph.StartTime,
		EndTime:      r.graph.EndTime,
	}

	return graphCopy, nil
}

func (r *dockerRunner) Logs(ctx context.Context) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.getLogsUnsafe()
}
