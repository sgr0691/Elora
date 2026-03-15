package sandbox

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type FileSnapshot map[string]FileSnapshotEntry

type FileSnapshotEntry struct {
	Path    string
	Size    int64
	Mode    os.FileMode
	ModTime time.Time
	Hash    string
}

func SnapshotDirectory(dir string) (FileSnapshot, error) {
	snapshot := make(FileSnapshot)

	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			return nil
		}

		entry := FileSnapshotEntry{
			Path:    path,
			Size:    info.Size(),
			Mode:    info.Mode(),
			ModTime: info.ModTime(),
		}

		if info.Size() < 1024*1024 {
			content, err := os.ReadFile(path)
			if err == nil {
				hash := sha256.Sum256(content)
				entry.Hash = hex.EncodeToString(hash[:])
			}
		}

		snapshot[path] = entry
		return nil
	})

	return snapshot, err
}

func CompareSnapshots(before, after FileSnapshot) []FileDiff {
	var diffs []FileDiff

	afterPaths := make(map[string]bool)
	for path := range after {
		afterPaths[path] = true
	}

	for path, beforeEntry := range before {
		if afterEntry, exists := after[path]; exists {
			if beforeEntry.Hash != afterEntry.Hash {
				diffs = append(diffs, FileDiff{
					Path:        path,
					Operation:   "MODIFY",
					OldPath:     beforeEntry.Hash,
					ContentHash: afterEntry.Hash,
				})
			}
			if beforeEntry.Size != afterEntry.Size {
				diffs = append(diffs, FileDiff{
					Path:      path,
					Operation: "MODIFY",
				})
			}
		} else {
			diffs = append(diffs, FileDiff{
				Path:      path,
				Operation: "DELETE",
			})
		}
		delete(afterPaths, path)
	}

	for path := range afterPaths {
		diffs = append(diffs, FileDiff{
			Path:      path,
			Operation: "CREATE",
		})
	}

	return diffs
}

type ProcessInfoSnapshot struct {
	PID    int
	PPID   int
	CMD    string
	Status string
}

func GetChildProcesses(pid int) ([]int, error) {
	var childPids []int

	cmd := exec.Command("pgrep", "-P", strconv.Itoa(pid))
	output, err := cmd.Output()
	if err != nil {
		return childPids, fmt.Errorf("failed to get child processes: %w", err)
	}

	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		childPid, err := strconv.Atoi(line)
		if err == nil {
			childPids = append(childPids, childPid)
		}
	}

	return childPids, nil
}

func GetProcessTree(pid int) ([]ProcessInfoSnapshot, error) {
	var processes []ProcessInfoSnapshot

	cmd := exec.Command("ps", "-o", "pid=,ppid=,comm=", "-g", strconv.Itoa(pid))
	output, err := cmd.Output()
	if err != nil {
		return processes, fmt.Errorf("failed to get process tree: %w", err)
	}

	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		parts := strings.Fields(line)
		if len(parts) < 3 {
			continue
		}

		pid, err := strconv.Atoi(parts[0])
		if err != nil {
			continue
		}
		ppid, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}

		processes = append(processes, ProcessInfoSnapshot{
			PID:    pid,
			PPID:   ppid,
			CMD:    strings.Join(parts[2:], " "),
			Status: "RUNNING",
		})
	}

	return processes, nil
}

type NetworkConnection struct {
	PID        int
	Protocol   string
	LocalAddr  string
	RemoteAddr string
	State      string
}

func GetProcessNetworkConnections(pid int) ([]NetworkConnection, error) {
	var connections []NetworkConnection

	cmd := exec.Command("lsof", "-i", "-a", "-p", strconv.Itoa(pid), "-n", "-P")
	output, err := cmd.Output()
	if err != nil {
		return connections, fmt.Errorf("failed to get network connections: %w", err)
	}

	scanner := bufio.NewScanner(strings.NewReader(string(output)))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "COMMAND") {
			continue
		}

		parts := strings.Fields(line)
		if len(parts) < 9 {
			continue
		}

		connPid, err := strconv.Atoi(parts[1])
		if err != nil || connPid != pid {
			continue
		}

		protocol := parts[7]
		localAddr := parts[8]

		var remoteAddr string
		var state string
		if len(parts) > 9 {
			remoteAddr = parts[9]
		}
		if len(parts) > 10 {
			state = parts[10]
		}

		connections = append(connections, NetworkConnection{
			PID:        connPid,
			Protocol:   protocol,
			LocalAddr:  localAddr,
			RemoteAddr: remoteAddr,
			State:      state,
		})
	}

	return connections, nil
}

type FileSystemWatcher struct {
	mu           sync.RWMutex
	watchedPaths map[string]bool
	events       []FileSystemEvent
	stopCh       chan struct{}
}

type FileSystemEvent struct {
	Path      string
	Operation string
	Timestamp time.Time
}

func NewFileSystemWatcher() *FileSystemWatcher {
	return &FileSystemWatcher{
		watchedPaths: make(map[string]bool),
		events:       []FileSystemEvent{},
		stopCh:       make(chan struct{}),
	}
}

func (w *FileSystemWatcher) Watch(ctx context.Context, dir string) error {
	w.mu.Lock()
	w.watchedPaths[dir] = true
	w.mu.Unlock()

	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-w.stopCh:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				w.scanDirectory(dir)
			}
		}
	}()

	return nil
}

