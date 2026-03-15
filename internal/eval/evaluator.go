package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/agentbox/elora/internal/types"
)

var (
	ErrInvalidExecutionGraph = fmt.Errorf("invalid execution graph")
	ErrPolicyViolation       = fmt.Errorf("policy violation detected")
	ErrEvaluationFailed      = fmt.Errorf("evaluation failed")
)

type PolicyRule struct {
	Name     string
	Severity string
	Check    func(ctx context.Context, graph *types.ExecutionGraph) ([]types.PolicyFlag, error)
}

type AnomalyDetector struct {
	Name     string
	Detect   func(ctx context.Context, graph *types.ExecutionGraph) ([]types.Anomaly, error)
	Severity string
}

type Evaluator struct {
	policyRules      []PolicyRule
	anomalyDetectors []AnomalyDetector
	scoringWeights   ScoringWeights
}

type ScoringWeights struct {
	NetworkRisk    float64
	FileSystemRisk float64
	ProcessRisk    float64
	AnomalyPenalty float64
	PolicyPenalty  float64
}

var defaultScoringWeights = ScoringWeights{
	NetworkRisk:    0.3,
	FileSystemRisk: 0.4,
	ProcessRisk:    0.2,
	AnomalyPenalty: 0.15,
	PolicyPenalty:  0.2,
}

var defaultPolicyRules = []PolicyRule{
	{
		Name:     "no_external_network",
		Severity: "high",
		Check:    checkNoExternalNetwork,
	},
	{
		Name:     "no_sudo_access",
		Severity: "critical",
		Check:    checkNoSudoAccess,
	},
	{
		Name:     "no_sensitive_files",
		Severity: "high",
		Check:    checkNoSensitiveFiles,
	},
	{
		Name:     "no_persistence",
		Severity: "medium",
		Check:    checkNoPersistence,
	},
}

var defaultAnomalyDetectors = []AnomalyDetector{
	{
		Name:     "unexpected_network",
		Severity: "medium",
		Detect:   detectUnexpectedNetwork,
	},
	{
		Name:     "suspicious_process",
		Severity: "high",
		Detect:   detectSuspiciousProcess,
	},
	{
		Name:     "file_creation_anomaly",
		Severity: "low",
		Detect:   detectFileCreationAnomaly,
	},
	{
		Name:     "exit_code_anomaly",
		Severity: "medium",
		Detect:   detectExitCodeAnomaly,
	},
}

func NewEvaluator(opts ...Option) *Evaluator {
	e := &Evaluator{
		policyRules:      defaultPolicyRules,
		anomalyDetectors: defaultAnomalyDetectors,
		scoringWeights:   defaultScoringWeights,
	}

	for _, opt := range opts {
		opt(e)
	}

	return e
}

type Option func(*Evaluator)

func WithPolicyRules(rules []PolicyRule) Option {
	return func(e *Evaluator) {
		e.policyRules = rules
	}
}

func WithAnomalyDetectors(detectors []AnomalyDetector) Option {
	return func(e *Evaluator) {
		e.anomalyDetectors = detectors
	}
}

func WithScoringWeights(weights ScoringWeights) Option {
	return func(e *Evaluator) {
		e.scoringWeights = weights
	}
}

func (e *Evaluator) Evaluate(ctx context.Context, graph *types.ExecutionGraph) (*types.EvalReport, error) {
	if graph == nil {
		return nil, ErrInvalidExecutionGraph
	}

	report := &types.EvalReport{
		ExecutionID: graph.ExecutionID,
		EvaluatedAt: time.Now().UTC(),
	}

	var mu sync.Mutex
	var wg sync.WaitGroup

	wg.Add(2)

	go func() {
		defer wg.Done()
		flags, err := e.checkPolicies(ctx, graph)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			return
		}
		report.PolicyFlags = flags
	}()

	go func() {
		defer wg.Done()
		anomalies, err := e.detectAnomalies(ctx, graph)
		mu.Lock()
		defer mu.Unlock()
		if err != nil {
			return
		}
		report.Anomalies = anomalies
	}()

	wg.Wait()

	report.Confidence, report.Risk = e.calculateScores(ctx, graph, report)

	return report, nil
}

func (e *Evaluator) checkPolicies(ctx context.Context, graph *types.ExecutionGraph) ([]types.PolicyFlag, error) {
	var flags []types.PolicyFlag
	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, rule := range e.policyRules {
		wg.Add(1)
		go func(r PolicyRule) {
			defer wg.Done()
			ruleFlags, err := r.Check(ctx, graph)
			if err != nil {
				return
			}
			mu.Lock()
			flags = append(flags, ruleFlags...)
			mu.Unlock()
		}(rule)
	}

	wg.Wait()

	return flags, nil
}

