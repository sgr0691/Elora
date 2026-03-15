package graph

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/agentbox/elora/internal/types"
)

var (
	ErrEmptyExecutionID = fmt.Errorf("execution ID is required for artifact path")
	ErrWriteGraph       = fmt.Errorf("failed to write ExecutionGraph")
	ErrWriteEval        = fmt.Errorf("failed to write EvalReport")
)

type ArtifactWriter struct {
	logger *slog.Logger
}

func NewArtifactWriter(logger *slog.Logger) *ArtifactWriter {
	if logger == nil {
		logger = slog.Default()
	}
	return &ArtifactWriter{
		logger: logger,
	}
}

func (w *ArtifactWriter) WriteExecutionGraph(ctx context.Context, graph *types.ExecutionGraph, outputDir string) error {
	if graph == nil {
		return fmt.Errorf("graph is nil")
	}
	if graph.ExecutionID == "" {
		return ErrEmptyExecutionID
	}

	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	filename := filepath.Join(outputDir, "ExecutionGraph.json")
	data, err := json.MarshalIndent(graph, "", "  ")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrWriteGraph, err)
	}

	if err := os.WriteFile(filename, data, 0644); err != nil {
		return fmt.Errorf("%w: %w", ErrWriteGraph, err)
	}

	w.logger.Info("execution graph written",
		"execution_id", graph.ExecutionID,
		"path", filename,
		"size_bytes", len(data),
	)

	return nil
}

func (w *ArtifactWriter) WriteEvalReport(ctx context.Context, report *types.EvalReport, outputDir string) error {
	if report == nil {
		return fmt.Errorf("report is nil")
	}
	if report.ExecutionID == "" {
		return ErrEmptyExecutionID
	}

	if err := os.MkdirAll(outputDir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	filename := filepath.Join(outputDir, "EvalReport.json")
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("%w: %w", ErrWriteEval, err)
	}

	if err := os.WriteFile(filename, data, 0644); err != nil {
		return fmt.Errorf("%w: %w", ErrWriteEval, err)
	}

	w.logger.Info("eval report written",
		"execution_id", report.ExecutionID,
		"path", filename,
		"size_bytes", len(data),
	)

	return nil
}

func WriteExecutionGraphSync(graph *types.ExecutionGraph, outputDir string) error {
	ctx := context.Background()
	writer := NewArtifactWriter(nil)
	return writer.WriteExecutionGraph(ctx, graph, outputDir)
}

func WriteEvalReportSync(report *types.EvalReport, outputDir string) error {
	ctx := context.Background()
	writer := NewArtifactWriter(nil)
	return writer.WriteEvalReport(ctx, report, outputDir)
}

func (w *ArtifactWriter) WriteAll(ctx context.Context, graph *types.ExecutionGraph, eval *types.EvalReport, outputDir string) error {
	if graph != nil {
		if err := w.WriteExecutionGraph(ctx, graph, outputDir); err != nil {
			return fmt.Errorf("failed to write execution graph: %w", err)
		}
	}

	if eval != nil {
		if err := w.WriteEvalReport(ctx, eval, outputDir); err != nil {
			return fmt.Errorf("failed to write eval report: %w", err)
		}
	}

	w.logger.Info("all artifacts written",
		"output_dir", outputDir,
		"has_graph", graph != nil,
		"has_eval", eval != nil,
	)

	return nil
}
