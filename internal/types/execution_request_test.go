package types

import (
	"encoding/json"
	"testing"
)

func TestExecutionRequest_Validate(t *testing.T) {
	t.Run("valid request", func(t *testing.T) {
		req := &ExecutionRequest{
			Image:   "ghcr.io/agentbox/base:latest",
			Command: []string{"bash", "-lc", "echo hello"},
			Policy: &Policy{
				TimeoutSec: 60,
			},
		}
		err := req.Validate()
		if err != nil {
			t.Errorf("expected no error, got %v", err)
		}
	})

	t.Run("missing image", func(t *testing.T) {
		req := &ExecutionRequest{
			Image:   "",
			Command: []string{"echo", "hello"},
		}
		err := req.Validate()
		if err != ErrInvalidImage {
			t.Errorf("expected ErrInvalidImage, got %v", err)
		}
	})

	t.Run("missing command", func(t *testing.T) {
		req := &ExecutionRequest{
			Image:   "test:latest",
			Command: []string{},
		}
		err := req.Validate()
		if err != ErrInvalidCommand {
			t.Errorf("expected ErrInvalidCommand, got %v", err)
		}
	})

	t.Run("invalid timeout", func(t *testing.T) {
		req := &ExecutionRequest{
			Image:   "test:latest",
			Command: []string{"echo", "hello"},
			Policy: &Policy{
				TimeoutSec: 0,
			},
		}
		err := req.Validate()
		if err != ErrInvalidTimeout {
			t.Errorf("expected ErrInvalidTimeout, got %v", err)
		}
	})
}

func TestExecutionRequest_JSON(t *testing.T) {
	req := &ExecutionRequest{
		Image:   "ghcr.io/agentbox/base:latest",
		Command: []string{"bash", "-lc", "pytest -q"},
		Env:     map[string]string{"CI": "1"},
		Policy: &Policy{
			FSWriteAllow:   []string{"/workspace", "/tmp"},
			NetEgressAllow: []string{"pypi.org", "github.com"},
			TimeoutSec:     600,
		},
		Consult: &ConsultConfig{
			Enabled:        true,
			Providers:      []string{"claude", "codex", "gemini"},
			PromptTemplate: "Analyze ExecutionGraph.json and propose the safest fix.",
		},
	}

	data, err := req.ToJSON()
	if err != nil {
		t.Fatalf("expected no error marshaling, got %v", err)
	}

	decoded, err := ExecutionRequestFromJSON(data)
	if err != nil {
		t.Fatalf("expected no error unmarshaling, got %v", err)
	}

	if decoded.Image != req.Image {
		t.Errorf("expected image %s, got %s", req.Image, decoded.Image)
	}
	if len(decoded.Command) != len(req.Command) {
		t.Errorf("expected command length %d, got %d", len(req.Command), len(decoded.Command))
	}
	if decoded.Policy.TimeoutSec != req.Policy.TimeoutSec {
		t.Errorf("expected timeout %d, got %d", req.Policy.TimeoutSec, decoded.Policy.TimeoutSec)
	}
}

func TestConsultConfig_Validate(t *testing.T) {
	t.Run("valid enabled config", func(t *testing.T) {
		cfg := &ConsultConfig{
			Enabled:   true,
			Providers: []string{"claude", "codex"},
		}
		err := cfg.Validate()
		if err != nil {
			t.Errorf("expected no error, got %v", err)
		}
	})

	t.Run("enabled with no providers", func(t *testing.T) {
		cfg := &ConsultConfig{
			Enabled:   true,
			Providers: []string{},
		}
		err := cfg.Validate()
		if err == nil {
			t.Error("expected error, got nil")
		}
	})
}

