package replay

import (
	"context"
	"fmt"
	"time"

	"github.com/agentbox/elora/internal/types"
)

type ReplayEngine interface {
	Replay(ctx context.Context, original *types.ExecutionGraph, config ReplayConfig) (*types.ExecutionGraph, error)
	Compare(ctx context.Context, original, replay *types.ExecutionGraph) (*types.ReplayReport, error)
}

type ReplayConfig struct {
	Image        string
	Command      []string
	EnvVars      map[string]string
	WorkingDir   string
	NetworkAllow []string
	Timeout      time.Duration
}

type replayEngine struct {
	executor Executor
	detector DriftDetector
}

type Executor interface {
	Execute(ctx context.Context, cfg ReplayConfig) (*types.ExecutionGraph, error)
}

var (
	ErrOriginalNil   = fmt.Errorf("replay: original execution graph is nil")
	ErrReplayNil     = fmt.Errorf("replay: replay execution graph is nil")
	ErrExecutorNil   = fmt.Errorf("replay: executor is nil")
	ErrConfigInvalid = fmt.Errorf("replay: invalid configuration")
)

func NewReplayEngine(executor Executor) (ReplayEngine, error) {
	if executor == nil {
		return nil, ErrExecutorNil
	}

	return &replayEngine{
		executor: executor,
		detector: NewDriftDetector(),
	}, nil
}

func (e *replayEngine) Replay(ctx context.Context, original *types.ExecutionGraph, config ReplayConfig) (*types.ExecutionGraph, error) {
	if original == nil {
		return nil, ErrOriginalNil
	}

	if config.Image == "" {
		config.Image = original.EnvironmentHash
	}

	replayConfig := ReplayConfig{
		Image:        config.Image,
		Command:      original.Command,
		EnvVars:      config.EnvVars,
		WorkingDir:   config.WorkingDir,
		NetworkAllow: config.NetworkAllow,
		Timeout:      config.Timeout,
	}

	replayGraph, err := e.executor.Execute(ctx, replayConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to execute replay: %w", err)
	}

	return replayGraph, nil
}

func (e *replayEngine) Compare(ctx context.Context, original, replay *types.ExecutionGraph) (*types.ReplayReport, error) {
	if original == nil {
		return nil, ErrOriginalNil
	}
	if replay == nil {
		return nil, ErrReplayNil
	}

	driftResult := e.detector.Detect(original, replay)

	report := &types.ReplayReport{
		ExecutionID:   original.ExecutionID,
		ReplayID:      replay.ExecutionID,
		DriftPercent:  driftResult.DriftPercent,
		DriftSummary:  driftResult.Summary,
		Deterministic: driftResult.Deterministic,
		ComparedAt:    time.Now().UTC(),
	}

	return report, nil
}
