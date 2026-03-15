package sandbox

import (
	"context"
	"time"
)

type ErrRunner struct {
	message string
}

func (e *ErrRunner) Error() string {
	return e.message
}

func NewErrRunner(msg string) *ErrRunner {
	return &ErrRunner{message: msg}
}

var (
	ErrNotFound     = NewErrRunner("sandbox: resource not found")
	ErrNotRunning   = NewErrRunner("sandbox: not running")
	ErrAlreadyRun   = NewErrRunner("sandbox: already running")
	ErrImageInvalid = NewErrRunner("sandbox: invalid image")
)

type Config struct {
	Image        string
	Timeout      time.Duration
	NetworkAllow []string
	CPUQuota     int64
	MemoryLimit  int64
}

type ProcessInfo struct {
	PID    int
	PPID   int
	CMD    []string
	Start  time.Time
	End    time.Time
	Status string
}

type FileOperation struct {
	Path      string
	Operation string
	Mode      string
	Size      int64
	Timestamp time.Time
}

type NetworkCall struct {
	Host      string
	Port      int
	BytesIn   int64
	BytesOut  int64
	Timestamp time.Time
	Allowed   bool
}

type ExecutionResult struct {
	ExitCode     int
	Duration     time.Duration
	Processes    []ProcessInfo
	FileOps      []FileOperation
	NetworkCalls []NetworkCall
	Output       string
	Error        string
}

type ExecutionGraph struct {
	SessionID    string
	RootProcess  *ProcessNode
	FileDiffs    []FileDiff
	NetworkCalls []NetworkCall
	StartTime    time.Time
	EndTime      time.Time
}

type ProcessNode struct {
	Info     ProcessInfo
	Children []*ProcessNode
}

type FileDiff struct {
	Path        string
	Operation   string
	ContentHash string
	OldPath     string
}

type SandboxRunner interface {
	Run(ctx context.Context, cfg Config, command []string) (ExecutionResult, error)
	Wait(ctx context.Context) error
	Kill(ctx context.Context) error
	Status(ctx context.Context) (string, error)
	Graph(ctx context.Context) (*ExecutionGraph, error)
}

type runner struct {
	cfg     Config
	result  ExecutionResult
	graph   *ExecutionGraph
	running bool
}

func NewRunner() SandboxRunner {
	return &runner{}
}

func (r *runner) Run(ctx context.Context, cfg Config, command []string) (ExecutionResult, error) {
	if r.running {
		return ExecutionResult{}, ErrAlreadyRun
	}

	r.cfg = cfg
	r.running = true
	r.graph = &ExecutionGraph{
		StartTime: time.Now(),
	}

	r.graph.RootProcess = &ProcessNode{
		Info: ProcessInfo{
			PID:    1,
			PPID:   0,
			CMD:    command,
			Start:  time.Now(),
			Status: "RUNNING",
		},
	}

	r.result = ExecutionResult{
		Processes:    []ProcessInfo{},
		FileOps:      []FileOperation{},
		NetworkCalls: []NetworkCall{},
	}

	go r.execute(ctx, command)

	return r.result, nil
}

func (r *runner) execute(ctx context.Context, command []string) {
	time.Sleep(10 * time.Millisecond)

	r.graph.RootProcess.Info.Status = "SUCCEEDED"
	r.graph.RootProcess.Info.End = time.Now()
	r.graph.EndTime = time.Now()

	r.result.ExitCode = 0
	r.result.Duration = r.graph.EndTime.Sub(r.graph.StartTime)
	r.result.Processes = append(r.result.Processes, r.graph.RootProcess.Info)
	r.running = false
}

func (r *runner) Wait(ctx context.Context) error {
	if !r.running {
		return ErrNotRunning
	}

	for r.running {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}

	return nil
}

func (r *runner) Kill(ctx context.Context) error {
	if !r.running {
		return ErrNotRunning
	}

	r.graph.RootProcess.Info.Status = "KILLED"
	r.graph.RootProcess.Info.End = time.Now()
	r.graph.EndTime = time.Now()

	r.result.ExitCode = -1
	r.result.Duration = r.graph.EndTime.Sub(r.graph.StartTime)
	r.result.Processes = append(r.result.Processes, r.graph.RootProcess.Info)
	r.running = false

	return nil
}

func (r *runner) Status(ctx context.Context) (string, error) {
	if r.running {
		return "RUNNING", nil
	}
	return "STOPPED", nil
}

func (r *runner) Graph(ctx context.Context) (*ExecutionGraph, error) {
	if r.graph == nil {
		return nil, ErrNotFound
	}
	return r.graph, nil
}
