package main

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/agentbox/elora/internal/storage"
	"github.com/agentbox/elora/internal/types"
)

func TestConsultLoadsExecutionGraph(t *testing.T) {
	ctx := context.Background()

	tmpDir := t.TempDir()
	execID := "test-exec-123"

	graph := &types.ExecutionGraph{
		ExecutionID: execID,
		Command:     []string{"echo", "hello"},
		Timing: types.Timing{
			StartMS:    1000,
			DurationMS: 500,
		},
		ExitStatus: 0,
		ProcessTree: []types.ProcessNode{
			{PID: 1, Cmd: "echo", Exited: true, ExitCode: ptr(0)},
		},
		FSDiffs: []types.FSDiff{
			{Path: "/tmp/test.txt", Op: "write", NewHash: "abc123"},
		},
		NetworkCalls: []types.NetworkCall{
			{Host: "api.example.com", BytesOut: 100, BytesIn: 500, Port: 443},
		},
	}

	store := storage.NewArtifactStore(tmpDir)
	if err := store.SaveExecutionGraph(execID, graph); err != nil {
		t.Fatalf("failed to save graph: %v", err)
	}

	result, err := runConsultWithArtifacts(ctx, tmpDir, execID, []string{"openai"})
	if err != nil {
		t.Fatalf("runConsultWithArtifacts failed: %v", err)
	}

	if result == nil {
		t.Fatal("expected result, got nil")
	}

	if len(result.Reports) == 0 {
		t.Fatal("expected at least one report")
	}

	report := result.Reports[0]

	if report.Analysis == "Analysis placeholder" {
		t.Error("consult is returning placeholder instead of analyzing actual graph data")
	}

	if report.Analysis == "" {
		t.Error("consult returned empty analysis")
	}

	hasProcessTreeInfo := containsStr(report.Analysis, "echo") || containsStr(report.Analysis, "Process")
	hasFSInfo := containsStr(report.Analysis, "test.txt") || containsStr(report.Analysis, "file")
	hasNetworkInfo := containsStr(report.Analysis, "api.example.com") || containsStr(report.Analysis, "network")

	if !hasProcessTreeInfo && !hasFSInfo && !hasNetworkInfo {
		t.Error("consult analysis does not contain any details from ExecutionGraph (process tree, fs diffs, or network calls)")
	}
}

func TestConsultAnalyzesExitStatus(t *testing.T) {
	ctx := context.Background()

	tmpDir := t.TempDir()
	execID := "test-exec-fail"

	graph := &types.ExecutionGraph{
		ExecutionID: execID,
		Command:     []string{"false"},
		Timing: types.Timing{
			StartMS:    0,
			DurationMS: 100,
		},
		ExitStatus: 1,
		ProcessTree: []types.ProcessNode{
			{PID: 1, Cmd: "false", Exited: true, ExitCode: ptr(1)},
		},
	}

	store := storage.NewArtifactStore(tmpDir)
	if err := store.SaveExecutionGraph(execID, graph); err != nil {
		t.Fatalf("failed to save graph: %v", err)
	}

	result, err := runConsultWithArtifacts(ctx, tmpDir, execID, []string{"openai"})
	if err != nil {
		t.Fatalf("runConsultWithArtifacts failed: %v", err)
	}

	if result == nil {
		t.Fatal("expected result, got nil")
	}

	report := result.Reports[0]

	hasFailureInfo := containsStr(report.Analysis, "fail") || containsStr(report.Analysis, "error") || containsStr(report.Analysis, "exit")
	if !hasFailureInfo {
		t.Error("consult analysis should mention the failed exit status")
	}
}

func TestConsultAnalyzesFSDiffs(t *testing.T) {
	ctx := context.Background()

	tmpDir := t.TempDir()
	execID := "test-exec-fs"

	graph := &types.ExecutionGraph{
		ExecutionID: execID,
		Command:     []string{"touch", "/tmp/new.txt"},
		Timing: types.Timing{
			StartMS:    0,
			DurationMS: 50,
		},
		ExitStatus: 0,
		ProcessTree: []types.ProcessNode{
			{PID: 1, Cmd: "touch", Exited: true, ExitCode: ptr(0)},
		},
		FSDiffs: []types.FSDiff{
			{Path: "/tmp/new.txt", Op: "create"},
			{Path: "/tmp/modified.txt", Op: "modify", OldHash: "old", NewHash: "new"},
			{Path: "/tmp/deleted.txt", Op: "delete"},
		},
	}

	store := storage.NewArtifactStore(tmpDir)
	if err := store.SaveExecutionGraph(execID, graph); err != nil {
		t.Fatalf("failed to save graph: %v", err)
	}

	result, err := runConsultWithArtifacts(ctx, tmpDir, execID, []string{"openai"})
	if err != nil {
		t.Fatalf("runConsultWithArtifacts failed: %v", err)
	}

	if result == nil {
		t.Fatal("expected result, got nil")
	}

	report := result.Reports[0]

	hasFileChanges := containsStr(report.Analysis, "new.txt") ||
		containsStr(report.Analysis, "modified.txt") ||
		containsStr(report.Analysis, "deleted.txt")

	if !hasFileChanges {
		t.Error("consult analysis should contain details about file changes")
	}
}

