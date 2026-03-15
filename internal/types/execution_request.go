package types

import (
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrInvalidImage       = errors.New("invalid image: must be non-empty")
	ErrInvalidCommand     = errors.New("invalid command: must be non-empty")
	ErrInvalidTimeout     = errors.New("invalid timeout: must be positive")
	ErrInvalidEgressAllow = errors.New("invalid net_egress_allow: host must be non-empty")
)

type ExecutionRequest struct {
	Image   string            `json:"image"`
	Command []string          `json:"command"`
	Env     map[string]string `json:"env,omitempty"`
	Policy  *Policy           `json:"policy,omitempty"`
	Consult *ConsultConfig    `json:"consult,omitempty"`
}

func (r *ExecutionRequest) Validate() error {
	if r.Image == "" {
		return ErrInvalidImage
	}
	if len(r.Command) == 0 {
		return ErrInvalidCommand
	}
	if r.Policy != nil {
		if err := r.Policy.Validate(); err != nil {
			return err
		}
	}
	return nil
}

type Policy struct {
	FSWriteAllow   []string      `json:"fs_write_allow,omitempty"`
	NetEgressAllow []string      `json:"net_egress_allow,omitempty"`
	TimeoutSec     int           `json:"timeout_sec"`
	EnvAllow       []string      `json:"env_allow,omitempty"`
	NetworkPolicy  NetworkPolicy `json:"network_policy,omitempty"`
}

func (p *Policy) Validate() error {
	if p.TimeoutSec <= 0 {
		return ErrInvalidTimeout
	}
	for _, host := range p.NetEgressAllow {
		if host == "" {
			return ErrInvalidEgressAllow
		}
	}
	return nil
}

type NetworkPolicy struct {
	AllowAll  bool     `json:"allow_all,omitempty"`
	AllowList []string `json:"allow_list,omitempty"`
	DenyList  []string `json:"deny_list,omitempty"`
}

type ConsultConfig struct {
	Enabled        bool     `json:"enabled"`
	Providers      []string `json:"providers"`
	PromptTemplate string   `json:"prompt_template,omitempty"`
	TimeoutSec     int      `json:"timeout_sec,omitempty"`
}

func (c *ConsultConfig) Validate() error {
	if c.Enabled && len(c.Providers) == 0 {
		return errors.New("invalid consult config: at least one provider required when enabled")
	}
	return nil
}

func (e *ExecutionRequest) ToJSON() ([]byte, error) {
	return json.Marshal(e)
}

func ExecutionRequestFromJSON(data []byte) (*ExecutionRequest, error) {
	var er ExecutionRequest
	err := json.Unmarshal(data, &er)
	return &er, err
}

type ExecutionStatus string

const (
	StatusQueued    ExecutionStatus = "QUEUED"
	StatusRunning   ExecutionStatus = "RUNNING"
	StatusSucceeded ExecutionStatus = "SUCCEEDED"
	StatusFailed    ExecutionStatus = "FAILED"
)

type ExecutionResponse struct {
	ExecutionID string          `json:"execution_id"`
	SessionID   string          `json:"session_id"`
	Status      ExecutionStatus `json:"status"`
	CreatedAt   time.Time       `json:"created_at,omitempty"`
}
