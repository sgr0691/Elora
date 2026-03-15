package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/agentbox/elora/internal/types"
)

type ReportGenerator struct {
	outputDir string
}

func NewReportGenerator(outputDir string) *ReportGenerator {
	return &ReportGenerator{
		outputDir: outputDir,
	}
}

func (g *ReportGenerator) Generate(ctx context.Context, report *types.EvalReport) ([]byte, error) {
	if report == nil {
		return nil, fmt.Errorf("nil report provided")
	}

	if report.EvaluatedAt.IsZero() {
		report.EvaluatedAt = time.Now().UTC()
	}

	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to marshal eval report: %w", err)
	}

	return data, nil
}

func (g *ReportGenerator) Save(ctx context.Context, report *types.EvalReport, filename string) error {
	if g.outputDir != "" {
		if err := os.MkdirAll(g.outputDir, 0755); err != nil {
			return fmt.Errorf("failed to create output directory: %w", err)
		}
		filename = filepath.Join(g.outputDir, filename)
	}

	data, err := g.Generate(ctx, report)
	if err != nil {
		return err
	}

	if err := os.WriteFile(filename, data, 0644); err != nil {
		return fmt.Errorf("failed to write eval report: %w", err)
	}

	return nil
}

func (g *ReportGenerator) Load(ctx context.Context, filename string) (*types.EvalReport, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read eval report: %w", err)
	}

	var report types.EvalReport
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, fmt.Errorf("failed to parse eval report: %w", err)
	}

	return &report, nil
}

func GenerateDefaultFilename(executionID string) string {
	return fmt.Sprintf("EvalReport_%s.json", executionID)
}

func ValidateReport(report *types.EvalReport) error {
	if report == nil {
		return fmt.Errorf("report is nil")
	}

	if report.ExecutionID == "" {
		return fmt.Errorf("execution_id is required")
	}

	if report.Confidence < 0 || report.Confidence > 1 {
		return fmt.Errorf("confidence must be between 0 and 1, got %f", report.Confidence)
	}

	if report.Risk < 0 || report.Risk > 1 {
		return fmt.Errorf("risk must be between 0 and 1, got %f", report.Risk)
	}

	return nil
}

func SummarizeReport(report *types.EvalReport) string {
	summary := fmt.Sprintf("EvalReport for %s\n", report.ExecutionID)
	summary += fmt.Sprintf("  Confidence: %.2f\n", report.Confidence)
	summary += fmt.Sprintf("  Risk: %.2f\n", report.Risk)
	summary += fmt.Sprintf("  Policy Flags: %d\n", len(report.PolicyFlags))
	summary += fmt.Sprintf("  Anomalies: %d\n", len(report.Anomalies))

	if len(report.PolicyFlags) > 0 {
		summary += "\nPolicy Violations:\n"
		for _, flag := range report.PolicyFlags {
			summary += fmt.Sprintf("  [%s] %s: %s\n", flag.Severity, flag.Rule, flag.Message)
		}
	}

	if len(report.Anomalies) > 0 {
		summary += "\nAnomalies:\n"
		for _, anomaly := range report.Anomalies {
			summary += fmt.Sprintf("  [%s] %s: %s\n", anomaly.Severity, anomaly.Type, anomaly.Description)
		}
	}

	return summary
}