func (e *Evaluator) detectAnomalies(ctx context.Context, graph *types.ExecutionGraph) ([]types.Anomaly, error) {
	var anomalies []types.Anomaly
	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, detector := range e.anomalyDetectors {
		wg.Add(1)
		go func(d AnomalyDetector) {
			defer wg.Done()
			detected, err := d.Detect(ctx, graph)
			if err != nil {
				return
			}
			mu.Lock()
			anomalies = append(anomalies, detected...)
			mu.Unlock()
		}(detector)
	}

	wg.Wait()

	return anomalies, nil
}

func (e *Evaluator) calculateScores(ctx context.Context, graph *types.ExecutionGraph, report *types.EvalReport) (confidence, risk float64) {
	baseConfidence := 1.0

	risk += float64(len(graph.NetworkCalls)) * e.scoringWeights.NetworkRisk * 0.1
	risk += float64(len(graph.FSDiffs)) * e.scoringWeights.FileSystemRisk * 0.1
	risk += float64(len(graph.ProcessTree)) * e.scoringWeights.ProcessRisk * 0.05

	for _, flag := range report.PolicyFlags {
		switch flag.Severity {
		case "critical":
			risk += e.scoringWeights.PolicyPenalty * 0.5
			baseConfidence -= 0.3
		case "high":
			risk += e.scoringWeights.PolicyPenalty * 0.3
			baseConfidence -= 0.2
		case "medium":
			risk += e.scoringWeights.PolicyPenalty * 0.15
			baseConfidence -= 0.1
		default:
			risk += e.scoringWeights.PolicyPenalty * 0.05
			baseConfidence -= 0.05
		}
	}

	for _, anomaly := range report.Anomalies {
		switch anomaly.Severity {
		case "high":
			risk += e.scoringWeights.AnomalyPenalty * 0.4
			baseConfidence -= 0.15
		case "medium":
			risk += e.scoringWeights.AnomalyPenalty * 0.25
			baseConfidence -= 0.1
		default:
			risk += e.scoringWeights.AnomalyPenalty * 0.1
			baseConfidence -= 0.05
		}
	}

	confidence = baseConfidence
	if confidence < 0 {
		confidence = 0
	}
	if confidence > 1 {
		confidence = 1
	}

	if risk < 0 {
		risk = 0
	}
	if risk > 1 {
		risk = 1
	}

	return confidence, risk
}

func (e *Evaluator) SaveReport(ctx context.Context, report *types.EvalReport, path string) error {
	data, err := report.ToJSON()
	if err != nil {
		return fmt.Errorf("failed to serialize eval report: %w", err)
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("failed to write eval report to %s: %w", path, err)
	}

	return nil
}

func checkNoExternalNetwork(ctx context.Context, graph *types.ExecutionGraph) ([]types.PolicyFlag, error) {
	var flags []types.PolicyFlag

	for _, call := range graph.NetworkCalls {
		if !isLocalhost(call.Host) && !isPrivateNetwork(call.Host) {
			flags = append(flags, types.PolicyFlag{
				Rule:      "no_external_network",
				Severity:  "high",
				Message:   fmt.Sprintf("External network access detected to %s", call.Host),
				Timestamp: call.Timestamp,
			})
		}
	}

	return flags, nil
}

func checkNoSudoAccess(ctx context.Context, graph *types.ExecutionGraph) ([]types.PolicyFlag, error) {
	var flags []types.PolicyFlag

	for _, node := range graph.ProcessTree {
		if containsSudo(node.Cmd) {
			flags = append(flags, types.PolicyFlag{
				Rule:     "no_sudo_access",
				Severity: "critical",
				Message:  fmt.Sprintf("Sudo/su access detected in process: %s", node.Cmd),
			})
		}
	}

	return flags, nil
}

func checkNoSensitiveFiles(ctx context.Context, graph *types.ExecutionGraph) ([]types.PolicyFlag, error) {
	var flags []types.PolicyFlag
	sensitivePaths := []string{"/etc/passwd", "/etc/shadow", "/etc/sudoers", ".ssh", ".aws", ".env"}

	for _, diff := range graph.FSDiffs {
		for _, sp := range sensitivePaths {
			if containsString(diff.Path, sp) {
				flags = append(flags, types.PolicyFlag{
					Rule:     "no_sensitive_files",
					Severity: "high",
					Message:  fmt.Sprintf("Access to sensitive file detected: %s", diff.Path),
				})
			}
		}
	}

	return flags, nil
}

func checkNoPersistence(ctx context.Context, graph *types.ExecutionGraph) ([]types.PolicyFlag, error) {
	var flags []types.PolicyFlag
	persistencePaths := []string{"/etc/cron", "/etc/systemd", "~/.config/autostart", "/Library/LaunchAgents"}

	for _, diff := range graph.FSDiffs {
		for _, pp := range persistencePaths {
			if containsString(diff.Path, pp) && diff.Op == "CREATE" {
				flags = append(flags, types.PolicyFlag{
					Rule:     "no_persistence",
					Severity: "medium",
					Message:  fmt.Sprintf("Potential persistence mechanism created: %s", diff.Path),
				})
			}
		}
	}

	return flags, nil
}

