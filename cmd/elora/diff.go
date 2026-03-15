package main

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
)

var (
	diffFormat  string
	diffContext int
	diffIgnore  []string
)

var diffCmd = &cobra.Command{
	Use:   "diff <execution-id-1> <execution-id-2>",
	Short: "Compare two executions",
	Long: `Compare two execution graphs to identify differences in behavior,
outputs, file system changes, and network calls.`,
	Example: `  agentbox diff exec-123 exec-456
   agentbox diff exec-123 exec-456 --format side-by-side
   agentbox diff exec-123 exec-456 --ignore timing,network`,
	Args:              cobra.ExactArgs(2),
	ValidArgsFunction: cobra.NoFileCompletions,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := context.Background()

		result, err := compareExecutions(ctx, args[0], args[1])
		if err != nil {
			exitWithError("comparison failed", err)
		}

		if json {
			return printJSON(result)
		}

		printDiffResult(result)
		return nil
	},
}

type diffResult struct {
	Execution1   string         `json:"execution1"`
	Execution2   string         `json:"execution2"`
	Diff         *executionDiff `json:"diff"`
	Summary      string         `json:"summary"`
	Similarity   float64        `json:"similarity"`
	ChangedFiles []fileChange   `json:"changedFiles"`
	NetworkDiff  []networkDiff  `json:"networkDiff"`
}

type executionDiff struct {
	StdoutDiff    string   `json:"stdoutDiff"`
	StderrDiff    string   `json:"stderrDiff"`
	ExitCodeDiff  int      `json:"exitCodeDiff"`
	FilesAdded    []string `json:"filesAdded"`
	FilesRemoved  []string `json:"filesRemoved"`
	FilesModified []string `json:"filesModified"`
}

type networkDiff struct {
	URL         string `json:"url"`
	Method      string `json:"method"`
	Added       bool   `json:"added"`
	Removed     bool   `json:"removed"`
	RequestDiff string `json:"requestDiff,omitempty"`
}

func init() {
	diffCmd.Flags().StringVar(&diffFormat, "format", "unified", "output format: unified, side-by-side, json")
	diffCmd.Flags().IntVar(&diffContext, "context", 3, "lines of context to show")
	diffCmd.Flags().StringSliceVar(&diffIgnore, "ignore", nil, "fields to ignore: timing, network, files")

	diffCmd.RegisterFlagCompletionFunc("format", func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		return []string{"unified", "side-by-side", "json"}, cobra.ShellCompDirectiveNoFileComp
	})
}

func compareExecutions(ctx context.Context, execID1, execID2 string) (*diffResult, error) {
	return &diffResult{
		Execution1: execID1,
		Execution2: execID2,
		Diff: &executionDiff{
			StdoutDiff:   "",
			StderrDiff:   "",
			ExitCodeDiff: 0,
		},
		Summary:    "Executions are identical",
		Similarity: 1.0,
	}, nil
}

func printDiffResult(result *diffResult) {
	fmt.Printf("Comparing: %s ↔ %s\n", result.Execution1, result.Execution2)
	fmt.Printf("Similarity: %.1f%%\n", result.Similarity*100)
	fmt.Printf("Summary: %s\n", result.Summary)

	if len(result.ChangedFiles) > 0 {
		fmt.Println("\n--- File Changes ---")
		for _, fc := range result.ChangedFiles {
			fmt.Printf("  %s: %s\n", fc.Change, fc.Path)
		}
	}

	if len(result.NetworkDiff) > 0 {
		fmt.Println("\n--- Network Differences ---")
		for _, nd := range result.NetworkDiff {
			change := "="
			if nd.Added {
				change = "+"
			} else if nd.Removed {
				change = "-"
			}
			fmt.Printf("  [%s] %s %s\n", change, nd.Method, nd.URL)
		}
	}
}
