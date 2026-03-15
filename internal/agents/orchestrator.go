package agents

import (
	"context"
	"log"
	"time"
)

// Plan is a simplified container describing phases and their sub-agents.
type Plan struct {
	Phases []Phase
}

type Phase struct {
	Name   string
	Agents []string // optional mapping to agent names
	Tasks  []Task   // tasks to execute in this phase
}

// RunPlan executes all phases sequentially using their attached tasks. This is a
// lightweight orchestrator; in a full MVP, each phase would spawn a dedicated
// SubAgent process or goroutine.
func RunPlan(ctx context.Context, plan Plan) error {
	for _, ph := range plan.Phases {
		log.Printf("Starting phase: %s", ph.Name)
		// In MVP, run tasks sequentially; could parallelize per phase later.
		for _, t := range ph.Tasks {
			if err := t.Run(ctx); err != nil {
				return err
			}
		}
		log.Printf("Completed phase: %s", ph.Name)
		// small pause to simulate phase boundary
		time.Sleep(time.Second)
	}
	return nil
}
