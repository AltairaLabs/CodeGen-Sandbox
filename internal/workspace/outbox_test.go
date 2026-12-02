package workspace_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/altairalabs/codegen-sandbox/internal/workspace"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenOutbox_AbsentDirIsNil(t *testing.T) {
	assert.Nil(t, workspace.OpenOutbox(""))
	assert.Nil(t, workspace.OpenOutbox(filepath.Join(t.TempDir(), "missing")))
	assert.Nil(t, workspace.OpenOutbox("relative/outputs"))

	f := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(f, nil, 0o600))
	assert.Nil(t, workspace.OpenOutbox(f), "a regular file is not an outbox")
}

func TestOutbox_NilIsSafe(t *testing.T) {
	var o *workspace.Outbox
	assert.Empty(t, o.Dir())
	assert.False(t, o.Owns("/outputs/a.png"))
}

func TestOutbox_OwnsAbsolutePathsUnderTheDir(t *testing.T) {
	dir := t.TempDir()
	o := workspace.OpenOutbox(dir)
	require.NotNil(t, o)
	assert.Equal(t, dir, o.Dir())

	assert.True(t, o.Owns(filepath.Join(dir, "chart.png")))
	assert.True(t, o.Owns(filepath.Join(dir, "sub", "chart.png")), "owned, so Resolve can explain the refusal")
	assert.True(t, o.Owns(dir))
	assert.False(t, o.Owns("chart.png"), "relative paths belong to the workspace")
	assert.False(t, o.Owns(dir+"-other/chart.png"))
	assert.False(t, o.Owns(filepath.Join(dir, "..", "x")))
}

func TestOutbox_ResolveTopLevelFile(t *testing.T) {
	dir := t.TempDir()
	o := workspace.OpenOutbox(dir)
	require.NotNil(t, o)

	got, err := o.Resolve(filepath.Join(dir, "report.html"))
	require.NoError(t, err)
	canonical, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(canonical, "report.html"), got)
}

func TestOutbox_ResolveRefusesWhatIsNeverShared(t *testing.T) {
	dir := t.TempDir()
	o := workspace.OpenOutbox(dir)
	require.NotNil(t, o)

	outside := filepath.Join(t.TempDir(), "secret.txt")
	require.NoError(t, os.WriteFile(outside, []byte("x"), 0o600))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "link.txt")))

	for name, p := range map[string]string{
		"the dir itself":      dir,
		"a subdirectory file": filepath.Join(dir, "charts", "a.png"),
		"a symlink out of it": filepath.Join(dir, "link.txt"),
		"a dotdot escape":     dir + "/../escape.txt",
		"a path outside it":   outside,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := o.Resolve(p)
			require.Error(t, err)
			assert.True(t, errors.Is(err, workspace.ErrNotOutboxFile), "got %v", err)
		})
	}
}
