package config

import (
	"fmt"
	"github.com/XiBeiChuiWang/cclow/internal/core"
	"net/url"
	"slices"
	"strings"
)

func extensionEndpoint(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && u.Host != "" && (u.Scheme == "https" || u.Scheme == "http") && u.User == nil && u.Fragment == "" && u.RawQuery == ""
}
func (c *Config) validateExtensions() error {
	reserved := c.deploymentReferences()
	for _, k := range c.AccessKeys {
		reserved[k.KeyEnv] = true
	}
	for _, t := range c.Tenants {
		for _, m := range t.Models {
			if !strings.HasPrefix(m.APIKeyEnv, "secret:") {
				reserved[m.APIKeyEnv] = true
			}
		}
	}
	validRef := func(ref string) bool { return ref == "" || validSecretRef(ref) && !reserved[ref] }
	for ti := range c.Tenants {
		t := &c.Tenants[ti]
		servers := map[string]bool{}
		sources := map[string]bool{}
		if len(t.MCPServers) > 32 || len(t.KnowledgeSources) > 32 {
			return fmt.Errorf("at most 32 MCP servers and knowledge sources per tenant")
		}
		for i := range t.MCPServers {
			s := &t.MCPServers[i]
			if !validID(s.ID) || servers[s.ID] || !validRef(s.BearerTokenEnv) {
				return fmt.Errorf("invalid MCP identity or secret reference")
			}
			servers[s.ID] = true
			if s.TimeoutSeconds == 0 {
				s.TimeoutSeconds = 30
			}
			if s.TimeoutSeconds < 1 || s.TimeoutSeconds > 3600 {
				return fmt.Errorf("invalid MCP timeout")
			}
			switch s.Transport {
			case "http":
				if !extensionEndpoint(s.Endpoint) || len(s.Command) > 0 || s.Execution != nil {
					return fmt.Errorf("invalid HTTP MCP configuration")
				}
			case "stdio":
				if s.Execution == nil || s.Endpoint != "" || s.BearerTokenEnv != "" || len(s.Command) == 0 || len(s.Command) > 64 || !strings.HasPrefix(s.Command[0], "/") {
					return fmt.Errorf("local MCP requires managed execution and an absolute container command")
				}
				for _, a := range s.Command {
					if strings.ContainsRune(a, 0) || len(a) > 65536 {
						return fmt.Errorf("invalid MCP command")
					}
				}
			default:
				return fmt.Errorf("unsupported MCP transport")
			}
			if len(s.AllowedTools) > 128 || len(s.ResourceURIs) > 128 || len(s.PromptNames) > 128 {
				return fmt.Errorf("MCP visibility list exceeds 128 entries")
			}
			for _, list := range [][]string{s.AllowedTools, s.ResourceURIs, s.PromptNames} {
				seen := map[string]bool{}
				for _, v := range list {
					if v == "" || len(v) > 2048 || seen[v] {
						return fmt.Errorf("invalid MCP visibility list")
					}
					seen[v] = true
				}
			}
		}
		for i := range t.KnowledgeSources {
			s := &t.KnowledgeSources[i]
			if !validID(s.ID) || sources[s.ID] || !extensionEndpoint(s.Endpoint) || !validRef(s.APIKeyEnv) || len(s.SourceIDs) == 0 || len(s.SourceIDs) > 128 {
				return fmt.Errorf("invalid knowledge source")
			}
			sources[s.ID] = true
			if s.TimeoutSeconds == 0 {
				s.TimeoutSeconds = 30
			}
			if s.TopK == 0 {
				s.TopK = 8
			}
			if s.TimeoutSeconds < 1 || s.TimeoutSeconds > 300 || s.TopK < 1 || s.TopK > 50 {
				return fmt.Errorf("invalid retrieval limits")
			}
			seen := map[string]bool{}
			for _, v := range s.SourceIDs {
				if v == "" || len(v) > 256 || seen[v] {
					return fmt.Errorf("invalid knowledge source IDs")
				}
				seen[v] = true
			}
		}
		for _, a := range t.Agents {
			for _, id := range a.MCPServerIDs {
				if !servers[id] {
					return fmt.Errorf("Agent references unknown MCP server")
				}
			}
			for _, id := range a.KnowledgeSourceIDs {
				if !sources[id] {
					return fmt.Errorf("Agent references unknown knowledge source")
				}
			}
		}
	}
	return nil
}
func selectMCP(all []core.MCPServer, ids []string) []core.MCPServer {
	out := []core.MCPServer{}
	for _, s := range all {
		if ids == nil || slices.Contains(ids, s.ID) {
			out = append(out, s)
		}
	}
	return out
}
func selectKnowledge(all []core.KnowledgeSource, ids []string) []core.KnowledgeSource {
	out := []core.KnowledgeSource{}
	for _, s := range all {
		if ids == nil || slices.Contains(ids, s.ID) {
			out = append(out, s)
		}
	}
	return out
}
