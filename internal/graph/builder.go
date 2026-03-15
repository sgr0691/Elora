package graph

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/agentbox/elora/internal/types"
)

var (
	ErrNilExecutionID = fmt.Errorf("execution ID is required")
	ErrNilCommand     = fmt.Errorf("command is required")
	ErrNilResult      = fmt.Errorf("execution result is required")
)

type ProcessSnapshot struct {
	PID       int
	PPID      int
	Cmd       []string
	StartTime time.Time
	EndTime   time.Time
	Status    string
	ExitCode  int
}

type FSSnapshot struct {
	Path        string
	Op          string
	ContentHash string
	OldPath     string
}

type NetworkSnapshot struct {
	Host      string
	Port      int
	BytesIn   int64
	BytesOut  int64
	Timestamp time.Time
}

type ExecutionInput struct {
	ExecutionID     string
	Command         []string
	EnvironmentHash string
	StartTime       time.Time
	EndTime         time.Time
	ExitCode        int
	Processes       []ProcessSnapshot
	FSDiffs         []FSSnapshot
	NetworkCalls    []NetworkSnapshot
}

type GraphBuilder struct {
	logger *slog.Logger
}

func NewGraphBuilder(logger *slog.Logger) *GraphBuilder {
	if logger == nil {
		logger = slog.Default()
	}
	return &GraphBuilder{
		logger: logger,
	}
}

func (b *GraphBuilder) Build(ctx context.Context, input ExecutionInput) (*types.ExecutionGraph, error) {
	if err := b.validateInput(input); err != nil {
		return nil, fmt.Errorf("invalid execution input: %w", err)
	}

	b.logger.Info("building execution graph",
		"execution_id", input.ExecutionID,
		"process_count", len(input.Processes),
		"fs_diff_count", len(input.FSDiffs),
		"network_call_count", len(input.NetworkCalls),
	)

	graph := &types.ExecutionGraph{
		ExecutionID:     input.ExecutionID,
		EnvironmentHash: input.EnvironmentHash,
		Command:         input.Command,
		Timing: types.Timing{
			StartMS:    input.StartTime.UnixMilli(),
			DurationMS: input.EndTime.Sub(input.StartTime).Milliseconds(),
		},
		ExitStatus:   input.ExitCode,
		ProcessTree:  b.buildProcessTree(input.Processes),
		FSDiffs:      b.buildFSDiffs(input.FSDiffs),
		NetworkCalls: b.buildNetworkCalls(input.NetworkCalls),
	}

	b.logger.Info("execution graph built",
		"execution_id", input.ExecutionID,
		"duration_ms", graph.Timing.DurationMS,
		"exit_status", graph.ExitStatus,
	)

	return graph, nil
}

func (b *GraphBuilder) validateInput(input ExecutionInput) error {
	if input.ExecutionID == "" {
		return ErrNilExecutionID
	}
	if len(input.Command) == 0 {
		return ErrNilCommand
	}
	return nil
}

func (b *GraphBuilder) buildProcessTree(processes []ProcessSnapshot) []types.ProcessNode {
	if len(processes) == 0 {
		return nil
	}

	nodeMap := make(map[int]*types.ProcessNode)

	for _, p := range processes {
		node := types.ProcessNode{
			PID:     p.PID,
			Cmd:     joinCmd(p.Cmd),
			StartMs: p.StartTime.UnixMilli(),
			EndMs:   p.EndTime.UnixMilli(),
			Exited:  p.EndTime.After(time.Time{}),
		}

		if p.ExitCode != 0 || p.Status == "EXITED" || p.Status == "SUCCEEDED" || p.Status == "FAILED" {
			node.Exited = true
			node.ExitCode = &p.ExitCode
		}

		nodeMap[p.PID] = &node
	}

	for _, p := range processes {
		if p.PPID != 0 {
			parent, exists := nodeMap[p.PPID]
			if exists {
				parent.Children = append(parent.Children, p.PID)
			}
		}
	}

	result := make([]types.ProcessNode, 0, len(nodeMap))
	for _, node := range nodeMap {
		result = append(result, *node)
	}

	return result
}

func (b *GraphBuilder) buildFSDiffs(diffs []FSSnapshot) []types.FSDiff {
	if len(diffs) == 0 {
		return nil
	}

	result := make([]types.FSDiff, len(diffs))
	for i, d := range diffs {
		result[i] = types.FSDiff{
			Path:    d.Path,
			Op:      d.Op,
			NewHash: d.ContentHash,
			OldHash: "",
		}
	}

	return result
}

func (b *GraphBuilder) buildNetworkCalls(calls []NetworkSnapshot) []types.NetworkCall {
	if len(calls) == 0 {
		return nil
	}

	result := make([]types.NetworkCall, len(calls))
	for i, c := range calls {
		result[i] = types.NetworkCall{
			Host:      c.Host,
			Port:      c.Port,
			BytesIn:   c.BytesIn,
			BytesOut:  c.BytesOut,
			Timestamp: c.Timestamp,
			Protocol:  "tcp",
		}
	}

	return result
}

func joinCmd(cmd []string) string {
	if len(cmd) == 0 {
		return ""
	}
	result := cmd[0]
	for i := 1; i < len(cmd); i++ {
		result += " " + cmd[i]
	}
	return result
}
