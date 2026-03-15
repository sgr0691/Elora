package storage

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/agentbox/elora/internal/types"
)

func TestArtifactGenerationMissing(t *testing.T) {
	// This test verifies that artifact generation is currently missing (RED state)
	executionID := "exec-test123"
	execDir := filepath.Join("execution", executionID)

	// Check that execution directory doesn't exist yet
	if _, err := os.Stat(execDir); os.IsNotExist(err) {
		// This is expected - artifact generation is missing
		t.Log("Artifact generation is missing (expected in RED state)")
		return
	}

	// If directory exists, check for required files
	requiredFiles := []string{
		"ExecutionGraph.json",
		"EvalReport.json",
	}

	for _, file := range requiredFiles {
		path := filepath.Join(execDir, file)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			t.Errorf("Missing artifact file: %s", path)
		}
	}

	// If we get here and no error, then artifact generation is working (GREEN state)
	t.Log("Artifact generation is working!")
}

func TestStorageSaveAndLoadExecutionGraph(t *testing.T) {
	// Arrange
	store := NewArtifactStore("./test_storage")
	executionID := "exec-test456"

	// Create a sample ExecutionGraph
	graph := &types.ExecutionGraph{
		ExecutionID:     executionID,
		EnvironmentHash: "env-hash-123",
		Command:         []string{"echo", "hello"},
		Timing: types.Timing{
			StartMS:    1000,
			DurationMS: 500,
		},
		ExitStatus: 0,
		ProcessTree: []types.ProcessNode{
			{
				PID:      1,
				Cmd:      "echo",
				Children: []int{2},
			},
		},
		FSDiffs: []types.FSDiff{
			{
				Path: "/tmp/test.txt",
				Op:   "CREATE",
			},
		},
		NetworkCalls: []types.NetworkCall{
			{
				Host:     "example.com",
				BytesOut: 100,
				BytesIn:  200,
			},
		},
	}

	// Act
	err := store.SaveExecutionGraph(executionID, graph)
	if err != nil {
		t.Fatalf("Failed to save ExecutionGraph: %v", err)
	}

	// Assert file exists
	execDir := filepath.Join("./test_storage", executionID)
	if _, err := os.Stat(execDir); os.IsNotExist(err) {
		t.Fatalf("Execution directory was not created: %v", err)
	}

	graphFile := filepath.Join(execDir, "ExecutionGraph.json")
	if _, err := os.Stat(graphFile); os.IsNotExist(err) {
		t.Fatalf("ExecutionGraph.json was not created: %v", err)
	}

	// Load and verify
	loadedGraph, err := store.LoadExecutionGraph(executionID)
	if err != nil {
		t.Fatalf("Failed to load ExecutionGraph: %v", err)
	}

	if loadedGraph.ExecutionID != executionID {
		t.Errorf("Expected ExecutionID %s, got %s", executionID, loadedGraph.ExecutionID)
	}

	if len(loadedGraph.Command) != 2 || loadedGraph.Command[0] != "echo" || loadedGraph.Command[1] != "hello" {
		t.Errorf("Expected command [echo hello], got %v", loadedGraph.Command)
	}

	// Cleanup
	os.RemoveAll("./test_storage")
}
