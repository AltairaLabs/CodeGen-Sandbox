package tools

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/altairalabs/codegen-sandbox/internal/workspace"
)

// outboxGuidance is the sentence every file-producing tool's description
// carries when the sandbox has an outbox, so an agent learns the rule from
// the tool it is about to call, whichever client it runs under. It is plain
// prose: no provider-specific markup and no assumption about who renders the
// files. Empty when there is no outbox, so a sandbox without one describes
// its tools exactly as before.
func outboxGuidance(deps *Deps) string {
	dir := deps.Outbox.Dir()
	if dir == "" {
		return ""
	}
	return fmt.Sprintf(
		" Put anything the person should see (a chart, an image, a report, a document, a data file) "+
			"directly in %[1]s/, e.g. %[1]s/chart.png; each file there is shared with them. "+
			"Everything else, the workspace included, stays private. "+
			"Only top-level files in %[1]s/ are shared, not subdirectories or symlinks.",
		dir)
}

// OutboxBriefing is the MCP server instructions for a sandbox with an
// outbox at dir, or "" when dir is empty. The tool descriptions carry the
// same rule, because not every client passes server instructions to the
// model.
func OutboxBriefing(dir string) string {
	if dir == "" {
		return ""
	}
	return fmt.Sprintf(
		"Files for the person go in %[1]s/. Anything you write directly in %[1]s/ "+
			"(with Write, Bash, render_mermaid or render_dot) is shared with the person "+
			"you are working for after the tool call that wrote it: a chart, an image, "+
			"a rendered diagram, a report, a document, a data file. Everything else, "+
			"including the workspace, stays private to this sandbox, so do not copy "+
			"working files, intermediate output or secrets there.\n\n"+
			"Only top-level regular files in %[1]s/ are shared. Files in a subdirectory "+
			"and symlinks are skipped, so write %[1]s/<name>, never %[1]s/<dir>/<name>. "+
			"Give each file a descriptive name with the right extension. Writing the "+
			"same name again shares the new version.\n\n"+
			"To check an image or audio file you made, Read it: Read returns PNG, JPEG, "+
			"GIF and WebP images and WAV, MP3 and OGG audio as media, not text.",
		dir)
}

// stagingDir returns where to build a file bound for abs before it is
// renamed into place, and a cleanup to call afterwards. For a workspace
// path that is abs's own directory. For an outbox file it is a fresh hidden
// subdirectory of the outbox: on the same filesystem, so the rename is
// atomic, and never shared, because only top-level files are. It exists
// only for the duration of the write.
func stagingDir(deps *Deps, abs string) (string, func(), error) {
	if !deps.Outbox.Owns(abs) {
		return filepath.Dir(abs), func() {}, nil
	}
	dir, err := os.MkdirTemp(filepath.Dir(abs), ".staging-")
	if err != nil {
		return "", nil, fmt.Errorf("staging dir: %w", err)
	}
	return dir, func() { _ = os.RemoveAll(dir) }, nil
}

// resolveFilePath resolves a file tool's path argument. An absolute path
// the outbox owns resolves against the outbox, which admits only top-level
// files; any other path resolves against ws, exactly as before.
func resolveFilePath(ws *workspace.Workspace, deps *Deps, p string) (string, error) {
	if deps.Outbox.Owns(p) {
		abs, err := deps.Outbox.Resolve(p)
		if errors.Is(err, workspace.ErrOutboxSymlink) {
			deps.Metrics.PathViolation()
		}
		return abs, err
	}
	abs, err := ws.Resolve(p)
	if errors.Is(err, workspace.ErrOutsideWorkspace) {
		deps.Metrics.PathViolation()
	}
	return abs, err
}
