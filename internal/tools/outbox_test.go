package tools_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altairalabs/codegen-sandbox/internal/tools"
	"github.com/altairalabs/codegen-sandbox/internal/workspace"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newOutboxDeps returns deps for a workspace plus an outbox, and the
// outbox's directory.
func newOutboxDeps(t *testing.T) (*tools.Deps, string) {
	t.Helper()
	deps, _ := newTestDeps(t)
	dir := t.TempDir()
	deps.Outbox = workspace.OpenOutbox(dir)
	require.NotNil(t, deps.Outbox)
	return deps, dir
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func TestWrite_ToTheOutbox(t *testing.T) {
	deps, dir := newOutboxDeps(t)
	res := callWrite(t, deps, map[string]any{"file_path": filepath.Join(dir, "report.md"), "content": "# hi"})
	require.False(t, res.IsError, textOf(t, res))

	got, err := os.ReadFile(filepath.Join(dir, "report.md")) //nolint:gosec // test path
	require.NoError(t, err)
	assert.Equal(t, "# hi", string(got))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 1, "the atomic write leaves no temp file behind in the outbox")
}

func TestWrite_RefusesWhatTheOutboxWouldNotShare(t *testing.T) {
	deps, dir := newOutboxDeps(t)
	res := callWrite(t, deps, map[string]any{"file_path": filepath.Join(dir, "charts", "a.png"), "content": "x"})
	require.True(t, res.IsError)
	assert.Contains(t, textOf(t, res), "only top-level files")
	_, err := os.Stat(filepath.Join(dir, "charts"))
	assert.True(t, os.IsNotExist(err), "no subdirectory is created")
}

func TestWrite_RelativePathsStayInTheWorkspace(t *testing.T) {
	deps, dir := newOutboxDeps(t)
	res := callWrite(t, deps, map[string]any{"file_path": "outputs/notes.txt", "content": "x"})
	require.False(t, res.IsError, textOf(t, res))
	_, err := os.Stat(filepath.Join(deps.Workspace.Root(), "outputs", "notes.txt"))
	require.NoError(t, err)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestWrite_NoOutboxKeepsContainment(t *testing.T) {
	deps, _ := newTestDeps(t)
	res := callWrite(t, deps, map[string]any{"file_path": filepath.Join(t.TempDir(), "x.txt"), "content": "x"})
	require.True(t, res.IsError)
	assert.Contains(t, textOf(t, res), "outside workspace")
}

func TestRead_FromTheOutbox(t *testing.T) {
	deps, dir := newOutboxDeps(t)
	p := filepath.Join(dir, "summary.txt")
	require.NoError(t, os.WriteFile(p, []byte("done\n"), 0o600))

	res := callRead(t, deps, map[string]any{"file_path": p})
	require.False(t, res.IsError, textOf(t, res))
	assert.Contains(t, textOf(t, res), "1\tdone")
}

func TestRead_ImageComesBackAsMedia(t *testing.T) {
	deps, dir := newOutboxDeps(t)
	data := pngBytes(t)
	p := filepath.Join(dir, "chart.png")
	require.NoError(t, os.WriteFile(p, data, 0o600))

	res := callRead(t, deps, map[string]any{"file_path": p})
	require.False(t, res.IsError, textOf(t, res))
	require.Len(t, res.Content, 1)
	img, ok := res.Content[0].(mcp.ImageContent)
	require.True(t, ok, "got %T", res.Content[0])
	assert.Equal(t, "image/png", img.MIMEType)
	assert.Equal(t, base64.StdEncoding.EncodeToString(data), img.Data)
	assert.True(t, deps.Tracker.HasBeenRead(p), "a Read image can then be overwritten")
}

func TestRead_WorkspaceImageComesBackAsMediaToo(t *testing.T) {
	deps, root := newTestDeps(t)
	p := filepath.Join(root, "logo.png")
	require.NoError(t, os.WriteFile(p, pngBytes(t), 0o600))

	res := callRead(t, deps, map[string]any{"file_path": "logo.png"})
	require.False(t, res.IsError, textOf(t, res))
	_, ok := res.Content[0].(mcp.ImageContent)
	assert.True(t, ok, "got %T", res.Content[0])
}

func TestRead_AudioComesBackAsMedia(t *testing.T) {
	deps, dir := newOutboxDeps(t)
	wav := append([]byte("RIFF\x24\x00\x00\x00WAVEfmt "), make([]byte, 32)...)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "clip.wav"), wav, 0o600))
	// An MP3 with no ID3 tag sniffs as octet-stream: the extension decides.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "clip.mp3"), []byte{0xff, 0xfb, 0x90, 0x00, 0x01}, 0o600))

	for name, mime := range map[string]string{"clip.wav": "audio/wav", "clip.mp3": "audio/mpeg"} {
		t.Run(name, func(t *testing.T) {
			res := callRead(t, deps, map[string]any{"file_path": filepath.Join(dir, name)})
			require.False(t, res.IsError, textOf(t, res))
			audio, ok := res.Content[0].(mcp.AudioContent)
			require.True(t, ok, "got %T", res.Content[0])
			assert.Equal(t, mime, audio.MIMEType)
		})
	}
}

