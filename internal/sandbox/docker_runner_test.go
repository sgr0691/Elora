package sandbox

import (
	"context"
	"testing"
	"time"

	"github.com/docker/docker/client"
)

func TestDockerRunner_Run(t *testing.T) {
	ctx := context.Background()

	dockerClient, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		t.Skip("Docker not available:", err)
	}
	defer dockerClient.Close()

	runner, err := NewDockerRunner(ctx, DockerConfig{
		Image:   "alpine:latest",
		Timeout: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("Failed to create Docker runner: %v", err)
	}

	result, err := runner.Run(ctx, Config{
		Image:   "alpine:latest",
		Timeout: 30 * time.Second,
	}, []string{"echo", "hello from docker"})

	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	err = runner.Wait(ctx)
	if err != nil {
		t.Fatalf("Wait failed: %v", err)
	}

	if result.ExitCode != 0 {
		t.Errorf("Expected exit code 0, got %d. Error: %s", result.ExitCode, result.Error)
	}

	dockerRunner := runner.(*dockerRunner)
	logs, err := dockerRunner.Logs(ctx)
	if err != nil {
		t.Logf("Failed to get logs: %v", err)
	}

	if logs == "" && result.Output == "" {
		t.Error("Expected output, got empty string")
	}
}

func TestDockerRunner_Graph(t *testing.T) {
	ctx := context.Background()

	dockerClient, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		t.Skip("Docker not available:", err)
	}
	defer dockerClient.Close()

	runner, err := NewDockerRunner(ctx, DockerConfig{
		Image:   "alpine:latest",
		Timeout: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("Failed to create Docker runner: %v", err)
	}

	dockerRunner, ok := runner.(*dockerRunner)
	if !ok {
		t.Fatal("Expected dockerRunner type")
	}
	sessionID := "test-session-123"
	dockerRunner.sessionID = sessionID

	_, err = runner.Run(ctx, Config{
		Image:   "alpine:latest",
		Timeout: 30 * time.Second,
	}, []string{"echo", "test"})

	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	err = runner.Wait(ctx)
	if err != nil {
		t.Fatalf("Wait failed: %v", err)
	}

	t.Logf("Wait completed")
	time.Sleep(100 * time.Millisecond)

	graph, err := runner.Graph(ctx)
	t.Logf("Graph: %+v", graph)
	if err != nil {
		t.Fatalf("Graph failed: %v", err)
	}

	if graph.SessionID != sessionID {
		t.Errorf("Expected session ID %s, got %s", sessionID, graph.SessionID)
	}

	if graph.RootProcess == nil {
		t.Error("Expected root process in graph")
	}

	if graph.StartTime.IsZero() {
		t.Error("Expected start time to be set")
	}

	if graph.EndTime.IsZero() {
		t.Error("Expected end time to be set")
	}
}

func TestDockerRunner_Kill(t *testing.T) {
	ctx := context.Background()

	dockerClient, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		t.Skip("Docker not available:", err)
	}
	defer dockerClient.Close()

	runner, err := NewDockerRunner(ctx, DockerConfig{
		Image:   "alpine:latest",
		Timeout: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("Failed to create Docker runner: %v", err)
	}

	_, err = runner.Run(ctx, Config{
		Image:   "alpine:latest",
		Timeout: 30 * time.Second,
	}, []string{"sleep", "10"})

	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	err = runner.Kill(ctx)
	if err != nil {
		t.Fatalf("Kill failed: %v", err)
	}

	status, err := runner.Status(ctx)
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}

	if status != "STOPPED" && status != "KILLED" {
		t.Errorf("Expected status STOPPED or KILLED, got %s", status)
	}
}

func TestDockerRunner_Status(t *testing.T) {
	ctx := context.Background()

	dockerClient, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		t.Skip("Docker not available:", err)
	}
	defer dockerClient.Close()

	runner, err := NewDockerRunner(ctx, DockerConfig{
		Image:   "alpine:latest",
		Timeout: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("Failed to create Docker runner: %v", err)
	}

	status, err := runner.Status(ctx)
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}

	if status != "STOPPED" {
		t.Errorf("Expected initial status STOPPED, got %s", status)
	}

	_, err = runner.Run(ctx, Config{
		Image:   "alpine:latest",
		Timeout: 30 * time.Second,
	}, []string{"sleep", "5"})

	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	time.Sleep(1 * time.Second)

	t.Logf("Checking status...")
	status, err = runner.Status(ctx)
	t.Logf("Status: %s, err: %v", status, err)
	if err != nil {
		t.Fatalf("Status failed: %v", err)
	}

	if status != "RUNNING" {
		t.Errorf("Expected status RUNNING, got %s", status)
	}
}
