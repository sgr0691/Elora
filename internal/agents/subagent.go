package agents

import (
	"context"
	"fmt"
	"time"
)

// Task represents a unit of work assigned to a SubAgent.
type Task interface {
	ID() string
	Description() string
	Run(ctx context.Context) error
}

// SubAgent is a lightweight orchestrator for a group of tasks.
type SubAgent struct {
	Name  string
	Tasks []Task
}

// RunAll executes all tasks sequentially for a SubAgent.
func (s *SubAgent) RunAll(ctx context.Context) error {
	for _, t := range s.Tasks {
		if err := t.Run(ctx); err != nil {
			return fmt.Errorf("sub-agent %s failed on task %s: %w", s.Name, t.ID(), err)
		}
	}
	return nil
}

// MockTask is a minimal stand-in for a concrete MVP task.
type MockTask struct {
	id          string
	description string
	duration    time.Duration
}

func (m *MockTask) ID() string          { return m.id }
func (m *MockTask) Description() string { return m.description }
func (m *MockTask) Run(ctx context.Context) error {
	select {
	case <-time.After(m.duration):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
