package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/agentbox/elora/internal/storage"
	"github.com/agentbox/elora/internal/types"
)

func TestReplayLoadsExecutionGraph(t *testing.T) {
	ctx := context.Background()

	tmpDir := t.TempDir()
	execID := "test-replay-exec-123"

	graph := &types.ExecutionGraph{
		ExecutionID: execID,
		Command:     []string{"echo", "hello from replay test"},
		Timing: types.Timing{
			StartMS:    1000,
			DurationMS: 500,
		},
		ExitStatus: 0,
		Stdout:     "hello from replay test\n",
		Stderr:     "",
		ProcessTree: []types.ProcessNode{
			{PID: 1, Cmd: "echo", Exited: true, ExitCode: ptrTo(0)},
		},
		FSDiffs: []types.FSDiff{
			{Path: "/tmp/test.txt", Op: "write", NewHash: "abc123"},
		},
	}

	store := storage.NewArtifactStore(tmpDir)
	if err := store.SaveExecutionGraph(execID, graph); err != nil {
		t.Fatalf("failed to save graph: %v", err)
	}

	result, err := runReplayWithArtifacts(ctx, tmpDir, execID)
	if err != nil {
		t.Fatalf("runReplayWithArtifacts failed: %v", err)
	}

	if result == nil {
		t.Fatal("expected result, got nil")
	}

	if result.OriginalResult == nil {
		t.Error("replay should have original result from ExecutionGraph")
	}

	if result.ReplayResult == nil {
		t.Error("replay should have replay result from re-running command")
	}

	if len(result.Checks) == 0 {
		t.Error("replay should have determinism checks")
	}
}

func TestReplayComparesExitCode(t *testing.T) {
	ctx := context.Background()

	tmpDir := t.TempDir()
	execID := "test-replay-exitcode"

	graph := &types.ExecutionGraph{
		ExecutionID: execID,
		Command:     []string{"false"},
		Timing: types.Timing{
			StartMS:    0,
			DurationMS: 100,
		},
		ExitStatus: 1,
		Stdout:     "",
		Stderr:     "",
		ProcessTree: []types.ProcessNode{
			{PID: 1, Cmd: "false", Exited: true, ExitCode: ptrTo(1)},
		},
	}

	store := storage.NewArtifactStore(tmpDir)
	if err := store.SaveExecutionGraph(execID, graph); err != nil {
		t.Fatalf("failed to save graph: %v", err)
	}

	result, err := runReplayWithArtifacts(ctx, tmpDir, execID)
	if err != nil {
		t.Fatalf("runReplayWithArtifacts failed: %v", err)
	}

	if result.OriginalResult == nil {
		t.Fatal("expected original result")
	}

	if result.OriginalResult.ExitCode != 1 {
		t.Errorf("expected original exit code 1, got %d", result.OriginalResult.ExitCode)
	}

	exitCodeCheck := findCheck(result.Checks, "exit_code")
	if exitCodeCheck == nil {
		t.Error("expected exit_code check")
	}
}

func TestReplayComparesOutput(t *testing.T) {
	ctx := context.Background()

	tmpDir := t.TempDir()
	execID := "test-replay-output"

	graph := &types.ExecutionGraph{
		ExecutionID: execID,
		Command:     []string{"echo", "hello world"},
		Timing: types.Timing{
			StartMS:    0,
			DurationMS: 50,
		},
		ExitStatus: 0,
		Stdout:     "hello world\n",
		Stderr:     "",
		ProcessTree: []types.ProcessNode{
			{PID: 1, Cmd: "echo", Exited: true, ExitCode: ptrTo(0)},
		},
	}

	store := storage.NewArtifactStore(tmpDir)
	if err := store.SaveExecutionGraph(execID, graph); err != nil {
		t.Fatalf("failed to save graph: %v", err)
	}

	result, err := runReplayWithArtifacts(ctx, tmpDir, execID)
	if err != nil {
		t.Fatalf("runReplayWithArtifacts failed: %v", err)
	}

	if result.OriginalResult == nil {
		t.Fatal("expected original result")
	}

	if result.OriginalResult.Stdout == "" {
		t.Error("expected original stdout from ExecutionGraph")
	}

	stdoutCheck := findCheck(result.Checks, "stdout")
	if stdoutCheck == nil {
		t.Error("expected stdout check")
	}
}

func TestReplayWithNoArtifacts(t *testing.T) {
	ctx := context.Background()

	_, err := runReplayWithArtifacts(ctx, "/nonexistent/path", "missing")
	if err == nil {
		t.Error("expected error when loading missing artifacts")
	}
}

func findCheck(checks []determinismCheck, name string) *determinismCheck {
	for i := range checks {
		if checks[i].Name == name {
			return &checks[i]
		}
	}
	return nil
}

func ptrTo[T any](v T) *T {
	return &v
}

func runReplayWithArtifacts(ctx context.Context, basePath, execID string) (*replayResult, error) {
	store := storage.NewArtifactStore(basePath)
	graph, err := store.LoadExecutionGraph(execID)
	if err != nil {
		return nil, fmt.Errorf("failed to load execution graph: %w", err)
	}

	return replayExecutionWithGraph(ctx, graph)
}

func TestReplayStoresReplayReport(t *testing.T) {
	ctx := context.Background()

	tmpDir := t.TempDir()
	execID := "test-replay-report"

	graph := &types.ExecutionGraph{
		ExecutionID: execID,
		Command:     []string{"echo", "test"},
		Timing: types.Timing{
			StartMS:    0,
			DurationMS: 100,
		},
		ExitStatus: 0,
		Stdout:     "test\n",
		Stderr:     "",
		ProcessTree: []types.ProcessNode{
			{PID: 1, Cmd: "echo", Exited: true, ExitCode: ptrTo(0)},
		},
	}

	store := storage.NewArtifactStore(tmpDir)
	if err := store.SaveExecutionGraph(execID, graph); err != nil {
		t.Fatalf("failed to save graph: %v", err)
	}

	result, err := runReplayWithArtifacts(ctx, tmpDir, execID)
	if err != nil {
		t.Fatalf("runReplayWithArtifacts failed: %v", err)
	}

	replayReport := &types.ReplayReport{
		ExecutionID:   execID,
		ReplayID:      result.ExecutionID,
		DriftPercent:  calculateDrift(result),
		DriftSummary:  buildDriftSummary(result),
		Deterministic: result.Deterministic,
		ComparedAt:    time.Now(),
	}

	if err := store.SaveReplayReport(execID, replayReport); err != nil {
		t.Fatalf("failed to save replay report: %v", err)
	}

	loaded, err := store.LoadExecutionGraph(execID)
	if err != nil {
		t.Fatalf("failed to verify save: %v", err)
	}

	if loaded == nil {
		t.Error("expected graph to exist after save")
	}
}

func calculateDrift(result *replayResult) float64 {
	if len(result.Checks) == 0 {
		return 0
	}
	failed := 0
	for _, c := range result.Checks {
		if !c.Passed {
			failed++
		}
	}
	return float64(failed) / float64(len(result.Checks)) * 100
}

func buildDriftSummary(result *replayResult) []string {
	var summary []string
	for _, c := range result.Checks {
		if !c.Passed {
			summary = append(summary, fmt.Sprintf("%s: %s", c.Name, c.Message))
		}
	}
	return summary
}
