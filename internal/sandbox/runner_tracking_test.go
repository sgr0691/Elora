package sandbox

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProcessTreeTracker_TracksChildProcesses(t *testing.T) {
	tracker := NewProcessTracker()
	ctx := context.Background()

	cmd := exec.Command("bash", "-c", "sleep 0.1 & sleep 0.2")
	err := cmd.Start()
	require.NoError(t, err)

	time.Sleep(50 * time.Millisecond)

	childPids, err := GetChildProcesses(cmd.Process.Pid)
	require.NoError(t, err, "GetChildProcesses should work")
	assert.Greater(t, len(childPids), 0, "Should find child processes")

	for _, childPid := range childPids {
		ppid := cmd.Process.Pid
		tracker.Track(ctx, childPid, ppid, []string{"sleep", "0.1"})
	}

	snapshot := tracker.Snapshot()
	assert.Greater(t, len(snapshot), 1, "Should track at least one child process")

	cmd.Process.Kill()
	cmd.Wait()
}

func TestProcessTreeTracker_BuildsTree(t *testing.T) {
	tracker := NewProcessTracker()
	ctx := context.Background()

	tracker.Track(ctx, 1, 0, []string{"bash"})
	tracker.Track(ctx, 2, 1, []string{"sleep", "10"})
	tracker.Track(ctx, 3, 1, []string{"grep", "foo"})
	tracker.Track(ctx, 4, 2, []string{"sh", "-c"})

	snapshot := tracker.Snapshot()
	require.Len(t, snapshot, 4)

	all := tracker.All()
	require.Len(t, all, 4)
}

func TestFileSystemDiff_CapturesCreate(t *testing.T) {
	fs := NewInMemoryFS()
	ctx := context.Background()

	testFile := filepath.Join(t.TempDir(), "test.txt")
	err := os.WriteFile(testFile, []byte("hello"), 0644)
	require.NoError(t, err)

	err = fs.RecordCreate(ctx, testFile, []byte("hello"))
	require.NoError(t, err)

	diffs := fs.GetDiffs()
	require.Len(t, diffs, 1)
	assert.Equal(t, "CREATE", diffs[0].Operation)
	assert.Equal(t, testFile, diffs[0].Path)
	assert.NotEmpty(t, diffs[0].ContentHash)
}

func TestFileSystemDiff_CapturesModify(t *testing.T) {
	fs := NewInMemoryFS()
	ctx := context.Background()

	testFile := filepath.Join(t.TempDir(), "test.txt")
	err := os.WriteFile(testFile, []byte("original"), 0644)
	require.NoError(t, err)

	err = fs.RecordModify(ctx, testFile, []byte("modified"))
	require.NoError(t, err)

	diffs := fs.GetDiffs()
	require.Len(t, diffs, 1)
	assert.Equal(t, "MODIFY", diffs[0].Operation)
}

func TestFileSystemDiff_CapturesDelete(t *testing.T) {
	fs := NewInMemoryFS()
	ctx := context.Background()

	testFile := "/tmp/nonexistent_test_file"

	err := fs.RecordDelete(ctx, testFile)
	require.NoError(t, err)

	diffs := fs.GetDiffs()
	require.Len(t, diffs, 1)
	assert.Equal(t, "DELETE", diffs[0].Operation)
}

func TestNetworkMonitor_TracksConnections(t *testing.T) {
	net := NewNetwork()
	ctx := context.Background()

	err := net.RecordCall(ctx, "example.com", 443, 1000, 500)
	require.NoError(t, err)

	calls := net.GetCalls()
	require.Len(t, calls, 1)
	assert.Equal(t, "example.com", calls[0].Host)
	assert.Equal(t, 443, calls[0].Port)
	assert.Equal(t, int64(1000), calls[0].BytesIn)
	assert.Equal(t, int64(500), calls[0].BytesOut)
}

func TestNetworkMonitor_Allowlist(t *testing.T) {
	net := NewNetwork()
	net.SetAllowlist([]string{"allowed.com", "*.example.com"})

	assert.True(t, net.IsAllowed("allowed.com"))
	assert.True(t, net.IsAllowed("api.example.com"))
	assert.False(t, net.IsAllowed("evil.com"))
}

func TestRealProcessTreeTracking(t *testing.T) {
	tracker := NewProcessTracker()
	ctx := context.Background()

	parentCmd := exec.Command("bash", "-c", `
		sleep 0.05 &
		wait
	`)
	err := parentCmd.Start()
	require.NoError(t, err)

	time.Sleep(20 * time.Millisecond)

	children, err := GetChildProcesses(parentCmd.Process.Pid)
	require.NoError(t, err, "GetChildProcesses should work")
	assert.Greater(t, len(children), 0, "Should find child processes")

	for _, pid := range children {
		tracker.Track(ctx, pid, parentCmd.Process.Pid, []string{"sleep"})
	}

	snapshot := tracker.Snapshot()
	assert.GreaterOrEqual(t, len(snapshot), 1, "Should track at least the child process")

	parentCmd.Process.Kill()
	parentCmd.Wait()
}

func TestNetworkConnectionDetection(t *testing.T) {
	cmd := exec.Command("curl", "-s", "--max-time", "2", "http://example.com")
	err := cmd.Start()
	require.NoError(t, err)

	time.Sleep(500 * time.Millisecond)

	connections, err := GetProcessNetworkConnections(cmd.Process.Pid)
	require.NoError(t, err, "GetProcessNetworkConnections should work")
	assert.NotNil(t, connections)

	cmd.Wait()
}

func TestFileSystemSnapshot(t *testing.T) {
	tempDir := t.TempDir()

	testFile := filepath.Join(tempDir, "test.txt")
	err := os.WriteFile(testFile, []byte("content"), 0644)
	require.NoError(t, err)

	before, err := SnapshotDirectory(tempDir)
	require.NoError(t, err)

	time.Sleep(10 * time.Millisecond)

	newFile := filepath.Join(tempDir, "new.txt")
	err = os.WriteFile(newFile, []byte("new content"), 0644)
	require.NoError(t, err)

	after, err := SnapshotDirectory(tempDir)
	require.NoError(t, err)

	diffs := CompareSnapshots(before, after)
	assert.GreaterOrEqual(t, len(diffs), 1)
}

func TestRunnerIntegration_ProcessTree(t *testing.T) {
	runner := NewRunner()
	ctx := context.Background()

	cfg := Config{
		Image:   "alpine:latest",
		Timeout: 10 * time.Second,
	}

	result, err := runner.Run(ctx, cfg, []string{"sh", "-c", "sleep 0.1 & sleep 0.2 & wait"})
	require.NoError(t, err)
	require.NotNil(t, result)

	err = runner.Wait(ctx)
	require.NoError(t, err)

	graph, err := runner.Graph(ctx)
	require.NoError(t, err)

	require.NotNil(t, graph.RootProcess)

	allProcesses := flattenProcessTree(graph.RootProcess)
	assert.Greater(t, len(allProcesses), 1, "Should track child processes spawned by the shell")
}

func flattenProcessTree(node *ProcessNode) []*ProcessNode {
	var result []*ProcessNode
	if node == nil {
		return result
	}
	result = append(result, node)
	for _, child := range node.Children {
		result = append(result, flattenProcessTree(child)...)
	}
	return result
}
