package sandbox

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

type Network interface {
	RecordCall(ctx context.Context, host string, port int, bytesIn int64, bytesOut int64) error
	IsAllowed(host string) bool
	GetCalls() []NetworkCall
	GetAllowlist() []string
	SetAllowlist(hosts []string)
	Clear() error
}

type network struct {
	mu        sync.RWMutex
	calls     []NetworkCall
	allowlist []string
}

func NewNetwork() Network {
	return &network{
		calls:     []NetworkCall{},
		allowlist: []string{},
	}
}

func (n *network) RecordCall(ctx context.Context, host string, port int, bytesIn int64, bytesOut int64) error {
	n.mu.Lock()
	defer n.mu.Unlock()

	allowed := n.isAllowedLocked(host)

	call := NetworkCall{
		Host:      host,
		Port:      port,
		BytesIn:   bytesIn,
		BytesOut:  bytesOut,
		Timestamp: time.Now(),
		Allowed:   allowed,
	}

	n.calls = append(n.calls, call)

	return nil
}

func (n *network) IsAllowed(host string) bool {
	n.mu.RLock()
	defer n.mu.RUnlock()

	return n.isAllowedLocked(host)
}

func (n *network) isAllowedLocked(host string) bool {
	if len(n.allowlist) == 0 {
		return true
	}

	for _, allowed := range n.allowlist {
		if allowed == "*" {
			return true
		}

		if allowed == host {
			return true
		}

		if isSubdomain(host, allowed) {
			return true
		}

		if _, cidr, err := net.ParseCIDR(allowed); err == nil {
			if ip := net.ParseIP(host); ip != nil {
				if cidr.Contains(ip) {
					return true
				}
			}
		}
	}

	return false
}

func (n *network) GetCalls() []NetworkCall {
	n.mu.RLock()
	defer n.mu.RUnlock()

	result := make([]NetworkCall, len(n.calls))
	copy(result, n.calls)

	return result
}

func (n *network) GetAllowlist() []string {
	n.mu.RLock()
	defer n.mu.RUnlock()

	result := make([]string, len(n.allowlist))
	copy(result, n.allowlist)

	return result
}

func (n *network) SetAllowlist(hosts []string) {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.allowlist = make([]string, len(hosts))
	copy(n.allowlist, hosts)
}

func (n *network) Clear() error {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.calls = []NetworkCall{}
	return nil
}

func isSubdomain(host, pattern string) bool {
	if !strings.HasPrefix(pattern, "*.") {
		return false
	}
	suffix := strings.TrimPrefix(pattern, "*.")
	if suffix == "" {
		return false
	}
	return strings.HasSuffix(host, suffix) && (len(host) > len(suffix) && host[len(host)-len(suffix)-1] == '.') || host == suffix
}

type DNSResolver interface {
	Resolve(ctx context.Context, domain string) ([]string, error)
}

type dnsResolver struct {
	mu    sync.RWMutex
	cache map[string][]string
	ttl   time.Duration
}

func NewDNSResolver(ttl time.Duration) DNSResolver {
	return &dnsResolver{
		cache: make(map[string][]string),
		ttl:   ttl,
	}
}

func (r *dnsResolver) Resolve(ctx context.Context, domain string) ([]string, error) {
	r.mu.RLock()
	if cached, ok := r.cache[domain]; ok {
		r.mu.RUnlock()
		return cached, nil
	}
	r.mu.RUnlock()

	ips, err := net.LookupHost(domain)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve %s: %w", domain, err)
	}

	r.mu.Lock()
	r.cache[domain] = ips
	r.mu.Unlock()

	go func() {
		time.Sleep(r.ttl)
		r.mu.Lock()
		delete(r.cache, domain)
		r.mu.Unlock()
	}()

	return ips, nil
}

type ConnectionTracker interface {
	TrackConnection(ctx context.Context, connID string, localAddr, remoteAddr string) error
	CloseConnection(ctx context.Context, connID string) error
	GetActiveConnections() int
}

type connectionTracker struct {
	mu          sync.RWMutex
	connections map[string]time.Time
}

func NewConnectionTracker() ConnectionTracker {
	return &connectionTracker{
		connections: make(map[string]time.Time),
	}
}

func (ct *connectionTracker) TrackConnection(ctx context.Context, connID string, localAddr, remoteAddr string) error {
	ct.mu.Lock()
	defer ct.mu.Unlock()

	ct.connections[connID] = time.Now()

	return nil
}

func (ct *connectionTracker) CloseConnection(ctx context.Context, connID string) error {
	ct.mu.Lock()
	defer ct.mu.Unlock()

	delete(ct.connections, connID)

	return nil
}

func (ct *connectionTracker) GetActiveConnections() int {
	ct.mu.RLock()
	defer ct.mu.RUnlock()

	return len(ct.connections)
}

type NetworkStats struct {
	TotalCalls    int
	AllowedCalls  int
	BlockedCalls  int
	TotalBytesIn  int64
	TotalBytesOut int64
	UniqueHosts   int
}

func CalculateStats(calls []NetworkCall) NetworkStats {
	stats := NetworkStats{
		TotalCalls:    len(calls),
		AllowedCalls:  0,
		BlockedCalls:  0,
		TotalBytesIn:  0,
		TotalBytesOut: 0,
	}

	hosts := make(map[string]bool)

	for _, call := range calls {
		if call.Allowed {
			stats.AllowedCalls++
		} else {
			stats.BlockedCalls++
		}

		stats.TotalBytesIn += call.BytesIn
		stats.TotalBytesOut += call.BytesOut
		hosts[call.Host] = true
	}

	stats.UniqueHosts = len(hosts)

	return stats
}
