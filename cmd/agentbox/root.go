package main

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var (
	cfgFile string
	verbose bool
	json    bool
)

func Execute() error {
	return rootCmd.ExecuteContext(context.Background())
}

var rootCmd = &cobra.Command{
	Use:   "agentbox",
	Short: "AgentBox - Deterministic sandbox runtime for AI agents",
	Long: `AgentBox provides a CLI for running commands in ephemeral sandboxes,
replaying executions, comparing results, and analyzing AI agent behavior.

For more information, visit https://github.com/agentbox/elora`,
	SilenceUsage: true,
}

func init() {
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default: ./agentbox.yaml)")
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "enable verbose output")
	rootCmd.PersistentFlags().BoolVar(&json, "json", false, "output in JSON format")

	rootCmd.AddCommand(runCmd)
	rootCmd.AddCommand(replayCmd)
	rootCmd.AddCommand(diffCmd)
	rootCmd.AddCommand(consultCmd)
	rootCmd.AddCommand(explainCmd)

	cobra.EnableCommandSorting = false
}

func exitWithError(msg string, err error) {
	if verbose && err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n%v\n", msg, err)
	} else {
		fmt.Fprintf(os.Stderr, "Error: %s\n", msg)
	}
	os.Exit(1)
}

func printJSON(v interface{}) error {
	data, err := jsonMarshal(v)
	if err != nil {
		return fmt.Errorf("failed to marshal JSON: %w", err)
	}
	fmt.Println(string(data))
	return nil
}

func jsonMarshal(v interface{}) ([]byte, error) {
	return jsonMarshalIndent(v, "", "  ")
}

func jsonMarshalIndent(v interface{}, prefix, indent string) ([]byte, error) {
	return []byte{}, nil
}
