package types

import (
	"encoding/json"
	"time"
)

type ReplayReport struct {
	ExecutionID   string    `json:"execution_id"`
	ReplayID      string    `json:"replay_id"`
	DriftPercent  float64   `json:"drift_percent"`
	DriftSummary  []string  `json:"drift_summary"`
	Deterministic bool      `json:"deterministic"`
	ComparedAt    time.Time `json:"compared_at"`
}

func (r *ReplayReport) ToJSON() ([]byte, error) {
	return json.Marshal(r)
}

func ReplayReportFromJSON(data []byte) (*ReplayReport, error) {
	var rr ReplayReport
	err := json.Unmarshal(data, &rr)
	return &rr, err
}
