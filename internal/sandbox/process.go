package sandbox

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type ProcessTracker interface {
	Track(ctx context.Context, pid int, ppid int, cmd []string) (*ProcessNode, error)
	Find(pid int) (*ProcessNode, error)
	All() []*ProcessNode
	KillTree(ctx context.Context, pid int) error
	Snapshot() []ProcessInfo
}

type processTracker struct {
	mu        sync.RWMutex
	processes map[int]*ProcessNode
	root      *ProcessNode
}

func NewProcessTracker() ProcessTracker {
	return &processTracker{
		processes: make(map[int]*ProcessNode),
	}
}

func (pt *processTracker) Track(ctx context.Context, pid int, ppid int, cmd []string) (*ProcessNode, error) {
	pt.mu.Lock()
	defer pt.mu.Unlock()

	if _, exists := pt.processes[pid]; exists {
		return nil, fmt.Errorf("process %d already tracked", pid)
	}

	node := &ProcessNode{
		Info: ProcessInfo{
			PID:    pid,
			PPID:   ppid,
			CMD:    cmd,
			Start:  time.Now(),
			Status: "RUNNING",
		},
		Children: []*ProcessNode{},
	}

	pt.processes[pid] = node

	if ppid == 0 {
		pt.root = node
		return node, nil
	}

	parent, exists := pt.processes[ppid]
	if !exists {
		parent = &ProcessNode{
			Info: ProcessInfo{
				PID:   ppid,
				PPID:  0,
				CMD:   []string{"unknown"},
				Start: time.Now(),
			},
			Children: []*ProcessNode{},
		}
		pt.processes[ppid] = parent
	}

	parent.Children = append(parent.Children, node)

	return node, nil
}

func (pt *processTracker) Find(pid int) (*ProcessNode, error) {
	pt.mu.RLock()
	defer pt.mu.RUnlock()

	node, exists := pt.processes[pid]
	if !exists {
		return nil, fmt.Errorf("process %d not found", pid)
	}

	return node, nil
}

func (pt *processTracker) All() []*ProcessNode {
	pt.mu.RLock()
	defer pt.mu.RUnlock()

	result := make([]*ProcessNode, 0, len(pt.processes))
	for _, node := range pt.processes {
		result = append(result, node)
	}

	return result
}

func (pt *processTracker) KillTree(ctx context.Context, pid int) error {
	pt.mu.Lock()
	defer pt.mu.Unlock()

	node, exists := pt.processes[pid]
	if !exists {
		return fmt.Errorf("process %d not found", pid)
	}

	pt.killNodeRecursive(node)
	return nil
}

func (pt *processTracker) killNodeRecursive(node *ProcessNode) {
	node.Info.Status = "KILLED"
	node.Info.End = time.Now()

	for _, child := range node.Children {
		pt.killNodeRecursive(child)
	}
}

func (pt *processTracker) Snapshot() []ProcessInfo {
	pt.mu.RLock()
	defer pt.mu.RUnlock()

	snapshot := make([]ProcessInfo, 0, len(pt.processes))
	for _, node := range pt.processes {
		snapshot = append(snapshot, node.Info)
	}

	return snapshot
}

func BuildProcessTree(nodes []*ProcessNode) *ProcessNode {
	if len(nodes) == 0 {
		return nil
	}

	nodeMap := make(map[int]*ProcessNode)
	var root *ProcessNode

	for _, node := range nodes {
		nodeMap[node.Info.PID] = node
		if node.Info.PPID == 0 {
			root = node
		}
	}

	for _, node := range nodes {
		if node.Info.PPID != 0 {
			parent, exists := nodeMap[node.Info.PPID]
			if exists {
				parent.Children = append(parent.Children, node)
			}
		}
	}

	return root
}

func (pt *processTracker) SetRoot(root *ProcessNode) {
	pt.mu.Lock()
	defer pt.mu.Unlock()
	pt.root = root
}

func (pt *processTracker) Root() *ProcessNode {
	pt.mu.RLock()
	defer pt.mu.RUnlock()
	return pt.root
}
