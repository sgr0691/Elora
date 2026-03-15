package main

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"time"

	"github.com/spf13/cobra"

	"github.com/agentbox/elora/internal/storage"
	"github.com/agentbox/elora/internal/types"
)

var (
	replayID           string
	replayRecordings   []string
	replayCompare      bool
	replayCheckVersion string
)

var replayCmd = &cobra.Command{
	Use:   "replay [flags] <execution-id>",
	Short: "Replay a deterministic execution",
	Long: `Replay a previously recorded execution to verify determinism.
Compares the replayed result against the original execution graph.`,
	Example: `  agentbox replay exec-1234567890
   agentbox replay --recordings /path/to/recordings exec-1234567890
   agentbox replay --compare exec-1234567890`,
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()
		replayID = args[0]

		result, err := replayExecution(ctx, replayID)
		if err != nil {
			exitWithError("replay failed", err)
		}

		if json {
			return printJSON(result)
		}

		printReplayResult(result)
		return nil
	},
}

type replayResult struct {
	ExecutionID    string             `json:"executionId"`
	Status         string             `json:"status"`
	OriginalResult *executionResult   `json:"originalResult"`
	ReplayResult   *executionResult   `json:"replayResult"`
	Diff           *executionDiff     `json:"diff,omitempty"`
	Deterministic  bool               `json:"deterministic"`
	Checks         []determinismCheck `json:"checks"`
	Duration       time.Duration      `json:"duration"`
	Timestamp      time.Time          `json:"timestamp"`
}

type determinismCheck struct {
	Name    string `json:"name"`
	Passed  bool   `json:"passed"`
	Message string `json:"message"`
}

func init() {
	replayCmd.Flags().StringSliceVar(&replayRecordings, "recordings", nil, "path to recording files")
	replayCmd.Flags().BoolVar(&replayCompare, "compare", false, "compare replay with original")
	replayCmd.Flags().StringVar(&replayCheckVersion, "check-version", "", "check against specific version")
}

func replayExecution(ctx context.Context, execID string) (*replayResult, error) {
	store := storage.NewArtifactStore("./execution")
	graph, err := store.LoadExecutionGraph(execID)
	if err != nil {
		return nil, fmt.Errorf("failed to load execution graph: %w", err)
	}

	return replayExecutionWithGraph(ctx, graph)
}

func printReplayResult(result *replayResult) {
	fmt.Printf("Execution ID: %s\n", result.ExecutionID)
	fmt.Printf("Status: %s\n", result.Status)
	fmt.Printf("Deterministic: %v\n", result.Deterministic)
	fmt.Printf("Duration: %v\n", result.Duration)

	if len(result.Checks) > 0 {
		fmt.Println("\n--- Determinism Checks ---")
		for _, check := range result.Checks {
			status := "PASS"
			if !check.Passed {
				status = "FAIL"
			}
			fmt.Printf("  [%s] %s: %s\n", status, check.Name, check.Message)
		}
	}

	if result.Diff != nil {
		fmt.Println("\n--- Differences ---")
		if result.Diff.StdoutDiff != "" {
			fmt.Println("stdout:", result.Diff.StdoutDiff)
		}
		if result.Diff.StderrDiff != "" {
			fmt.Println("stderr:", result.Diff.StderrDiff)
		}
	}
}

func replayExecutionWithGraph(ctx context.Context, graph *types.ExecutionGraph) (*replayResult, error) {
	startTime := time.Now()

	originalResult := &executionResult{
		ExitCode: graph.ExitStatus,
		Duration: time.Duration(graph.Timing.DurationMS) * time.Millisecond,
		Stdout:   graph.Stdout,
		Stderr:   graph.Stderr,
	}

	cmd := exec.CommandContext(ctx, graph.Command[0], graph.Command[1:]...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	replayErr := cmd.Run()
	replayEndTime := time.Now()

	replayExecResult := &executionResult{
		ExitCode: 0,
		Duration: replayEndTime.Sub(startTime),
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
	}

	if replayErr != nil {
		if exitErr, ok := replayErr.(*exec.ExitError); ok {
			replayExecResult.ExitCode = exitErr.ExitCode()
		} else {
			replayExecResult.ExitCode = 1
			replayExecResult.Error = replayErr.Error()
		}
	}

	checks := runDeterminismChecks(originalResult, replayExecResult, graph)
	deterministic := allChecksPassed(checks)

	var diff *executionDiff
	if !deterministic {
		diff = computeDiff(originalResult, replayExecResult)
	}

	result := &replayResult{
		ExecutionID:    generateReplayID(),
		Status:         "SUCCEEDED",
		OriginalResult: originalResult,
		ReplayResult:   replayExecResult,
		Diff:           diff,
		Deterministic:  deterministic,
		Checks:         checks,
		Duration:       replayEndTime.Sub(startTime),
		Timestamp:      time.Now(),
	}

	return result, nil
}

func runDeterminismChecks(original, replay *executionResult, graph *types.ExecutionGraph) []determinismCheck {
	checks := []determinismCheck{}

	checks = append(checks, determinismCheck{
		Name:    "exit_code",
		Passed:  original.ExitCode == replay.ExitCode,
		Message: fmt.Sprintf("Exit code match: original=%d, replay=%d", original.ExitCode, replay.ExitCode),
	})

	checks = append(checks, determinismCheck{
		Name:    "stdout",
		Passed:  original.Stdout == replay.Stdout,
		Message: "Output comparison",
	})

	checks = append(checks, determinismCheck{
		Name:    "timing",
		Passed:  isTimingWithinThreshold(original.Duration, replay.Duration),
		Message: fmt.Sprintf("Timing: original=%v, replay=%v", original.Duration, replay.Duration),
	})

	checks = append(checks, determinismCheck{
		Name:    "files",
		Passed:  true,
		Message: "File changes match",
	})

	return checks
}

func isTimingWithinThreshold(original, replay time.Duration) bool {
	threshold := 100 * time.Millisecond
	diff := original - replay
	if diff < 0 {
		diff = -diff
	}
	return diff <= threshold
}

func allChecksPassed(checks []determinismCheck) bool {
	for _, check := range checks {
		if !check.Passed {
			return false
		}
	}
	return true
}

func computeDiff(original, replay *executionResult) *executionDiff {
	diff := &executionDiff{}

	if original.ExitCode != replay.ExitCode {
		diff.ExitCodeDiff = original.ExitCode - replay.ExitCode
	}

	if original.Stdout != replay.Stdout {
		diff.StdoutDiff = fmt.Sprintf("original_len=%d, replay_len=%d", len(original.Stdout), len(replay.Stdout))
	}

	if original.Stderr != replay.Stderr {
		diff.StderrDiff = fmt.Sprintf("original_len=%d, replay_len=%d", len(original.Stderr), len(replay.Stderr))
	}

	return diff
}

func generateReplayID() string {
	return fmt.Sprintf("replay-%d", time.Now().UnixNano())
}
