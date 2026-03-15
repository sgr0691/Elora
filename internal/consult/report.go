package consult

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

func NewConsultReportGenerator(outputDir string) *ReportGenerator {
	return &ReportGenerator{
		outputDir: outputDir,
	}
}

func (g *ReportGenerator) Generate(ctx context.Context, report *types.ConsultReport) ([]byte, error) {
	if report == nil {
		return nil, fmt.Errorf("nil report provided")
	}

	if report.GeneratedAt.IsZero() {
		report.GeneratedAt = time.Now().UTC()
	}

	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to marshal consult report: %w", err)
	}

	return data, nil
}

func (g *ReportGenerator) Save(ctx context.Context, report *types.ConsultReport, filename string) error {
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
		return fmt.Errorf("failed to write consult report: %w", err)
	}

	return nil
}

func (g *ReportGenerator) Load(ctx context.Context, filename string) (*types.ConsultReport, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read consult report: %w", err)
	}

	var report types.ConsultReport
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, fmt.Errorf("failed to parse consult report: %w", err)
	}

	return &report, nil
}

func GenerateConsultReportFilename(executionID string) string {
	return fmt.Sprintf("ConsultReport_%s.json", executionID)
}

func ValidateConsultReport(report *types.ConsultReport) error {
	if report == nil {
		return fmt.Errorf("report is nil")
	}

	if report.ExecutionID == "" {
		return fmt.Errorf("execution_id is required")
	}

	if report.Consensus.Score < 0 || report.Consensus.Score > 1 {
		return fmt.Errorf("consensus score must be between 0 and 1, got %f", report.Consensus.Score)
	}

	if report.Synthesis.Confidence < 0 || report.Synthesis.Confidence > 1 {
		return fmt.Errorf("synthesis confidence must be between 0 and 1, got %f", report.Synthesis.Confidence)
	}

	return nil
}

func SummarizeConsultReport(report *types.ConsultReport) string {
	summary := fmt.Sprintf("ConsultReport for %s\n", report.ExecutionID)
	summary += fmt.Sprintf("  Providers: %d\n", len(report.Providers))
	summary += fmt.Sprintf("  Consensus Score: %.2f\n", report.Consensus.Score)
	summary += fmt.Sprintf("  Synthesis Confidence: %.2f\n", report.Synthesis.Confidence)
	summary += fmt.Sprintf("  Recommended Next Step: %s\n", report.Synthesis.RecommendedNextStep)

	summary += "\nProvider Results:\n"
	for _, provider := range report.Providers {
		summary += fmt.Sprintf("  - %s: %s", provider.Name, provider.Status)
		if provider.Error != "" {
			summary += fmt.Sprintf(" (Error: %s)", provider.Error)
		}
		summary += "\n"
	}

	if len(report.Consensus.AgreedActions) > 0 {
		summary += "\nAgreed Actions:\n"
		for _, action := range report.Consensus.AgreedActions {
			summary += fmt.Sprintf("  - %s\n", action)
		}
	}

	if len(report.Consensus.Disagreements) > 0 {
		summary += "\nDisagreements:\n"
		for _, disagreement := range report.Consensus.Disagreements {
			summary += fmt.Sprintf("  - %s\n", disagreement)
		}
	}

	return summary
}

func PrintProviderProposals(report *types.ConsultReport) string {
	var output string

	for _, provider := range report.Providers {
		output += fmt.Sprintf("=== %s ===\n", provider.Name)
		output += fmt.Sprintf("Status: %s\n", provider.Status)

		if provider.Proposal != nil {
			output += fmt.Sprintf("\nSummary:\n%s\n", provider.Proposal.Summary)

			if provider.Proposal.Patch != "" {
				output += fmt.Sprintf("\nPatch:\n%s\n", provider.Proposal.Patch)
			}

			if len(provider.Proposal.RiskNotes) > 0 {
				output += "\nRisk Notes:\n"
				for _, note := range provider.Proposal.RiskNotes {
					output += fmt.Sprintf("  - %s\n", note)
				}
			}
		}

		if provider.Error != "" {
			output += fmt.Sprintf("\nError: %s\n", provider.Error)
		}

		output += "\n"
	}

	return output
}

func MergeConsultReports(ctx context.Context, reports []*types.ConsultReport) (*types.ConsultReport, error) {
	if len(reports) == 0 {
		return nil, fmt.Errorf("no reports to merge")
	}

	if len(reports) == 1 {
		return reports[0], nil
	}

	merged := &types.ConsultReport{
		ExecutionID: reports[0].ExecutionID,
		Providers:   []types.Provider{},
		Consensus:   types.Consensus{},
		Synthesis:   types.Synthesis{},
		GeneratedAt: time.Now().UTC(),
	}

	providerMap := make(map[string]*types.Provider)
	for _, report := range reports {
		for _, provider := range report.Providers {
			if existing, ok := providerMap[provider.Name]; ok {
				if provider.Status == "success" {
					*existing = provider
				}
			} else {
				p := provider
				providerMap[provider.Name] = &p
			}
		}
	}

	for _, p := range providerMap {
		merged.Providers = append(merged.Providers, *p)
	}

	allProviders := merged.Providers
	merged.Consensus = CalculateConsensus(ctx, allProviders)
	merged.Synthesis = Synthesize(ctx, allProviders, merged.Consensus)

	return merged, nil
}

func FilterReportsByProvider(ctx context.Context, reports []*types.ConsultReport, providerName string) []*types.ConsultReport {
	var filtered []*types.ConsultReport

	for _, report := range reports {
		for _, provider := range report.Providers {
			if provider.Name == providerName {
				filtered = append(filtered, report)
				break
			}
		}
	}

	return filtered
}

func FilterSuccessfulProviders(report *types.ConsultReport) []types.Provider {
	var successful []types.Provider

	for _, provider := range report.Providers {
		if provider.Status == "success" {
			successful = append(successful, provider)
		}
	}

	return successful
}

func GetProviderProposal(report *types.ConsultReport, providerName string) *types.ProviderProposal {
	for _, provider := range report.Providers {
		if provider.Name == providerName {
			return provider.Proposal
		}
	}
	return nil
}

func HasConsensus(report *types.ConsultReport, threshold float64) bool {
	return report.Consensus.Score >= threshold
}

func GetHighRiskProviders(report *types.ConsultReport) []string {
	var highRisk []string

	for _, provider := range report.Providers {
		if provider.Proposal != nil && len(provider.Proposal.RiskNotes) > 0 {
			highRisk = append(highRisk, provider.Name)
		}
	}

	return highRisk
}

func CalculateAverageConfidence(reports []*types.ConsultReport) float64 {
	if len(reports) == 0 {
		return 0.0
	}

	var total float64
	for _, report := range reports {
		total += report.Synthesis.Confidence
	}

	return total / float64(len(reports))
}
