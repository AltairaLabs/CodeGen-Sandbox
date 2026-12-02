// Package main is the entry point for the codegen-sandbox MCP server.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/altairalabs/codegen-sandbox/internal/workspace"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address for the MCP server")
	apiAddr := flag.String("api-addr", "", "HTTP listen address for the human-facing API (empty = disabled)")
	metricsAddr := flag.String("metrics-addr", "", "HTTP listen address for the Prometheus /metrics endpoint (empty = disabled)")
	metricsToolRepetitionWindow := flag.Duration("metrics-tool-repetition-window", 10*time.Minute, "Time window over which agent-health repetition counts (tool,args) repeats")
	metricsToolRepetitionThreshold := flag.Int("metrics-tool-repetition-threshold", 3, "Minimum (tool,args) repeats within the window before agent-health emits a repetition burst")
	metricsErrorRateWindow := flag.Int("metrics-error-rate-window", 100, "Size of the rolling tool-outcome buffer feeding the agent-health tool_error_rate gauge")
	otlpEndpoint := flag.String("otlp-endpoint", os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"), "OTLP-HTTP exporter URL for OpenTelemetry tracing (e.g. http://otel-collector:4318). Empty disables tracing; defaults to $OTEL_EXPORTER_OTLP_ENDPOINT.")
	enableAPI := flag.Bool("enable-api", false, "mount /api/tree, /api/file, /api/events on -api-addr")
	enableExec := flag.Bool("enable-exec", false, "mount /api/exec (WebSocket PTY) on -api-addr")
	enablePortForward := flag.Bool("enable-port-forward", false, "mount /api/port-forward (WebSocket TCP tunnel to loopback) on -api-addr")
	enableSSH := flag.Bool("enable-ssh", false, "start embedded SSH server on 127.0.0.1 and mount /api/ssh-authorized-keys + /api/ssh-port on -api-addr")
	root := flag.String("workspace", "/workspace", "workspace root (absolute path) for single-workspace mode. Mutually exclusive with -workspaces.")
	workspaces := flag.String("workspaces", "", "multi-workspace mode: comma-separated list of workspace roots, each optionally prefixed with `name=`. e.g. \"primary=/ws1,extension=/ws2\" or \"/ws1,/ws2\" (names default to filepath.Base). Each tool that touches the filesystem grows an optional `workspace` arg the agent uses to pick one; omitting it in single-workspace mode uses the sole workspace, omitting it in multi-workspace mode returns an actionable error. Mutually exclusive with -workspace.")
	devMode := flag.Bool("dev-mode", false, "trust-no-headers dev fallback: inject a placeholder identity when forwarded headers are absent")
	secretsDir := flag.String("secrets-dir", "", "directory of one-file-per-secret mounts (e.g. k8s Secret volume). Empty disables the file source; CODEGEN_SANDBOX_SECRET_* env vars still work.")
	readonly := flag.Bool("readonly", false, "scoped-exploration mode: register only read tools (Read, Glob, Grep, search_code, find_definition / find_references, snapshot_list / snapshot_diff, last_test_failures, tests_covering, secret). Mutating tools (Write, Edit, Bash, run_*, snapshot_create / snapshot_restore, rename_symbol, AST edits, render_*) are not registered, and tools/list reflects this.")
	outputs := flag.String("outputs", workspace.DefaultOutboxDir, "outbox directory: top-level files written there are shared with the person (Omnia mounts one at /outputs). Used only when it exists; Read, Write, Edit and render_* then accept /outputs/<name> and their descriptions brief the agent to put anything for the person there. Empty disables it.")
	flag.Parse()

	// SIGINT for Ctrl-C; SIGTERM for docker stop and most orchestrators.
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := Run(ctx, Config{
		Addr:                        *addr,
		APIAddr:                     *apiAddr,
		MetricsAddr:                 *metricsAddr,
		MetricsToolRepetitionWindow: *metricsToolRepetitionWindow,
		MetricsToolRepetitionThresh: *metricsToolRepetitionThreshold,
		MetricsErrorRateWindow:      *metricsErrorRateWindow,
		WorkspaceRoot:               *root,
		WorkspacesSpec:              *workspaces,
		DevMode:                     *devMode,
		EnableAPI:                   *enableAPI,
		EnableExec:                  *enableExec,
		EnablePortForward:           *enablePortForward,
		EnableSSH:                   *enableSSH,
		SecretsDir:                  *secretsDir,
		OTLPEndpoint:                *otlpEndpoint,
		ReadOnly:                    *readonly,
		OutboxDir:                   *outputs,
	}); err != nil {
		log.Fatal(err)
	}
}
