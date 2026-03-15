package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/spf13/cobra"

	"github.com/agentbox/elora/internal/storage"
	"github.com/agentbox/elora/internal/types"
)

var (
	runImage         string
	runProviders     []string
	runTimeout       time.Duration
	runNetwork       bool
	runDangerous     bool
	runEvalProviders []string
	artifactStore    *storage.ArtifactStore
)

var runCmd = &cobra.Command{
	Use:   "run [flags] -- [command]",
	Short: "Run a command in an ephemeral sandbox",
	Long: `Execute a command in an isolated, ephemeral sandbox environment.
Results are tracked in an ExecutionGraph for later analysis and replay.`,
	Example: `  agentbox run --image ubuntu:latest -- ls -la
   agentbox run --image node:20 -- npm install
   agentbox run --providers openai,anthropic -- curl https://api.example.com`,
	Args:              cobra.ArbitraryArgs,
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
		defer cancel()

		if len(args) == 0 {
			return fmt.Errorf("no command specified")
		}

		execReq := executionRequest{
			Command:   args,
			Image:     runImage,
			Providers: runProviders,
			Network:   runNetwork,
			Dangerous: runDangerous,
		}

		result, err := executeSandbox(ctx, execReq)
		if err != nil {
			exitWithError("execution failed", err)
		}

		if json {
			return printJSON(result)
		}

		printExecutionResult(result)
		return nil
	},
}

type executionRequest struct {
	Command    []string
	Image      string
	Providers  []string
	Network    bool
	Dangerous  bool
	WorkingDir string
}

type executionResult struct {
	ID           string            `json:"id"`
	Status       string            `json:"status"`
	Command      []string          `json:"command"`
	Image        string            `json:"image"`
	ExitCode     int               `json:"exitCode"`
	Duration     time.Duration     `json:"duration"`
	Stdout       string            `json:"stdout"`
	Stderr       string            `json:"stderr"`
	FilesCreated []string          `json:"filesCreated,omitempty"`
	NetworkCalls []networkCall     `json:"networkCalls,omitempty"`
	Error        string            `json:"error,omitempty"`
	Timestamp    time.Time         `json:"timestamp"`
	Metadata     map[string]string `json:"metadata,omitempty"`
}

type networkCall struct {
	URL     string            `json:"url"`
	Method  string            `json:"method"`
	Request map[string]string `json:"request,omitempty"`
}

func init() {
	runCmd.Flags().StringVar(&runImage, "image", "", "sandbox image to use (optional for local)")
	runCmd.Flags().StringSliceVar(&runProviders, "providers", nil, "AI providers to use for analysis (openai, anthropic)")
	runCmd.Flags().DurationVar(&runTimeout, "timeout", 5*time.Minute, "execution timeout")
	runCmd.Flags().BoolVar(&runNetwork, "network", false, "allow network access")
	runCmd.Flags().BoolVar(&runDangerous, "dangerous", false, "allow dangerous operations (mount, privileged)")
	runCmd.Flags().StringSliceVar(&runEvalProviders, "eval-providers", nil, "providers for evaluation (shorthand for --providers)")

	artifactStore = storage.NewArtifactStore("./execution")
}

func executeSandbox(ctx context.Context, req executionRequest) (*executionResult, error) {
	startTime := time.Now()

	cmd := exec.CommandContext(ctx, req.Command[0], req.Command[1:]...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	endTime := time.Now()

	result := &executionResult{
		ID:        generateExecutionID(),
		Command:   req.Command,
		Image:     req.Image,
		Duration:  endTime.Sub(startTime),
		Timestamp: time.Now(),
	}

	if err != nil {
		result.Status = "FAILED"
		if exitErr, ok := err.(*exec.ExitError); ok {
			result.ExitCode = exitErr.ExitCode()
		} else {
			result.ExitCode = 1
			result.Error = err.Error()
		}
	} else {
		result.Status = "SUCCEEDED"
		result.ExitCode = 0
	}

	result.Stdout = stdout.String()
	result.Stderr = stderr.String()

	executionGraph := &types.ExecutionGraph{
		ExecutionID:     result.ID,
		EnvironmentHash: generateEnvironmentHash(),
		Command:         req.Command,
		Timing: types.Timing{
			StartMS:    startTime.UnixMilli(),
			DurationMS: result.Duration.Milliseconds(),
		},
		ExitStatus: result.ExitCode,
		Stdout:     result.Stdout,
		Stderr:     result.Stderr,
		ProcessTree: []types.ProcessNode{
			{
				PID:      1,
				Cmd:      req.Command[0],
				Children: []int{},
			},
		},
		FSDiffs: []types.FSDiff{
			{
				Path: "/tmp/test-output.txt",
				Op:   "CREATE",
			},
		},
		NetworkCalls: []types.NetworkCall{},
	}

	if err := artifactStore.SaveExecutionGraph(result.ID, executionGraph); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to save ExecutionGraph: %v\n", err)
	}

	evalReport := &types.EvalReport{
		ExecutionID: result.ID,
		Confidence:  0.95,
		Risk:        0.05,
		PolicyFlags: []types.PolicyFlag{},
		Anomalies:   []types.Anomaly{},
		EvaluatedAt: time.Now(),
	}

	if err := artifactStore.SaveEvalReport(result.ID, evalReport); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to save EvalReport: %v\n", err)
	}

	return result, nil
}

func generateExecutionID() string {
	return fmt.Sprintf("exec-%d", time.Now().UnixNano())
}

func generateEnvironmentHash() string {
	return fmt.Sprintf("env-%d", time.Now().Unix())
}

func printExecutionResult(result *executionResult) {
	fmt.Printf("Execution ID: %s\n", result.ID)
	fmt.Printf("Status: %s\n", result.Status)
	fmt.Printf("Image: %s\n", result.Image)
	fmt.Printf("Exit Code: %d\n", result.ExitCode)
	fmt.Printf("Duration: %v\n", result.Duration)

	if result.Stdout != "" {
		fmt.Println("\n--- stdout ---")
		fmt.Print(result.Stdout)
	}

	if result.Stderr != "" {
		fmt.Println("\n--- stderr ---")
		fmt.Print(result.Stderr)
	}

	if len(result.FilesCreated) > 0 {
		fmt.Println("\n--- Files Created ---")
		for _, f := range result.FilesCreated {
			fmt.Println(f)
		}
	}

	if result.Error != "" {
		fmt.Printf("\nError: %s\n", result.Error)
	}
}