func TestExecutionGraph_JSON(t *testing.T) {
	eg := &ExecutionGraph{
		ExecutionID:     "exe_abc",
		EnvironmentHash: "env_123",
		Command:         []string{"bash", "-lc", "pytest -q"},
		Timing: Timing{
			StartMS:    0,
			DurationMS: 12345,
		},
		ExitStatus: 0,
		ProcessTree: []ProcessNode{
			{PID: 1, Cmd: "bash", Children: []int{2}},
			{PID: 2, Cmd: "pytest", Children: []int{}},
		},
		FSDiffs: []FSDiff{
			{Path: "/workspace/foo.py", Op: "MODIFIED"},
		},
		NetworkCalls: []NetworkCall{
			{Host: "pypi.org", BytesOut: 1200, BytesIn: 5400},
		},
	}

	data, err := json.Marshal(eg)
	if err != nil {
		t.Fatalf("expected no error marshaling, got %v", err)
	}

	decoded, err := ExecutionGraphFromJSON(data)
	if err != nil {
		t.Fatalf("expected no error unmarshaling, got %v", err)
	}

	if decoded.ExecutionID != eg.ExecutionID {
		t.Errorf("expected execution_id %s, got %s", eg.ExecutionID, decoded.ExecutionID)
	}
	if len(decoded.ProcessTree) != 2 {
		t.Errorf("expected 2 process nodes, got %d", len(decoded.ProcessTree))
	}
}

func TestEvalReport_JSON(t *testing.T) {
	er := &EvalReport{
		ExecutionID: "exe_abc",
		Confidence:  0.92,
		Risk:        0.08,
		PolicyFlags: []PolicyFlag{
			{Rule: "no_prod_write", Severity: "HIGH", Message: "Attempted write to /prod"},
		},
		Anomalies: []Anomaly{
			{Type: "unexpected_network", Description: "Call to unknown host", Severity: "MEDIUM"},
		},
	}

	data, err := json.Marshal(er)
	if err != nil {
		t.Fatalf("expected no error marshaling, got %v", err)
	}

	decoded, err := EvalReportFromJSON(data)
	if err != nil {
		t.Fatalf("expected no error unmarshaling, got %v", err)
	}

	if decoded.Confidence != 0.92 {
		t.Errorf("expected confidence 0.92, got %f", decoded.Confidence)
	}
	if len(decoded.PolicyFlags) != 1 {
		t.Errorf("expected 1 policy flag, got %d", len(decoded.PolicyFlags))
	}
}

func TestConsultReport_JSON(t *testing.T) {
	cr := &ConsultReport{
		ExecutionID: "exe_abc",
		Providers: []Provider{
			{
				Name:   "claude",
				Status: "OK",
				Proposal: &ProviderProposal{
					Summary:   "Likely missing dependency. Add X.",
					Patch:     "diff --git ...",
					RiskNotes: []string{"Touches dependencies only"},
				},
			},
			{
				Name:   "codex",
				Status: "OK",
				Proposal: &ProviderProposal{
					Summary: "Install package X",
				},
			},
		},
		Consensus: Consensus{
			Score:         0.74,
			AgreedActions: []string{"Add dependency X"},
			Disagreements: []string{"timeout vs dependency"},
		},
		Synthesis: Synthesis{
			RecommendedNextStep: "Test patch in shadow sandbox",
			Confidence:          0.83,
		},
	}

	data, err := json.Marshal(cr)
	if err != nil {
		t.Fatalf("expected no error marshaling, got %v", err)
	}

	decoded, err := ConsultReportFromJSON(data)
	if err != nil {
		t.Fatalf("expected no error unmarshaling, got %v", err)
	}

	if len(decoded.Providers) != 2 {
		t.Errorf("expected 2 providers, got %d", len(decoded.Providers))
	}
	if decoded.Consensus.Score != 0.74 {
		t.Errorf("expected consensus score 0.74, got %f", decoded.Consensus.Score)
	}
}

func TestReplayReport_JSON(t *testing.T) {
	rr := &ReplayReport{
		ExecutionID:   "exe_abc",
		ReplayID:      "rpl_001",
		DriftPercent:  1.2,
		DriftSummary:  []string{"nondeterministic timestamp file"},
		Deterministic: true,
	}

	data, err := json.Marshal(rr)
	if err != nil {
		t.Fatalf("expected no error marshaling, got %v", err)
	}

	decoded, err := ReplayReportFromJSON(data)
	if err != nil {
		t.Fatalf("expected no error unmarshaling, got %v", err)
	}

	if decoded.DriftPercent != 1.2 {
		t.Errorf("expected drift percent 1.2, got %f", decoded.DriftPercent)
	}
	if !decoded.Deterministic {
		t.Error("expected deterministic to be true")
	}
}
