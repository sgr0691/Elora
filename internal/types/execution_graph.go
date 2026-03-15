package types

import (
	"encoding/json"
	"time"
)

type ExecutionGraph struct {
	ExecutionID     string        `json:"execution_id"`
	EnvironmentHash string        `json:"environment_hash"`
	Command         []string      `json:"command"`
	Timing          Timing        `json:"timing"`
	ExitStatus      int           `json:"exit_status"`
	Stdout          string        `json:"stdout,omitempty"`
	Stderr          string        `json:"stderr,omitempty"`
	ProcessTree     []ProcessNode `json:"process_tree"`
	FSDiffs         []FSDiff      `json:"fs_diffs"`
	NetworkCalls    []NetworkCall `json:"network_calls"`
}

type Timing struct {
	StartMS    int64 `json:"start_ms"`
	DurationMS int64 `json:"duration_ms"`
}

type ProcessNode struct {
	PID      int    `json:"pid"`
	Cmd      string `json:"cmd"`
	Children []int  `json:"children,omitempty"`
	Exited   bool   `json:"exited,omitempty"`
	ExitCode *int   `json:"exit_code,omitempty"`
	StartMs  int64  `json:"start_ms,omitempty"`
	EndMs    int64  `json:"end_ms,omitempty"`
}

type FSDiff struct {
	Path    string `json:"path"`
	Op      string `json:"op"`
	OldHash string `json:"old_hash,omitempty"`
	NewHash string `json:"new_hash,omitempty"`
}

type NetworkCall struct {
	Host      string    `json:"host"`
	BytesOut  int64     `json:"bytes_out"`
	BytesIn   int64     `json:"bytes_in"`
	Port      int       `json:"port,omitempty"`
	Protocol  string    `json:"protocol,omitempty"`
	Timestamp time.Time `json:"timestamp,omitempty"`
}

func (e *ExecutionGraph) ToJSON() ([]byte, error) {
	return json.Marshal(e)
}

func ExecutionGraphFromJSON(data []byte) (*ExecutionGraph, error) {
	var eg ExecutionGraph
	err := json.Unmarshal(data, &eg)
	return &eg, err
}
