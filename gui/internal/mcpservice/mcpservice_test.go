package mcpservice

import (
	"strings"
	"testing"
)

func TestStdioConfig(t *testing.T) {
	cfg := GenericStdioConfig(ClientConfigArgs{Root: `/demo/project`, Python: `/demo/project/.venv/bin/python`, Transport: "stdio"})
	if !strings.Contains(cfg, "/demo/project/core/mcp_server.py") {
		t.Fatalf("script path missing: %s", cfg)
	}
	if !strings.Contains(cfg, "AI_R_HOME") || !strings.Contains(cfg, "/demo/project") {
		t.Fatalf("env missing: %s", cfg)
	}
	if !strings.Contains(cfg, `"type": "stdio"`) {
		t.Fatalf("type missing: %s", cfg)
	}
}

func TestHTTPConfig(t *testing.T) {
	withToken := StreamableHTTPConfig(ClientConfigArgs{Root: "/r", Transport: "streamable-http", Port: 9000, Token: "abc"})
	if !strings.Contains(withToken, "http://127.0.0.1:9000/mcp") || !strings.Contains(withToken, "Bearer abc") {
		t.Fatalf("http config wrong: %s", withToken)
	}
	noToken := StreamableHTTPConfig(ClientConfigArgs{Root: "/r", Transport: "streamable-http", Port: 9000})
	if strings.Contains(noToken, "Authorization") {
		t.Fatalf("unexpected auth header: %s", noToken)
	}
}

func TestAgentPrompt(t *testing.T) {
	p := AgentPrompt(ClientConfigArgs{Root: "/r", Transport: "streamable-http", Port: 8765, Token: "t"})
	for _, want := range []string{"run_r", "list_tasks", "AGENTS.md", "streamable-http", "127.0.0.1:8765/mcp"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt missing %q", want)
		}
	}
	p2 := AgentPrompt(ClientConfigArgs{Root: "/r", Transport: "stdio"})
	if !strings.Contains(p2, "stdio") {
		t.Errorf("stdio prompt wrong")
	}
}
