package replay

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/agentbox/elora/internal/types"
)

type ReportGenerator interface {
	Generate(report *types.ReplayReport) ([]byte, error)
	Save(report *types.ReplayReport, path string) error
}

type reportGenerator struct{}

func NewReportGenerator() ReportGenerator {
	return &reportGenerator{}
}

func (r *reportGenerator) Generate(report *types.ReplayReport) ([]byte, error) {
	if report == nil {
		return nil, fmt.Errorf("report is nil")
	}

	if report.ReplayID == "" {
		report.ReplayID = generateReplayID()
	}

	if report.ComparedAt.IsZero() {
		report.ComparedAt = time.Now().UTC()
	}

	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to marshal report: %w", err)
	}

	return data, nil
}

func (r *reportGenerator) Save(report *types.ReplayReport, path string) error {
	data, err := r.Generate(report)
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0644)
}

type ReportOptions struct {
	IncludeDetails bool
	PrettyPrint    bool
}

func GenerateReportWithOptions(report *types.ReplayReport, opts ReportOptions) ([]byte, error) {
	if report == nil {
		return nil, fmt.Errorf("report is nil")
	}

	if !opts.IncludeDetails {
		minimal := struct {
			ExecutionID   string    `json:"execution_id"`
			ReplayID      string    `json:"replay_id"`
			DriftPercent  float64   `json:"drift_percent"`
			Deterministic bool      `json:"deterministic"`
			ComparedAt    time.Time `json:"compared_at"`
		}{
			ExecutionID:   report.ExecutionID,
			ReplayID:      report.ReplayID,
			DriftPercent:  report.DriftPercent,
			Deterministic: report.Deterministic,
			ComparedAt:    report.ComparedAt,
		}
		return json.Marshal(minimal)
	}

	if opts.PrettyPrint {
		return json.MarshalIndent(report, "", "  ")
	}

	return json.Marshal(report)
}

func GenerateSummary(report *types.ReplayReport) string {
	if report == nil {
		return "No report available"
	}

	status := "DETERMINISTIC"
	if !report.Deterministic {
		status = "NON-DETERMINISTIC"
	}

	summary := fmt.Sprintf("Execution: %s\n", report.ExecutionID)
	summary += fmt.Sprintf("Replay: %s\n", report.ReplayID)
	summary += fmt.Sprintf("Status: %s\n", status)
	summary += fmt.Sprintf("Drift: %.2f%%\n", report.DriftPercent)
	summary += fmt.Sprintf("Compared: %s\n", report.ComparedAt.Format(time.RFC3339))

	if len(report.DriftSummary) > 0 {
		summary += "\nDrift Details:\n"
		for _, detail := range report.DriftSummary {
			summary += fmt.Sprintf("  - %s\n", detail)
		}
	}

	return summary
}

func ValidateReport(report *types.ReplayReport) error {
	if report == nil {
		return fmt.Errorf("report is nil")
	}

	if report.ExecutionID == "" {
		return fmt.Errorf("execution_id is required")
	}

	if report.ReplayID == "" {
		return fmt.Errorf("replay_id is required")
	}

	if report.DriftPercent < 0 || report.DriftPercent > 100 {
		return fmt.Errorf("drift_percent must be between 0 and 100")
	}

	return nil
}

func MergeReports(reports []*types.ReplayReport) *types.ReplayReport {
	if len(reports) == 0 {
		return nil
	}

	if len(reports) == 1 {
		return reports[0]
	}

	var totalDrift float64
	allDeterministic := true

	for _, r := range reports {
		totalDrift += r.DriftPercent
		if !r.Deterministic {
			allDeterministic = false
		}
	}

	avgDrift := totalDrift / float64(len(reports))

	return &types.ReplayReport{
		ExecutionID:   reports[0].ExecutionID,
		ReplayID:      "merged",
		DriftPercent:  avgDrift,
		DriftSummary:  []string{fmt.Sprintf("Merged %d reports", len(reports))},
		Deterministic: allDeterministic,
		ComparedAt:    time.Now().UTC(),
	}
}

func generateReplayID() string {
	return fmt.Sprintf("replay-%d", time.Now().UnixNano())
}