func TestRead_TextNamedLikeMediaStaysText(t *testing.T) {
	deps, root := newTestDeps(t)
	require.NoError(t, os.WriteFile(filepath.Join(root, "notes.mp3"), []byte("not audio\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "icon.svg"), []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"/>\n"), 0o600))

	for _, name := range []string{"notes.mp3", "icon.svg"} {
		res := callRead(t, deps, map[string]any{"file_path": name})
		require.False(t, res.IsError, textOf(t, res))
		assert.Contains(t, textOf(t, res), "1\t", name)
	}
}

func TestRead_MediaOverTheCapIsRefused(t *testing.T) {
	deps, dir := newOutboxDeps(t)
	big := append(pngBytes(t), make([]byte, 5*1024*1024)...)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "huge.png"), big, 0o600))

	res := callRead(t, deps, map[string]any{"file_path": filepath.Join(dir, "huge.png")})
	require.True(t, res.IsError)
	assert.Contains(t, textOf(t, res), "make a smaller version")
}

func TestRender_DefaultsIntoTheOutbox(t *testing.T) {
	deps, dir := newOutboxDeps(t)
	fakeBinaryOnPath(t, "mmdc", `#!/bin/sh
set -e
in=""
out=""
while [ $# -gt 0 ]; do
  case "$1" in -i) in="$2"; shift 2 ;; -o) out="$2"; shift 2 ;; *) shift ;; esac
done
cp "$in" "$out"
`)
	res := callRender(t, deps, "render_mermaid", map[string]any{"source": "graph LR\nA-->B"})
	require.False(t, res.IsError, textOf(t, res))

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "only the diagram lands in the outbox, not mmdc's temp source")
	name := entries[0].Name()
	assert.True(t, strings.HasPrefix(name, "diagram-") && strings.HasSuffix(name, ".png"), name)
	assert.Contains(t, textOf(t, res), filepath.Join(dir, name))
	assert.Contains(t, textOf(t, res), "(png)")

	ws, err := os.ReadDir(deps.Workspace.Root())
	require.NoError(t, err)
	assert.Empty(t, ws, "the temp source is cleaned up")
}

func TestRender_ExplicitOutboxPathAndRefusals(t *testing.T) {
	deps, dir := newOutboxDeps(t)
	fakeBinaryOnPath(t, "dot", `#!/bin/sh
set -e
out=""
while [ $# -gt 0 ]; do
  case "$1" in -o) out="$2"; shift 2 ;; *) shift ;; esac
done
cat > "$out"
`)
	res := callRender(t, deps, "render_dot", map[string]any{"source": "digraph G {}", "output_path": filepath.Join(dir, "deps.svg")})
	require.False(t, res.IsError, textOf(t, res))
	_, err := os.Stat(filepath.Join(dir, "deps.svg"))
	require.NoError(t, err)

	res = callRender(t, deps, "render_dot", map[string]any{"source": "digraph G {}", "output_path": filepath.Join(dir, "sub", "deps.svg")})
	require.True(t, res.IsError)
	assert.Contains(t, textOf(t, res), "only top-level files")
}

func TestEdit_AFileInTheOutbox(t *testing.T) {
	deps, dir := newOutboxDeps(t)
	p := filepath.Join(dir, "report.md")
	require.NoError(t, os.WriteFile(p, []byte("draft\n"), 0o600))

	res := callEdit(t, deps, map[string]any{"file_path": p, "old_string": "draft", "new_string": "final"})
	require.True(t, res.IsError, "an unread file still needs a Read first")

	_ = callRead(t, deps, map[string]any{"file_path": p})
	res = callEdit(t, deps, map[string]any{"file_path": p, "old_string": "draft", "new_string": "final"})
	require.False(t, res.IsError, textOf(t, res))
	assert.Equal(t, "replaced 1 occurrence(s) in "+p, textOf(t, res), "no workspace lint feedback for an outbox file")
	got, err := os.ReadFile(p) //nolint:gosec // test path
	require.NoError(t, err)
	assert.Equal(t, "final\n", string(got))
}

func TestOutboxBriefing_EmptyWithoutAnOutbox(t *testing.T) {
	assert.Empty(t, tools.OutboxBriefing(""))
	assert.Contains(t, tools.OutboxBriefing("/outputs"), "write /outputs/<name>, never /outputs/<dir>/<name>")
}

func TestRender_FailureInTheOutboxKeepsTheSharedVersion(t *testing.T) {
	deps, dir := newOutboxDeps(t)
	shared := filepath.Join(dir, "arch.png")
	require.NoError(t, os.WriteFile(shared, []byte("v1"), 0o600))
	// A renderer that writes part of its output, then fails.
	fakeBinaryOnPath(t, "dot", `#!/bin/sh
out=""
while [ $# -gt 0 ]; do
  case "$1" in -o) out="$2"; shift 2 ;; *) shift ;; esac
done
cat >/dev/null
printf partial > "$out"
exit 1
`)
	res := callRender(t, deps, "render_dot", map[string]any{"source": "digraph G {", "output_path": shared})
	require.True(t, res.IsError)

	got, err := os.ReadFile(shared) //nolint:gosec // test path
	require.NoError(t, err)
	assert.Equal(t, "v1", string(got), "the version the person has survives a failed render")
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 1, "no partial output or staging directory is left in the outbox")
}

func TestEdit_InTheOutboxLeavesNoTempFile(t *testing.T) {
	deps, dir := newOutboxDeps(t)
	p := filepath.Join(dir, "notes.md")
	require.NoError(t, os.WriteFile(p, []byte("a\n"), 0o600))
	_ = callRead(t, deps, map[string]any{"file_path": p})
	res := callEdit(t, deps, map[string]any{"file_path": p, "old_string": "a", "new_string": "b"})
	require.False(t, res.IsError, textOf(t, res))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}
