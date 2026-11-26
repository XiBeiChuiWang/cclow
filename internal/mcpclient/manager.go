// Package mcpclient owns scoped MCP client connections, never business task state.
package mcpclient

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/XiBeiChuiWang/cclow/internal/core"
	"github.com/XiBeiChuiWang/cclow/internal/secret"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Options struct {
	EnabledDrivers                       []string
	Secrets                              core.SecretResolver
	DataRoot, DockerSocket, DockerBinary string
	HTTPClient                           *http.Client
}
type entry struct {
	mu                   sync.Mutex
	tenant, conversation string
	serverID             string
	session              *mcp.ClientSession
	cleanup              func()
	refs                 int
	last                 time.Time
	stale                bool
}
type Manager struct {
	ctx     context.Context
	cancel  context.CancelFunc
	options Options
	mu      sync.Mutex
	entries map[string]*entry
	closed  bool
}

func New(ctx context.Context, o Options) (*Manager, error) {
	c, cancel := context.WithCancel(ctx)
	return &Manager{ctx: c, cancel: cancel, options: o, entries: map[string]*entry{}}, nil
}
func digest(v any) string {
	raw, _ := json.Marshal(v)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func unavailable() error {
	return &core.Error{Code: "MCP_UNAVAILABLE", Message: "MCP connection or capability discovery failed", HTTPStatus: 503, Stage: "mcp", Retryable: true}
}
func unknown() error {
	return &core.Error{Code: "EXECUTION_UNKNOWN", Message: "MCP call outcome is unknown; automatic replay is unsafe", HTTPStatus: 409, Stage: "mcp"}
}

// discardSession requires the entry lock. A later discovery may reconnect,
// while the durable invocation remains the authority on business-call recovery.
func discardSession(e *entry) {
	if e.session != nil {
		_ = e.session.Close()
		e.session = nil
	}
	if e.cleanup != nil {
		e.cleanup()
		e.cleanup = nil
	}
}
func closeEntry(e *entry) { e.mu.Lock(); defer e.mu.Unlock(); discardSession(e) }

func timeout(s core.MCPServer) time.Duration {
	if s.TimeoutSeconds < 1 {
		return 30 * time.Second
	}
	return time.Duration(s.TimeoutSeconds) * time.Second
}
func (m *Manager) callContext(ctx context.Context, s core.MCPServer) (context.Context, func()) {
	call, cancel := context.WithTimeout(ctx, timeout(s))
	stop := context.AfterFunc(m.ctx, cancel)
	return call, func() { stop(); cancel() }
}
func (m *Manager) acquire(ctx context.Context, cfg core.AgentConfig, conversation string, s core.MCPServer) (*entry, func(), error) {
	versions := []string{}
	refs := []string{s.BearerTokenEnv}
	purposes := []string{"mcp"}
	if s.Execution != nil {
		for _, ref := range s.Execution.CLIEnv {
			refs = append(refs, ref)
			purposes = append(purposes, "cli")
		}
	}
	for i, ref := range refs {
		if ref == "" {
			continue
		}
		value, e := secret.Resolve(ctx, m.options.Secrets, cfg.TenantID, purposes[i], ref)
		if e != nil {
			return nil, nil, unavailable()
		}
		versions = append(versions, digest([]string{ref, value.Version, digest(value.Value)}))
	}
	sort.Strings(versions)
	key := digest([]any{cfg.TenantID, conversation, s, versions})
	m.mu.Lock()
	if m.closed || m.ctx.Err() != nil {
		m.mu.Unlock()
		return nil, nil, unavailable()
	}
	retired := []*entry{}
	for oldKey, old := range m.entries {
		if oldKey != key && old.tenant == cfg.TenantID && old.conversation == conversation && old.serverID == s.ID {
			old.stale = true
			if old.refs == 0 {
				delete(m.entries, oldKey)
				retired = append(retired, old)
			}
		}
	}
	e := m.entries[key]
	var victim *entry
	if e == nil {
		if len(m.entries) >= 128 {
			var oldest string
			for k, c := range m.entries {
				if c.refs == 0 && (victim == nil || c.last.Before(victim.last)) {
					oldest, victim = k, c
				}
			}
			if victim == nil {
				m.mu.Unlock()
				return nil, nil, unavailable()
			}
			delete(m.entries, oldest)
		}
		e = &entry{tenant: cfg.TenantID, conversation: conversation, serverID: s.ID, last: time.Now()}
		m.entries[key] = e
	}
	e.refs++
	m.mu.Unlock()
	for _, old := range retired {
		closeEntry(old)
	}
	if victim != nil {
		closeEntry(victim)
	}
	e.mu.Lock()
	release := func() {
		e.mu.Unlock()
		m.mu.Lock()
		e.refs--
		e.last = time.Now()
		remove := e.refs == 0 && e.stale
		if remove {
			delete(m.entries, key)
		}
		m.mu.Unlock()
		if remove {
			closeEntry(e)
		}
	}
	if e.session == nil {
		call, cancel := m.callContext(ctx, s)
		defer cancel()
		transport, cleanup, err := m.transport(cfg, conversation, s)
		if err != nil {
			release()
			return nil, nil, err
		}
		client := mcp.NewClient(&mcp.Implementation{Name: "cclow", Version: "0.4"}, &mcp.ClientOptions{Capabilities: &mcp.ClientCapabilities{}, MultiRoundTrip: &mcp.MultiRoundTripOptions{Disabled: true}})
		e.session, err = client.Connect(call, transport, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
		if err != nil {
			cleanup()
			release()
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			return nil, nil, unavailable()
		}
		e.cleanup = cleanup
	}
	return e, release, nil
}

// Refresh retires idle connections immediately; in-flight calls keep their owner.
func (m *Manager) Refresh(tenant, conversation string) {
	m.mu.Lock()
	var retired []*entry
	for k, e := range m.entries {
		if e.tenant == tenant && (conversation == "" || e.conversation == conversation) {
			e.stale = true
			if e.refs == 0 {
				delete(m.entries, k)
				retired = append(retired, e)
			}
		}
	}
	m.mu.Unlock()
	for _, e := range retired {
		closeEntry(e)
	}
}
func (m *Manager) Close() error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	m.cancel()
	all := m.entries
	m.entries = map[string]*entry{}
	m.mu.Unlock()
	var wg sync.WaitGroup
	for _, e := range all {
		wg.Go(func() { closeEntry(e) })
	}
	wg.Wait()
	return nil
}
func (m *Manager) transport(cfg core.AgentConfig, conversation string, s core.MCPServer) (mcp.Transport, func(), error) {
	switch s.Transport {
	case "http":
		client := m.httpClient(cfg.TenantID, s)
		return &mcp.StreamableClientTransport{Endpoint: s.Endpoint, HTTPClient: client, MaxRetries: -1, DisableStandaloneSSE: true, MaxEventSize: 1 << 20}, client.CloseIdleConnections, nil
	case "stdio":
		return m.localTransport(cfg, conversation, s)
	default:
		return nil, nil, errors.New("unsupported MCP transport")
	}
}
