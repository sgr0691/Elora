package consult

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/agentbox/elora/internal/types"
)

var (
	ErrNoProvidersConfigured = fmt.Errorf("no providers configured")
	ErrProviderNotFound      = fmt.Errorf("provider not found")
	ErrProviderFailed        = fmt.Errorf("provider execution failed")
	ErrInvalidGraph          = fmt.Errorf("invalid execution graph")
)

type ProviderType string

const (
	ProviderClaude ProviderType = "claude"
	ProviderCodex  ProviderType = "codex"
	ProviderGemini ProviderType = "gemini"
	ProviderAmp    ProviderType = "amp"
	ProviderCustom ProviderType = "custom"
)

type ProviderConfig struct {
	Type           ProviderType
	Path           string
	Args           []string
	PromptTemplate string
	Timeout        time.Duration
}

type ProviderExecutor interface {
	Execute(ctx context.Context, config ProviderConfig, prompt string) (*types.ProviderProposal, error)
}

type ConsultRunner struct {
	providers      map[ProviderType]ProviderConfig
	executor       ProviderExecutor
	promptTemplate string
	graphPath      string
	outputDir      string
}

type RunResult struct {
	Provider   ProviderType
	Proposal   *types.ProviderProposal
	Error      error
	Duration   time.Duration
	FinishedAt time.Time
}

var defaultPromptTemplate = `You are an expert code reviewer analyzing an execution graph.

Analyze the following execution graph and provide:
1. A summary of what happened
2. A patch/fix if issues were found (in diff format)
3. Risk notes about potential problems

ExecutionGraph:
{{.GraphJSON}}

Provide your analysis in JSON format:
{
  "summary": "...",
  "patch": "...",
  "risk_notes": ["..."]
}`

var defaultProviderConfigs = map[ProviderType]ProviderConfig{
	ProviderClaude: {
		Type:    ProviderClaude,
		Path:    "claude",
		Args:    []string{"--print", "--no-ansi"},
		Timeout: 60 * time.Second,
	},
	ProviderCodex: {
		Type:    ProviderCodex,
		Path:    "codex",
		Args:    []string{"--print"},
		Timeout: 60 * time.Second,
	},
	ProviderGemini: {
		Type:    ProviderGemini,
		Path:    "gemini",
		Args:    []string{"analyze"},
		Timeout: 60 * time.Second,
	},
	ProviderAmp: {
		Type:    ProviderAmp,
		Path:    "amp",
		Args:    []string{"review"},
		Timeout: 60 * time.Second,
	},
}

func NewConsultRunner(opts ...Option) *ConsultRunner {
	runner := &ConsultRunner{
		providers:      make(map[ProviderType]ProviderConfig),
		promptTemplate: defaultPromptTemplate,
		graphPath:      "",
		outputDir:      "",
	}

	for k, v := range defaultProviderConfigs {
		runner.providers[k] = v
	}

	for _, opt := range opts {
		opt(runner)
	}

	return runner
}

type Option func(*ConsultRunner)

func WithProviderConfig(provider ProviderType, config ProviderConfig) Option {
	return func(r *ConsultRunner) {
		r.providers[provider] = config
	}
}

func WithPromptTemplate(template string) Option {
	return func(r *ConsultRunner) {
		r.promptTemplate = template
	}
}

func WithGraphPath(path string) Option {
	return func(r *ConsultRunner) {
		r.graphPath = path
	}
}

func WithOutputDir(dir string) Option {
	return func(r *ConsultRunner) {
		r.outputDir = dir
	}
}

func (r *ConsultRunner) Run(ctx context.Context, providerTypes []ProviderType) (*types.ConsultReport, error) {
	if len(providerTypes) == 0 {
		return nil, ErrNoProvidersConfigured
	}

	graph, err := r.loadGraph(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidGraph, err)
	}

	prompt, err := r.buildPrompt(ctx, graph)
	if err != nil {
		return nil, fmt.Errorf("failed to build prompt: %w", err)
	}

	results := r.runProviders(ctx, providerTypes, prompt)

	report := r.buildReport(ctx, graph, results)

	return report, nil
}

func (r *ConsultRunner) RunSingle(ctx context.Context, providerType ProviderType) (*types.Provider, error) {
	config, ok := r.providers[providerType]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrProviderNotFound, providerType)
	}

	graph, err := r.loadGraph(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidGraph, err)
	}

	prompt, err := r.buildPrompt(ctx, graph)
	if err != nil {
		return nil, fmt.Errorf("failed to build prompt: %w", err)
	}

	start := time.Now()
	proposal, err := r.executeProvider(ctx, config, prompt)
	duration := time.Since(start)

	provider := &types.Provider{
		Name:   string(config.Type),
		Status: "success",
	}

	if err != nil {
		provider.Status = "error"
		provider.Error = err.Error()
	} else {
		provider.Proposal = proposal
	}

	_ = duration

	return provider, nil
}

