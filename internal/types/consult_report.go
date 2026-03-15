package types

import (
	"encoding/json"
	"time"
)

type ConsultReport struct {
	ExecutionID string     `json:"execution_id"`
	Providers   []Provider `json:"providers"`
	Consensus   Consensus  `json:"consensus"`
	Synthesis   Synthesis  `json:"synthesis"`
	GeneratedAt time.Time  `json:"generated_at"`
}

type Provider struct {
	Name     string            `json:"name"`
	Status   string            `json:"status"`
	Proposal *ProviderProposal `json:"proposal,omitempty"`
	Error    string            `json:"error,omitempty"`
}

type ProviderProposal struct {
	Summary   string   `json:"summary"`
	Patch     string   `json:"patch,omitempty"`
	RiskNotes []string `json:"risk_notes,omitempty"`
}

type Consensus struct {
	Score         float64  `json:"score"`
	AgreedActions []string `json:"agreed_actions"`
	Disagreements []string `json:"disagreements"`
}

type Synthesis struct {
	RecommendedNextStep string  `json:"recommended_next_step"`
	Confidence          float64 `json:"confidence"`
}

func (c *ConsultReport) ToJSON() ([]byte, error) {
	return json.Marshal(c)
}

func ConsultReportFromJSON(data []byte) (*ConsultReport, error) {
	var cr ConsultReport
	err := json.Unmarshal(data, &cr)
	return &cr, err
}
