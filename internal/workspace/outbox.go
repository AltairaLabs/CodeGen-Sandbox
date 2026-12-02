package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultOutboxDir is where an orchestrator mounts the sandbox's outbox.
// Omnia mounts an emptyDir here on every pod-backed sandbox, and a sidecar
// uploads what lands in it so the person can see it.
const DefaultOutboxDir = "/outputs"

// ErrNotOutboxFile is returned for an outbox path that names anything other
// than a top-level file in the outbox. Only top-level regular files are
// shared, so a subdirectory or a symlink would be silently left behind; the
// tools refuse it instead.
var ErrNotOutboxFile = errors.New("only top-level files directly in the outbox are shared")

// ErrOutboxSymlink is the ErrNotOutboxFile for a symlink in the outbox,
// which may point anywhere, so callers count it as a path violation.
var ErrOutboxSymlink = fmt.Errorf("%w: a symlink is never shared", ErrNotOutboxFile)

// Outbox is the directory whose top-level files are shared with the person
// the agent works for. It lives outside the workspace, so it is a second,
// narrower containment root: a path the outbox owns resolves only to a file
// directly inside it.
type Outbox struct {
	dir  string // as configured, cleaned (what the agent is told)
	root string // canonical, symlinks resolved
}

// OpenOutbox returns the outbox at dir, or nil when there is none: dir is
// empty, relative, missing or not a directory. A nil *Outbox is valid and
// owns nothing, so a sandbox without an outbox behaves exactly as before.
func OpenOutbox(dir string) *Outbox {
	if dir == "" || !filepath.IsAbs(dir) {
		return nil
	}
	dir = filepath.Clean(dir)
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil
	}
	return &Outbox{dir: dir, root: root}
}

// Dir returns the outbox directory as configured, or "" for a nil outbox.
func (o *Outbox) Dir() string {
	if o == nil {
		return ""
	}
	return o.dir
}

// Owns reports whether p is an absolute path at or under the outbox, before
// symlinks are resolved. A tool resolves an owned path with Resolve, and any
// other path against the workspace.
func (o *Outbox) Owns(p string) bool {
	if o == nil || !filepath.IsAbs(p) {
		return false
	}
	p = filepath.Clean(p)
	return within(o.dir, p) || within(o.root, p)
}

// Resolve returns the canonical path of the outbox file p names. It refuses
// the outbox itself, anything in a subdirectory, and a symlink, wherever it
// points: none of those would be shared.
func (o *Outbox) Resolve(p string) (string, error) {
	if o == nil {
		return "", ErrNotOutboxFile
	}
	p = filepath.Clean(p)
	if info, err := os.Lstat(p); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("%w: %s", ErrOutboxSymlink, p)
	}
	resolved, err := evalSymlinksAllowMissing(p)
	if err != nil {
		return "", fmt.Errorf("resolve path: %w", err)
	}
	if resolved == o.root || filepath.Dir(resolved) != o.root {
		return "", fmt.Errorf("%w: write %s/<name>, not %s", ErrNotOutboxFile, o.dir, p)
	}
	return resolved, nil
}

// within reports whether p is dir or lies under it. Both are clean and
// absolute.
func within(dir, p string) bool {
	return p == dir || strings.HasPrefix(p, dir+string(filepath.Separator))
}
