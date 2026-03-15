package replay

import (
	"sort"
	"time"

	"github.com/agentbox/elora/internal/types"
)

type DriftDetector interface {
	Detect(original, replay *types.ExecutionGraph) DriftResult
}

type DriftResult struct {
	DriftPercent  float64
	Summary       []string
	Deterministic bool
}

type driftDetector struct {
	ignoreTimestamps bool
	timingTolerance  float64
}

func NewDriftDetector(opts ...DriftOption) DriftDetector {
	d := &driftDetector{
		ignoreTimestamps: true,
		timingTolerance:  0.1,
	}
	for _, opt := range opts {
		opt(d)
	}
	return d
}

type DriftOption func(*driftDetector)

func WithIgnoreTimestamps(ignore bool) DriftOption {
	return func(d *driftDetector) {
		d.ignoreTimestamps = ignore
	}
}

func WithTimingTolerance(tolerance float64) DriftOption {
	return func(d *driftDetector) {
		d.timingTolerance = tolerance
	}
}

func (d *driftDetector) Detect(original, replay *types.ExecutionGraph) DriftResult {
	var summary []string
	totalChecks := 0
	failedChecks := 0

	if original.ExitStatus != replay.ExitStatus {
		summary = append(summary, "Exit status mismatch")
		failedChecks++
	}
	totalChecks++

	fsDrift := d.compareFSDiffs(original.FSDiffs, replay.FSDiffs)
	if len(fsDrift) > 0 {
		summary = append(summary, fsDrift...)
		failedChecks += len(fsDrift)
	}
	totalChecks++

	netDrift := d.compareNetworkCalls(original.NetworkCalls, replay.NetworkCalls)
	if len(netDrift) > 0 {
		summary = append(summary, netDrift...)
		failedChecks += len(netDrift)
	}
	totalChecks++

	procDrift := d.compareProcessTrees(original.ProcessTree, replay.ProcessTree)
	if len(procDrift) > 0 {
		summary = append(summary, procDrift...)
		failedChecks += len(procDrift)
	}
	totalChecks++

	if !d.ignoreTimestamps {
		timingDrift := d.compareTiming(original.Timing, replay.Timing)
		if len(timingDrift) > 0 {
			summary = append(summary, timingDrift...)
			failedChecks += len(timingDrift)
		}
		totalChecks++
	} else {
		summary = append(summary, "Timing comparison skipped (timestamps ignored)")
	}

	driftPercent := 0.0
	if totalChecks > 0 {
		driftPercent = float64(failedChecks) / float64(totalChecks) * 100.0
	}

	deterministic := driftPercent == 0.0

	return DriftResult{
		DriftPercent:  driftPercent,
		Summary:       summary,
		Deterministic: deterministic,
	}
}

func (d *driftDetector) compareFSDiffs(original, replay []types.FSDiff) []string {
	var summary []string

	if len(original) != len(replay) {
		summary = append(summary, "File system diff count mismatch")
		return summary
	}

	origSorted := make([]types.FSDiff, len(original))
	copy(origSorted, original)
	replSorted := make([]types.FSDiff, len(replay))
	copy(replSorted, replay)

	sort.Slice(origSorted, func(i, j int) bool {
		return origSorted[i].Path < origSorted[j].Path
	})
	sort.Slice(replSorted, func(i, j int) bool {
		return replSorted[i].Path < replSorted[j].Path
	})

	for i := range origSorted {
		if origSorted[i].Path != replSorted[i].Path {
			summary = append(summary, "File path mismatch")
			continue
		}
		if origSorted[i].Op != replSorted[i].Op {
			summary = append(summary, "File operation mismatch")
			continue
		}
		if origSorted[i].NewHash != replSorted[i].NewHash {
			summary = append(summary, "File content hash mismatch")
		}
	}

	return summary
}

func (d *driftDetector) compareNetworkCalls(original, replay []types.NetworkCall) []string {
	var summary []string

	if len(original) != len(replay) {
		summary = append(summary, "Network call count mismatch")
		return summary
	}

	for i := range original {
		orig := original[i]
		repl := replay[i]

		if orig.Host != repl.Host {
			summary = append(summary, "Network host mismatch")
		}
		if orig.BytesOut != repl.BytesOut {
			summary = append(summary, "Network bytes out mismatch")
		}
		if orig.BytesIn != repl.BytesIn {
			summary = append(summary, "Network bytes in mismatch")
		}
	}

	return summary
}

func (d *driftDetector) compareProcessTrees(original, replay []types.ProcessNode) []string {
	var summary []string

	if len(original) != len(replay) {
		summary = append(summary, "Process tree size mismatch")
		return summary
	}

	origPIDs := make(map[int]types.ProcessNode)
	for _, p := range original {
		origPIDs[p.PID] = p
	}

	replPIDs := make(map[int]types.ProcessNode)
	for _, p := range replay {
		replPIDs[p.PID] = p
	}

	for pid, origProc := range origPIDs {
		replProc, exists := replPIDs[pid]
		if !exists {
			summary = append(summary, "Missing process in replay")
			continue
		}

		if origProc.Cmd != replProc.Cmd {
			summary = append(summary, "Process command mismatch")
		}
		if origProc.Exited != replProc.Exited {
			summary = append(summary, "Process exit state mismatch")
		}
		if origProc.ExitCode != nil && replProc.ExitCode != nil {
			if *origProc.ExitCode != *replProc.ExitCode {
				summary = append(summary, "Process exit code mismatch")
			}
		}
	}

	return summary
}

func (d *driftDetector) compareTiming(original, replay types.Timing) []string {
	var summary []string

	durationDiff := float64(original.DurationMS - replay.DurationMS)
	if durationDiff < 0 {
		durationDiff = -durationDiff
	}

	toleranceMS := float64(original.DurationMS) * d.timingTolerance
	if durationDiff > toleranceMS {
		summary = append(summary, "Execution duration drift detected")
	}

	return summary
}

func (d *driftDetector) isNondeterministic(data string) bool {
	nondeterministicPatterns := []string{
		"timestamp",
		"random",
		"uuid",
		"time.Now()",
		"time.",
	}

	lower := data
	for _, pattern := range nondeterministicPatterns {
		if contains(lower, pattern) {
			return true
		}
	}
	return false
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func ExtractNondeterminisms(graph *types.ExecutionGraph) []string {
	var nondet []string

	for _, call := range graph.NetworkCalls {
		if !call.Timestamp.IsZero() {
			nondet = append(nondet, "network_timestamp")
		}
	}

	return nondet
}

func NormalizeTimestamp(t time.Time) time.Time {
	return t.Truncate(time.Second)
}