func (w *FileSystemWatcher) scanDirectory(dir string) {
	filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		return nil
	})
}

func (w *FileSystemWatcher) Stop() {
	close(w.stopCh)
}

func (w *FileSystemWatcher) GetEvents() []FileSystemEvent {
	w.mu.RLock()
	defer w.mu.RUnlock()

	result := make([]FileSystemEvent, len(w.events))
	copy(result, w.events)
	return result
}

type NetworkMonitor struct {
	mu          sync.RWMutex
	connections map[int][]NetworkConnection
	stopCh      chan struct{}
}

func NewNetworkMonitor() *NetworkMonitor {
	return &NetworkMonitor{
		connections: make(map[int][]NetworkConnection),
		stopCh:      make(chan struct{}),
	}
}

func (m *NetworkMonitor) Monitor(ctx context.Context, pid int) error {
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-m.stopCh:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				conns, err := GetProcessNetworkConnections(pid)
				if err != nil {
					continue
				}
				m.mu.Lock()
				m.connections[pid] = conns
				m.mu.Unlock()
			}
		}
	}()

	return nil
}

func (m *NetworkMonitor) Stop() {
	close(m.stopCh)
}

func (m *NetworkMonitor) GetConnections(pid int) []NetworkConnection {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]NetworkConnection, len(m.connections[pid]))
	copy(result, m.connections[pid])
	return result
}

type ProcessMonitor struct {
	mu        sync.RWMutex
	processes map[int]ProcessInfoSnapshot
	stopCh    chan struct{}
}

func NewProcessMonitor() *ProcessMonitor {
	return &ProcessMonitor{
		processes: make(map[int]ProcessInfoSnapshot),
		stopCh:    make(chan struct{}),
	}
}

func (m *ProcessMonitor) Monitor(ctx context.Context, rootPid int) error {
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-m.stopCh:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				procs, err := GetProcessTree(rootPid)
				if err != nil {
					continue
				}
				m.mu.Lock()
				for _, p := range procs {
					m.processes[p.PID] = p
				}
				m.mu.Unlock()
			}
		}
	}()

	return nil
}

func (m *ProcessMonitor) Stop() {
	close(m.stopCh)
}

func (m *ProcessMonitor) GetProcesses() []ProcessInfoSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]ProcessInfoSnapshot, 0, len(m.processes))
	for _, p := range m.processes {
		result = append(result, p)
	}
	return result
}

func ParseNetworkFromStrace(output string) []NetworkCall {
	var calls []NetworkCall

	connectRegex := regexp.MustCompile(`connect\((\d+), \{sa_family=([A-Z]+), (?:sin_port=htons\((\d+)\), )?sin_addr=inet_addr\("([^"]+)"\)\}, (\d+)\)`)
	readRegex := regexp.MustCompile(`read\((\d+), "([^"]*)", (\d+)\)`)
	writeRegex := regexp.MustCompile(`write\((\d+), "([^"]*)", (\d+)\)`)

	connections := make(map[int]string)

	for _, match := range connectRegex.FindAllStringSubmatch(output, -1) {
		if len(match) >= 5 {
			fd, _ := strconv.Atoi(match[1])
			port := 0
			if match[3] != "" {
				port, _ = strconv.Atoi(match[3])
			}
			host := match[4]
			connections[fd] = host
			calls = append(calls, NetworkCall{
				Host:      host,
				Port:      port,
				Timestamp: time.Now(),
			})
		}
	}

	for _, match := range readRegex.FindAllStringSubmatch(output, -1) {
		if len(match) >= 4 {
			fd, _ := strconv.Atoi(match[1])
			if host, ok := connections[fd]; ok {
				size, _ := strconv.Atoi(match[3])
				calls = append(calls, NetworkCall{
					Host:      host,
					BytesIn:   int64(size),
					Timestamp: time.Now(),
				})
			}
		}
	}

	for _, match := range writeRegex.FindAllStringSubmatch(output, -1) {
		if len(match) >= 4 {
			fd, _ := strconv.Atoi(match[1])
			if host, ok := connections[fd]; ok {
				size, _ := strconv.Atoi(match[3])
				calls = append(calls, NetworkCall{
					Host:      host,
					BytesOut:  int64(size),
					Timestamp: time.Now(),
				})
			}
		}
	}

	return calls
}

func CaptureNetworkWithStrace(ctx context.Context, cmd *exec.Cmd) ([]NetworkCall, error) {
	var calls []NetworkCall

	args := []string{"-e", "trace=connect,read,write", "-f", "-o", "/tmp/strace_output.txt"}
	args = append(args, cmd.Args...)
	straceCmd := exec.CommandContext(ctx, "strace", args...)

	err := straceCmd.Start()
	if err != nil {
		return calls, fmt.Errorf("failed to start strace: %w", err)
	}

	err = straceCmd.Wait()

	output, err := os.ReadFile("/tmp/strace_output.txt")
	if err != nil {
		return calls, fmt.Errorf("failed to read strace output: %w", err)
	}

	calls = ParseNetworkFromStrace(string(output))

	os.Remove("/tmp/strace_output.txt")

	return calls, nil
}
