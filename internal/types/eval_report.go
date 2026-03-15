package types

import (
	"encoding/json"
	"time"
)

type EvalReport struct {
	ExecutionID string       `json:"execution_id"`
	Confidence  float64      `json:"confidence"`
	Risk        float64      `json:"risk"`
	PolicyFlags []PolicyFlag `json:"policy_flags"`
	Anomalies   []Anomaly    `json:"anomalies"`
	EvaluatedAt time.Time    `json:"evaluated_at"`
}

type PolicyFlag struct {
	Rule      string    `json:"rule"`
	Severity  string    `json:"severity"`
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp,omitempty"`
}

type Anomaly struct {
	Type        string `json:"type"`
	Description string `json:"description"`
	Severity    string `json:"severity"`
	Location    string `json:"location,omitempty"`
}

func (e *EvalReport) ToJSON() ([]byte, error) {
	return json.Marshal(e)
}

func EvalReportFromJSON(data []byte) (*EvalReport, error) {
	var er EvalReport
	err := json.Unmarshal(data, &er)
	return &er, err
}