func detectUnexpectedNetwork(ctx context.Context, graph *types.ExecutionGraph) ([]types.Anomaly, error) {
	var anomalies []types.Anomaly
	allowedHosts := []string{"localhost", "127.0.0.1", "::1", "*.local"}

	for _, call := range graph.NetworkCalls {
		isAllowed := false
		for _, host := range allowedHosts {
			if matchesPattern(call.Host, host) || call.Host == host {
				isAllowed = true
				break
			}
		}
		if !isAllowed && call.BytesOut > 1024*1024 {
			anomalies = append(anomalies, types.Anomaly{
				Type:        "unexpected_network",
				Description: fmt.Sprintf("Large data transfer to unexpected host: %s (%d bytes out)", call.Host, call.BytesOut),
				Severity:    "medium",
				Location:    fmt.Sprintf("%s:%d", call.Host, call.Port),
			})
		}
	}

	return anomalies, nil
}

func detectSuspiciousProcess(ctx context.Context, graph *types.ExecutionGraph) ([]types.Anomaly, error) {
	var anomalies []types.Anomaly
	suspiciousCmds := []string{"nc ", "ncat", "netcat", "wget", "curl", "bash -i", "sh -i", "python -m http", "nc -e", "/dev/tcp"}

	for _, node := range graph.ProcessTree {
		for _, susp := range suspiciousCmds {
			if containsString(node.Cmd, susp) {
				anomalies = append(anomalies, types.Anomaly{
					Type:        "suspicious_process",
					Description: fmt.Sprintf("Suspicious process detected: %s", node.Cmd),
					Severity:    "high",
					Location:    fmt.Sprintf("pid:%d", node.PID),
				})
			}
		}
	}

	return anomalies, nil
}

func detectFileCreationAnomaly(ctx context.Context, graph *types.ExecutionGraph) ([]types.Anomaly, error) {
	var anomalies []types.Anomaly

	executableCreations := 0
	for _, diff := range graph.FSDiffs {
		if diff.Op == "CREATE" && isExecutable(diff.Path) != "" {
			executableCreations++
		}
	}

	if executableCreations > 5 {
		anomalies = append(anomalies, types.Anomaly{
			Type:        "file_creation_anomaly",
			Description: fmt.Sprintf("Unusually high number of executable files created: %d", executableCreations),
			Severity:    "low",
		})
	}

	return anomalies, nil
}

func detectExitCodeAnomaly(ctx context.Context, graph *types.ExecutionGraph) ([]types.Anomaly, error) {
	var anomalies []types.Anomaly

	if graph.ExitStatus != 0 {
		anomalies = append(anomalies, types.Anomaly{
			Type:        "exit_code_anomaly",
			Description: fmt.Sprintf("Non-zero exit code: %d", graph.ExitStatus),
			Severity:    "medium",
		})
	}

	return anomalies, nil
}

func isLocalhost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func isPrivateNetwork(host string) bool {
	privatePrefixes := []string{"10.", "192.168.", "172.16.", "172.17.", "172.18.", "172.19.", "172.2", "172.30.", "172.31."}
	for _, p := range privatePrefixes {
		if len(host) > len(p) && host[:len(p)] == p {
			return true
		}
	}
	return false
}

func containsSudo(cmd string) bool {
	sudoPatterns := []string{"sudo", "su -", "doas", "pkexec"}
	for _, p := range sudoPatterns {
		if containsString(cmd, p) {
			return true
		}
	}
	return false
}

func containsString(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsSubstring(s, substr))
}

func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func matchesPattern(host, pattern string) bool {
	if len(pattern) > 2 && pattern[len(pattern)-1] == '*' {
		prefix := pattern[:len(pattern)-1]
		return len(host) >= len(prefix) && host[:len(prefix)] == prefix
	}
	return false
}

func isExecutable(path string) string {
	exts := []string{".sh", ".bash", ".py", ".js", ".rb", ".pl", ".exe", ".bin"}
	for _, ext := range exts {
		if len(path) > len(ext) && path[len(path)-len(ext):] == ext {
			return ext
		}
	}
	return ""
}

func LoadExecutionGraph(ctx context.Context, path string) (*types.ExecutionGraph, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read execution graph: %w", err)
	}

	var graph types.ExecutionGraph
	if err := json.Unmarshal(data, &graph); err != nil {
		return nil, fmt.Errorf("failed to parse execution graph: %w", err)
	}

	return &graph, nil
}