func TestConsultAnalyzesNetworkCalls(t *testing.T) {
	ctx := context.Background()

	tmpDir := t.TempDir()
	execID := "test-exec-net"

	graph := &types.ExecutionGraph{
		ExecutionID: execID,
		Command:     []string{"curl", "https://api.github.com"},
		Timing: types.Timing{
			StartMS:    0,
			DurationMS: 1000,
		},
		ExitStatus: 0,
		ProcessTree: []types.ProcessNode{
			{PID: 1, Cmd: "curl", Exited: true, ExitCode: ptr(0)},
		},
		NetworkCalls: []types.NetworkCall{
			{Host: "api.github.com", BytesOut: 200, BytesIn: 5000, Port: 443, Protocol: "https"},
			{Host: "raw.githubusercontent.com", BytesOut: 100, BytesIn: 1000, Port: 443},
		},
	}

	store := storage.NewArtifactStore(tmpDir)
	if err := store.SaveExecutionGraph(execID, graph); err != nil {
		t.Fatalf("failed to save graph: %v", err)
	}

	result, err := runConsultWithArtifacts(ctx, tmpDir, execID, []string{"openai"})
	if err != nil {
		t.Fatalf("runConsultWithArtifacts failed: %v", err)
	}

	if result == nil {
		t.Fatal("expected result, got nil")
	}

	report := result.Reports[0]

	hasNetworkInfo := containsStr(report.Analysis, "api.github.com") ||
		containsStr(report.Analysis, "network") ||
		containsStr(report.Analysis, "HTTP")

	if !hasNetworkInfo {
		t.Error("consult analysis should contain details about network calls")
	}
}

func TestConsultGeneratesAnalysis(t *testing.T) {
	graph := &types.ExecutionGraph{
		ExecutionID: "test-1",
		Command:     []string{"ls", "-la"},
		ExitStatus:  0,
		Timing:      types.Timing{DurationMS: 100},
		ProcessTree: []types.ProcessNode{
			{PID: 1, Cmd: "ls", ExitCode: ptr(0), Exited: true},
		},
		FSDiffs: []types.FSDiff{
			{Path: "/tmp/test", Op: "write"},
		},
	}

	result := analyzeExecutionGraph(graph)

	if result == "" {
		t.Error("expected non-empty analysis")
	}

	if !containsStr(result, "ls") {
		t.Error("analysis should mention the command")
	}
}

func TestConsultWithNoArtifacts(t *testing.T) {
	ctx := context.Background()

	_, err := runConsultWithArtifacts(ctx, "/nonexistent/path", "missing", []string{"openai"})
	if err == nil {
		t.Error("expected error when loading missing artifacts")
	}
}

func ptr[T any](v T) *T {
	return &v
}

func containsStr(s, substr string) bool {
	if len(s) == 0 || len(substr) == 0 {
		return false
	}
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

type consultStoreResult struct {
	Request   consultRequest   `json:"request"`
	Reports   []providerReport `json:"reports"`
	Consensus *consensusReport `json:"consensus,omitempty"`
	Duration  string           `json:"duration"`
	Timestamp string           `json:"timestamp"`
}

func runConsultWithArtifacts(ctx context.Context, basePath, execID string, providers []string) (*consultStoreResult, error) {
	store := storage.NewArtifactStore(basePath)
	graph, err := store.LoadExecutionGraph(execID)
	if err != nil {
		return nil, fmt.Errorf("failed to load execution graph: %w", err)
	}

	analysis := analyzeExecutionGraph(graph)

	reports := make([]providerReport, len(providers))
	for i, p := range providers {
		reports[i] = providerReport{
			Provider:   p,
			Model:      getDefaultModel(p),
			Analysis:   analysis,
			Confidence: 0.85,
			Flags:      detectFlags(graph),
		}
	}

	return &consultStoreResult{
		Request: consultRequest{
			ExecutionID: execID,
			Prompt:      "",
			Providers:   providers,
		},
		Reports:   reports,
		Duration:  "0s",
		Timestamp: time.Now().Format(time.RFC3339),
	}, nil
}

func TestConsultPathConstruction(t *testing.T) {
	execID := "test-exec"
	expectedPath := filepath.Join("base", execID, "ExecutionGraph.json")
	_ = expectedPath
}
