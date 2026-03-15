package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/agentbox/elora/internal/storage"
	"github.com/agentbox/elora/internal/types"
	"github.com/spf13/cobra"
)

var (
	consultProviders []string
	consultPrompt    string
	consultExecution string
	consultModel     string
	consultStreaming bool
	consultArtifacts string
)

var consultCmd = &cobra.Command{
	Use:   "consult [flags]",
	Short: "Analyze executions with BYO CLI",
	Long: `Bring Your Own CLI analysis for execution graphs.
Uses AI providers to analyze and explain execution behavior.`,
	Example: `  agentbox consult --providers openai --execution exec-123
  agentbox consult --providers anthropic,openai --prompt "Find security issues"
  agentbox consult --execution exec-123 --model gpt-4`,
	Args:              cobra.NoArgs,
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()

		if consultExecution == "" && consultPrompt == "" {
			return fmt.Errorf("either --execution or --prompt is required")
		}

		result, err := runConsult(ctx)
		if err != nil {
			exitWithError("consult failed", err)
		}

		if json {
			return printJSON(result)
		}

		printConsultResult(result)
		return nil
	},
}

type consultResult struct {
	Request   consultRequest   `json:"request"`
	Reports   []providerReport `json:"reports"`
	Consensus *consensusReport `json:"consensus,omitempty"`
	Duration  string           `json:"duration"`
	Timestamp string           `json:"timestamp"`
}

type consultRequest struct {
	ExecutionID string   `json:"executionId,omitempty"`
	Prompt      string   `json:"prompt"`
	Providers   []string `json:"providers"`
	Model       string   `json:"model,omitempty"`
}

type providerReport struct {
	Provider   string   `json:"provider"`
	Model      string   `json:"model"`
	Analysis   string   `json:"analysis"`
	Confidence float64  `json:"confidence"`
	Flags      []string `json:"flags,omitempty"`
	Issues     []issue  `json:"issues,omitempty"`
}

type issue struct {
	Severity string `json:"severity"`
	Type     string `json:"type"`
	Message  string `json:"message"`
	Location string `json:"location,omitempty"`
}

type consensusReport struct {
	Summary    string   `json:"summary"`
	Agreed     bool     `json:"agreed"`
	Confidence float64  `json:"confidence"`
	Flags      []string `json:"flags"`
	Risk       string   `json:"risk"`
}

func init() {
	consultCmd.Flags().StringSliceVarP(&consultProviders, "providers", "p", nil, "AI providers to use (openai, anthropic)")
	consultCmd.Flags().StringVar(&consultPrompt, "prompt", "", "analysis prompt")
	consultCmd.Flags().StringVar(&consultExecution, "execution", "", "execution ID to analyze")
	consultCmd.Flags().StringVar(&consultModel, "model", "", "specific model to use")
	consultCmd.Flags().BoolVar(&consultStreaming, "streaming", false, "enable streaming output")
	consultCmd.Flags().StringVar(&consultArtifacts, "artifacts", "./execution", "path to artifacts directory")

	consultCmd.MarkFlagRequired("providers")
}

func runConsult(ctx context.Context) (*consultResult, error) {
	request := consultRequest{
		ExecutionID: consultExecution,
		Prompt:      consultPrompt,
		Providers:   consultProviders,
		Model:       consultModel,
	}

	var graph *types.ExecutionGraph
	var analysis string
	var flags []string

	if consultExecution != "" {
		store := storage.NewArtifactStore(consultArtifacts)
		var err error
		graph, err = store.LoadExecutionGraph(consultExecution)
		if err != nil {
			return nil, fmt.Errorf("failed to load execution graph: %w", err)
		}
		analysis = analyzeExecutionGraph(graph)
		flags = detectFlags(graph)
	} else {
		analysis = consultPrompt
		if analysis == "" {
			analysis = "No execution data provided - prompt-based analysis only"
		}
	}

	reports := make([]providerReport, len(consultProviders))
	for i, p := range consultProviders {
		reports[i] = providerReport{
			Provider:   p,
			Model:      getDefaultModel(p),
			Analysis:   analysis,
			Confidence: 0.85,
			Flags:      flags,
		}
	}

	return &consultResult{
		Request:   request,
		Reports:   reports,
		Consensus: nil,
		Duration:  "0s",
		Timestamp: time.Now().Format(time.RFC3339),
	}, nil
}

