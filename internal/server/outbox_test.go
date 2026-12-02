package server_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/altairalabs/codegen-sandbox/internal/server"
	"github.com/altairalabs/codegen-sandbox/internal/workspace"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// initializeInstructions sends an MCP initialize to srv and returns the
// instructions it answers with.
func initializeInstructions(t *testing.T, srv *server.Server) string {
	t.Helper()
	raw := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"test","version":"0"}}}`)
	resp := srv.MCP().HandleMessage(context.Background(), raw)
	body, err := json.Marshal(resp)
	require.NoError(t, err)
	var decoded struct {
		Result struct {
			Instructions string `json:"instructions"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(body, &decoded), "body: %s", body)
	return decoded.Result.Instructions
}

func newServer(t *testing.T, cfg server.Config) *server.Server {
	t.Helper()
	ws, err := workspace.New(t.TempDir())
	require.NoError(t, err)
	srv, err := server.NewWithConfig(ws, nil, cfg)
	require.NoError(t, err)
	return srv
}

func TestServer_OutboxBriefsTheAgent(t *testing.T) {
	outbox := t.TempDir()
	srv := newServer(t, server.Config{OutboxDir: outbox})

	instructions := initializeInstructions(t, srv)
	assert.Contains(t, instructions, "Files for the person go in "+outbox+"/")
	assert.Contains(t, instructions, "stays private")

	for _, name := range []string{"Write", "Bash", "render_mermaid", "render_dot"} {
		tool := srv.MCP().GetTool(name)
		require.NotNil(t, tool, name)
		assert.Contains(t, tool.Tool.Description, "directly in "+outbox+"/", "%s must carry the outbox rule", name)
	}
	assert.Contains(t, srv.MCP().GetTool("Read").Tool.Description, "Also reads the files in "+outbox+"/")
	assert.NotContains(t, srv.MCP().GetTool("render_mermaid").Tool.InputSchema.Required, "output_path",
		"with an outbox, render output defaults into it")
}

func TestServer_NoOutboxNoBriefing(t *testing.T) {
	for name, cfg := range map[string]server.Config{
		"unset":             {},
		"missing directory": {OutboxDir: filepath.Join(t.TempDir(), "absent")},
		"read-only sandbox": {OutboxDir: t.TempDir(), ReadOnly: true},
	} {
		t.Run(name, func(t *testing.T) {
			srv := newServer(t, cfg)
			assert.Empty(t, initializeInstructions(t, srv))
			assert.NotContains(t, srv.MCP().GetTool("Read").Tool.Description, "shared with the person")
			if w := srv.MCP().GetTool("Write"); w != nil {
				assert.NotContains(t, w.Tool.Description, "shared with them")
			}
			if r := srv.MCP().GetTool("render_dot"); r != nil {
				assert.Contains(t, r.Tool.InputSchema.Required, "output_path")
			}
		})
	}
}
