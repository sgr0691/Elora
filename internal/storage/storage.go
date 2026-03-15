package storage

import (
	"os"
	"path/filepath"

	"github.com/agentbox/elora/internal/types"
)

// ArtifactStore handles persistence of execution artifacts
type ArtifactStore struct {
	basePath string
}

// NewArtifactStore creates a new artifact store with the given base path
func NewArtifactStore(basePath string) *ArtifactStore {
	return &ArtifactStore{basePath: basePath}
}

// SaveExecutionGraph persists the ExecutionGraph to execution/<id>/ExecutionGraph.json
func (s *ArtifactStore) SaveExecutionGraph(executionID string, graph *types.ExecutionGraph) error {
	execDir := filepath.Join(s.basePath, executionID)
	if err := os.MkdirAll(execDir, 0o755); err != nil {
		return err
	}

	data, err := graph.ToJSON()
	if err != nil {
		return err
	}

	path := filepath.Join(execDir, "ExecutionGraph.json")
	return os.WriteFile(path, data, 0o644)
}

// SaveEvalReport persists the EvalReport to execution/<id>/EvalReport.json
func (s *ArtifactStore) SaveEvalReport(executionID string, report *types.EvalReport) error {
	execDir := filepath.Join(s.basePath, executionID)
	if err := os.MkdirAll(execDir, 0o755); err != nil {
		return err
	}

	data, err := report.ToJSON()
	if err != nil {
		return err
	}

	path := filepath.Join(execDir, "EvalReport.json")
	return os.WriteFile(path, data, 0o644)
}

// SaveConsultReport persists the ConsultReport to execution/<id>/ConsultReport.json
func (s *ArtifactStore) SaveConsultReport(executionID string, report *types.ConsultReport) error {
	execDir := filepath.Join(s.basePath, executionID)
	if err := os.MkdirAll(execDir, 0o755); err != nil {
		return err
	}

	data, err := report.ToJSON()
	if err != nil {
		return err
	}

	path := filepath.Join(execDir, "ConsultReport.json")
	return os.WriteFile(path, data, 0o644)
}

// SaveReplayReport persists the ReplayReport to execution/<id>/ReplayReport.json
func (s *ArtifactStore) SaveReplayReport(executionID string, report *types.ReplayReport) error {
	execDir := filepath.Join(s.basePath, executionID)
	if err := os.MkdirAll(execDir, 0o755); err != nil {
		return err
	}

	data, err := report.ToJSON()
	if err != nil {
		return err
	}

	path := filepath.Join(execDir, "ReplayReport.json")
	return os.WriteFile(path, data, 0o644)
}

// LoadExecutionGraph loads the ExecutionGraph from execution/<id>/ExecutionGraph.json
func (s *ArtifactStore) LoadExecutionGraph(executionID string) (*types.ExecutionGraph, error) {
	path := filepath.Join(s.basePath, executionID, "ExecutionGraph.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return types.ExecutionGraphFromJSON(data)
}

// LoadEvalReport loads the EvalReport from execution/<id>/EvalReport.json
func (s *ArtifactStore) LoadEvalReport(executionID string) (*types.EvalReport, error) {
	path := filepath.Join(s.basePath, executionID, "EvalReport.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return types.EvalReportFromJSON(data)
}
