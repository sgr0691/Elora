package main

import (
	"context"
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/agentbox/elora/internal/storage"
	"github.com/agentbox/elora/internal/types"
)

var (
	explainExecution string
	explainFormat    string
	explainLevel     string
	explainArtifacts string
)

var explainCmd = &cobra.Command{
	Use:   "explain [flags] <execution-id>",
	Short: "Generate human-friendly execution summaries",
	Long: `Create human-readable explanations of execution graphs,
including process trees, file changes, and network activity.`,
	Example: `  agentbox explain exec-123
   agentbox explain exec-123 --level detailed
   agentbox explain exec-123 --format markdown`,
	Args:              cobra.ExactArgs(1),
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()
		explainExecution = args[0]

		result, err := generateExplanation(ctx, explainExecution)
		if err != nil {
			exitWithError("explain failed", err)
		}

		if json {
			return printJSON(result)
		}

		printExplanation(result)
		return nil
	},
}

type explanation struct {
	ExecutionID  string          `json:"executionId"`
	Summary      string          `json:"summary"`
	ProcessTree  *processTree    `json:"processTree,omitempty"`
	FileChanges  []fileChange    `json:"fileChanges"`
	NetworkCalls []networkCall   `json:"networkCalls"`
	Timeline     []timelineEvent `json:"timeline"`
	Explanation  string          `json:"explanation"`
	Format       string          `json:"format"`
}

type processTree struct {
	Root processNode `json:"root"`
}

type processNode struct {
	PID      int           `json:"pid"`
	Command  string        `json:"command"`
	Children []processNode `json:"children,omitempty"`
	ExitCode int           `json:"exitCode"`
}

type timelineEvent struct {
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type"`
	Message   string    `json:"message"`
	Details   string    `json:"details,omitempty"`
}

type fileChange struct {
	Path   string `json:"path"`
	Change string `json:"change"`
}

func init() {
	explainCmd.Flags().StringVar(&explainFormat, "format", "text", "output format: text, markdown, json")
	explainCmd.Flags().StringVar(&explainLevel, "level", "summary", "detail level: brief, summary, detailed")
	explainCmd.Flags().StringVar(&explainArtifacts, "artifacts", "./execution", "path to artifacts directory")

	explainCmd.RegisterFlagCompletionFunc("format", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return []string{"text", "markdown", "json"}, cobra.ShellCompDirectiveNoFileComp
	})

	explainCmd.RegisterFlagCompletionFunc("level", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return []string{"brief", "summary", "detailed"}, cobra.ShellCompDirectiveNoFileComp
	})
}

func generateExplanation(ctx context.Context, execID string) (*explanation, error) {
	store := storage.NewArtifactStore(explainArtifacts)
	graph, err := store.LoadExecutionGraph(execID)
	if err != nil {
		return nil, fmt.Errorf("failed to load execution graph: %w", err)
	}

	return buildExplanationFromGraph(graph), nil
}

func buildExplanationFromGraph(graph *types.ExecutionGraph) *explanation {
	summary := "Command executed successfully"
	if graph.ExitStatus != 0 {
		summary = fmt.Sprintf("Command failed with exit code %d", graph.ExitStatus)
	}

	exp := &explanation{
		ExecutionID: graph.ExecutionID,
		Summary:     summary,
		Explanation: generateDetailedExplanation(graph),
		Format:      explainFormat,
		Timeline: []timelineEvent{
			{
				Timestamp: time.UnixMilli(graph.Timing.StartMS),
				Type:      "start",
				Message:   "Execution started",
			},
			{
				Timestamp: time.UnixMilli(graph.Timing.StartMS + graph.Timing.DurationMS),
				Type:      "complete",
				Message:   summary,
			},
		},
	}

	if len(graph.ProcessTree) > 0 {
		exp.ProcessTree = &processTree{
			Root: convertProcessNode(graph.ProcessTree),
		}
	}

	for _, fs := range graph.FSDiffs {
		exp.FileChanges = append(exp.FileChanges, fileChange{
			Path:   fs.Path,
			Change: fs.Op,
		})
	}

	for _, nc := range graph.NetworkCalls {
		exp.NetworkCalls = append(exp.NetworkCalls, networkCall{
			URL:    fmt.Sprintf("%s:%d", nc.Host, nc.Port),
			Method: "TCP",
		})
	}

	return exp
}