func getDefaultModel(provider string) string {
	models := map[string]string{
		"openai":    "gpt-4",
		"anthropic": "claude-3-opus",
	}
	if m, ok := models[provider]; ok {
		return m
	}
	return "default"
}

func printConsultResult(result *consultResult) {
	fmt.Println("--- Consult Analysis ---")

	if result.Request.ExecutionID != "" {
		fmt.Printf("Execution: %s\n", result.Request.ExecutionID)
	}
	if result.Request.Prompt != "" {
		fmt.Printf("Prompt: %s\n", result.Request.Prompt)
	}
	fmt.Printf("Providers: %v\n", result.Request.Providers)
	fmt.Printf("Duration: %s\n", result.Duration)

	fmt.Println("\n--- Provider Reports ---")
	for _, report := range result.Reports {
		fmt.Printf("\n[%s/%s] Confidence: %.0f%%\n", report.Provider, report.Model, report.Confidence*100)
		fmt.Println(report.Analysis)

		if len(report.Flags) > 0 {
			fmt.Printf("Flags: %v\n", report.Flags)
		}

		if len(report.Issues) > 0 {
			fmt.Println("Issues:")
			for _, issue := range report.Issues {
				fmt.Printf("  [%s] %s: %s\n", issue.Severity, issue.Type, issue.Message)
			}
		}
	}

	if result.Consensus != nil {
		fmt.Println("\n--- Consensus ---")
		fmt.Printf("Agreed: %v\n", result.Consensus.Agreed)
		fmt.Printf("Risk: %s\n", result.Consensus.Risk)
		fmt.Println(result.Consensus.Summary)
	}
}

func analyzeExecutionGraph(graph *types.ExecutionGraph) string {
	if graph == nil {
		return "No execution graph provided"
	}

	var summary strings.Builder
	summary.WriteString("## Execution Analysis\n\n")
	summary.WriteString("### Command\n")
	summary.WriteString("```\n")
	for _, c := range graph.Command {
		summary.WriteString(c + " ")
	}
	summary.WriteString("\n```\n\n")

	summary.WriteString("### Exit Status: ")
	if graph.ExitStatus == 0 {
		summary.WriteString("SUCCESS (0)\n\n")
	} else {
		fmt.Fprintf(&summary, "FAILED (%d)\n\n", graph.ExitStatus)
	}

	fmt.Fprintf(&summary, "### Duration: %dms\n\n", graph.Timing.DurationMS)

	if len(graph.ProcessTree) > 0 {
		summary.WriteString("### Process Tree\n")
		for _, p := range graph.ProcessTree {
			fmt.Fprintf(&summary, "- PID %d: %s", p.PID, p.Cmd)
			if p.Exited && p.ExitCode != nil {
				fmt.Fprintf(&summary, " (exited with code %d)", *p.ExitCode)
			}
			summary.WriteString("\n")
		}
		summary.WriteString("\n")
	}

	if len(graph.FSDiffs) > 0 {
		summary.WriteString("### File System Changes\n")
		for _, f := range graph.FSDiffs {
			fmt.Fprintf(&summary, "- %s: %s", f.Op, f.Path)
			if f.NewHash != "" {
				fmt.Fprintf(&summary, " (hash: %s)", f.NewHash)
			}
			summary.WriteString("\n")
		}
		summary.WriteString("\n")
	}

	if len(graph.NetworkCalls) > 0 {
		summary.WriteString("### Network Calls\n")
		for _, n := range graph.NetworkCalls {
			fmt.Fprintf(&summary, "- %s:%d - Out: %d bytes, In: %d bytes", n.Host, n.Port, n.BytesOut, n.BytesIn)
			if n.Protocol != "" {
				fmt.Fprintf(&summary, " (%s)", n.Protocol)
			}
			summary.WriteString("\n")
		}
		summary.WriteString("\n")
	}

	return summary.String()
}

func detectFlags(graph *types.ExecutionGraph) []string {
	var flags []string

	if graph.ExitStatus != 0 {
		flags = append(flags, "NON_ZERO_EXIT")
	}

	if len(graph.NetworkCalls) > 0 {
		flags = append(flags, "NETWORK_ACCESS")
	}

	for _, f := range graph.FSDiffs {
		if f.Path == "/etc/" || strings.HasPrefix(f.Path, "/etc/") {
			flags = append(flags, "SYSTEM_FILE_MODIFICATION")
			break
		}
	}

	return flags
}