func (r *ConsultRunner) runProviders(ctx context.Context, providerTypes []ProviderType, prompt string) []*RunResult {
	results := make([]*RunResult, len(providerTypes))
	var mu sync.Mutex
	var wg sync.WaitGroup

	for i, pt := range providerTypes {
		wg.Add(1)
		go func(idx int, providerType ProviderType) {
			defer wg.Done()

			result := &RunResult{
				Provider:   providerType,
				FinishedAt: time.Now().UTC(),
			}

			config, ok := r.providers[providerType]
			if !ok {
				result.Error = fmt.Errorf("%w: %s", ErrProviderNotFound, providerType)
				mu.Lock()
				results[idx] = result
				mu.Unlock()
				return
			}

			start := time.Now()
			proposal, err := r.executeProvider(ctx, config, prompt)
			result.Duration = time.Since(start)

			if err != nil {
				result.Error = err
			} else {
				result.Proposal = proposal
			}

			mu.Lock()
			results[idx] = result
			mu.Unlock()
		}(i, pt)
	}

	wg.Wait()

	return results
}

func (r *ConsultRunner) executeProvider(ctx context.Context, config ProviderConfig, prompt string) (*types.ProviderProposal, error) {
	var cmd *exec.Cmd

	if len(config.Args) > 0 {
		cmd = exec.CommandContext(ctx, config.Path, config.Args...)
	} else {
		cmd = exec.CommandContext(ctx, config.Path)
	}

	cmd.Stdin = strings.NewReader(prompt)
	cmd.Stderr = os.Stderr

	var stdout bytes.Buffer
	cmd.Stdout = &stdout

	timeout := config.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("provider %s timed out after %v", config.Type, timeout)
		}
		return nil, fmt.Errorf("%w: %v", ErrProviderFailed, err)
	}

	return r.parseProposal(ctx, stdout.Bytes(), config.Type)
}

func (r *ConsultRunner) parseProposal(ctx context.Context, data []byte, providerType ProviderType) (*types.ProviderProposal, error) {
	var proposal types.ProviderProposal
	if err := json.Unmarshal(data, &proposal); err != nil {
		proposal = types.ProviderProposal{
			Summary: string(data),
		}
	}

	return &proposal, nil
}

func (r *ConsultRunner) loadGraph(ctx context.Context) (*types.ExecutionGraph, error) {
	if r.graphPath == "" {
		return nil, fmt.Errorf("graph path not configured")
	}

	data, err := os.ReadFile(r.graphPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read graph file: %w", err)
	}

	var graph types.ExecutionGraph
	if err := json.Unmarshal(data, &graph); err != nil {
		return nil, fmt.Errorf("failed to parse graph: %w", err)
	}

	return &graph, nil
}

func (r *ConsultRunner) buildPrompt(ctx context.Context, graph *types.ExecutionGraph) (string, error) {
	graphJSON, err := json.Marshal(graph)
	if err != nil {
		return "", fmt.Errorf("failed to serialize graph: %w", err)
	}

	prompt := r.promptTemplate
	prompt = strings.ReplaceAll(prompt, "{{.GraphJSON}}", string(graphJSON))
	prompt = strings.ReplaceAll(prompt, "{{.ExecutionID}}", graph.ExecutionID)

	return prompt, nil
}

func (r *ConsultRunner) buildReport(ctx context.Context, graph *types.ExecutionGraph, results []*RunResult) *types.ConsultReport {
	report := &types.ConsultReport{
		ExecutionID: graph.ExecutionID,
		Providers:   make([]types.Provider, 0, len(results)),
		GeneratedAt: time.Now().UTC(),
	}

	for _, result := range results {
		provider := types.Provider{
			Name: string(result.Provider),
		}

		if result.Error != nil {
			provider.Status = "error"
			provider.Error = result.Error.Error()
		} else {
			provider.Status = "success"
			provider.Proposal = result.Proposal
		}

		report.Providers = append(report.Providers, provider)
	}

	consensus := CalculateConsensus(ctx, report.Providers)
	report.Consensus = consensus

	synthesis := Synthesize(ctx, report.Providers, consensus)
	report.Synthesis = synthesis

	return report
}

func (r *ConsultRunner) SetGraphPath(path string) {
	r.graphPath = path
}

func (r *ConsultRunner) SetOutputDir(dir string) {
	r.outputDir = dir
}

func LoadGraphFromFile(ctx context.Context, path string) (*types.ExecutionGraph, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read graph file: %w", err)
	}

	var graph types.ExecutionGraph
	if err := json.Unmarshal(data, &graph); err != nil {
		return nil, fmt.Errorf("failed to parse graph: %w", err)
	}

	return &graph, nil
}

func LoadGraphFromJSON(ctx context.Context, data []byte) (*types.ExecutionGraph, error) {
	var graph types.ExecutionGraph
	if err := json.Unmarshal(data, &graph); err != nil {
		return nil, fmt.Errorf("failed to parse graph: %w", err)
	}

	return &graph, nil
}

func EnsureOutputDir(dir string) error {
	if dir == "" {
		return nil
	}

	info, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return os.MkdirAll(dir, 0755)
		}
		return err
	}

	if !info.IsDir() {
		return fmt.Errorf("output path exists but is not a directory: %s", dir)
	}

	return nil
}

func DefaultConsultReportPath(executionID, outputDir string) string {
	if outputDir == "" {
		return filepath.Join(".", fmt.Sprintf("ConsultReport_%s.json", executionID))
	}
	return filepath.Join(outputDir, fmt.Sprintf("ConsultReport_%s.json", executionID))
}