func convertProcessNode(nodes []types.ProcessNode) processNode {
	if len(nodes) == 0 {
		return processNode{}
	}
	root := nodes[0]
	children := []processNode{}
	for _, child := range nodes[1:] {
		children = append(children, convertProcessNode([]types.ProcessNode{child}))
	}
	exitCode := 0
	if root.ExitCode != nil {
		exitCode = *root.ExitCode
	}
	return processNode{
		PID:      root.PID,
		Command:  root.Cmd,
		Children: children,
		ExitCode: exitCode,
	}
}

func generateDetailedExplanation(graph *types.ExecutionGraph) string {
	var explanation string

	if graph.ExitStatus == 0 {
		explanation = fmt.Sprintf("The execution completed successfully with exit code 0.\n")
	} else {
		explanation = fmt.Sprintf("The execution failed with exit code %d.\n", graph.ExitStatus)
	}

	explanation += fmt.Sprintf("Total duration: %dms.\n", graph.Timing.DurationMS)

	if len(graph.ProcessTree) > 0 {
		explanation += fmt.Sprintf("Executed %d process(es).\n", len(graph.ProcessTree))
	}

	if len(graph.FSDiffs) > 0 {
		explanation += fmt.Sprintf("Modified %d file(s).\n", len(graph.FSDiffs))
		for _, fs := range graph.FSDiffs {
			explanation += fmt.Sprintf("  - %s: %s\n", fs.Op, fs.Path)
		}
	}

	if len(graph.NetworkCalls) > 0 {
		explanation += fmt.Sprintf("Made %d network call(s).\n", len(graph.NetworkCalls))
	}

	return explanation
}

func printExplanation(exp *explanation) {
	switch explainFormat {
	case "markdown":
		printMarkdownExplanation(exp)
	case "json":
		printJSON(exp)
	default:
		printTextExplanation(exp)
	}
}

func printTextExplanation(exp *explanation) {
	fmt.Printf("Execution: %s\n", exp.ExecutionID)
	fmt.Printf("Summary: %s\n", exp.Summary)
	fmt.Println()

	if len(exp.Timeline) > 0 {
		fmt.Println("--- Timeline ---")
		for _, t := range exp.Timeline {
			fmt.Printf("  %s: %s\n", t.Type, t.Message)
		}
		fmt.Println()
	}

	fmt.Println("--- Explanation ---")
	fmt.Println(exp.Explanation)

	if explainLevel == "detailed" || explainLevel == "summary" {
		if len(exp.FileChanges) > 0 {
			fmt.Println("\n--- File Changes ---")
			for _, fc := range exp.FileChanges {
				fmt.Printf("  %s: %s\n", fc.Change, fc.Path)
			}
		}

		if len(exp.NetworkCalls) > 0 {
			fmt.Println("\n--- Network Calls ---")
			for _, nc := range exp.NetworkCalls {
				fmt.Printf("  %s %s\n", nc.Method, nc.URL)
			}
		}
	}
}

func printMarkdownExplanation(exp *explanation) {
	fmt.Printf("# Execution: %s\n\n", exp.ExecutionID)
	fmt.Printf("## Summary\n\n%s\n\n", exp.Summary)

	if len(exp.Timeline) > 0 {
		fmt.Println("## Timeline")
		for _, t := range exp.Timeline {
			fmt.Printf("- **%s**: %s\n", t.Type, t.Message)
		}
		fmt.Println()
	}

	fmt.Println("## Explanation")
	fmt.Println(exp.Explanation)

	if len(exp.FileChanges) > 0 {
		fmt.Println("## File Changes")
		for _, fc := range exp.FileChanges {
			fmt.Printf("- `%s`: %s\n", fc.Change, fc.Path)
		}
	}
}
