package gitinfo_test

import (
	"context"
	"embed"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/pgmig/gitinfo"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", out)
	return strings.TrimSpace(string(out))
}

func setupGit(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires git")
	}
	root := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.org")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.org")
	t.Setenv("GIT_COMMITTER_DATE", "2025-01-02T03:04:05+03:00")
	git(t, root, "init", "-q")
	return root
}

func TestParentRepository(t *testing.T) {
	root := setupGit(t)
	t.Chdir(root)
	for _, pkg := range []string{"pkg1", "group/pkg2"} {
		require.NoError(t, os.MkdirAll(filepath.Join("sql", pkg), 0755))
	}
	git(t, root, "commit", "--allow-empty", "-qm", "first")
	cfg := gitinfo.Config{Root: "sql"}
	info, err := cfg.Make(t.Context(), "pkg1")
	require.NoError(t, err)
	require.Equal(t, gitinfo.Info{
		Package:  "pkg1",
		Version:  git(t, root, "rev-parse", "--short", "HEAD"),
		Revision: git(t, root, "rev-parse", "HEAD"),
		Modified: time.Date(2025, 1, 2, 0, 4, 5, 0, time.UTC),
	}, info)

	git(t, root, "tag", "v1.2.3")
	git(t, root, "remote", "add", "origin", "https://user:fake@example.org/org/repo.git?token=fake#private")
	require.NoError(t, cfg.Generate(t.Context(), "group/pkg2"))
	saved, err := cfg.Read(os.DirFS("sql"), "group/pkg2")
	require.NoError(t, err)
	require.Equal(t, "group/pkg2", saved.Package)
	require.Equal(t, "https://example.org/org/repo.git", saved.Repository)
	require.Equal(t, "v1.2.3", saved.Version)
	require.Equal(t, info.Revision, saved.Revision)
	data, err := os.ReadFile("sql/group/pkg2/gitinfo.json")
	require.NoError(t, err)
	require.NotContains(t, string(data), "fake")
	require.NotContains(t, string(data), root)

	git(t, root, "commit", "--allow-empty", "-qm", "second")
	// ReadOrMake prefers the saved version, while Generate refreshes it.
	old, err := cfg.ReadOrMake(t.Context(), os.DirFS("sql"), "group/pkg2")
	require.NoError(t, err)
	require.Equal(t, saved, old)
	require.NoError(t, cfg.Generate(t.Context(), "group/pkg2"))
	updated, err := cfg.Read(os.DirFS("sql"), "group/pkg2")
	require.NoError(t, err)
	require.Equal(t, git(t, root, "describe", "--tags", "--always"), updated.Version)
	require.NotEqual(t, saved.Revision, updated.Revision)

	t.Chdir(filepath.Join(root, "sql"))
	var zero gitinfo.Config
	missing, err := zero.ReadOrMake(t.Context(), os.DirFS("."), "pkg1")
	require.NoError(t, err)
	require.Equal(t, updated.Revision, missing.Revision)
	require.NoFileExists(t, "pkg1/gitinfo.json")
}

func TestSubmodule(t *testing.T) {
	parent, child := setupGit(t), setupGit(t)
	git(t, parent, "commit", "--allow-empty", "-qm", "parent")
	git(t, parent, "tag", "v1.0")
	git(t, child, "commit", "--allow-empty", "-qm", "child")
	git(t, child, "tag", "v2.0")
	git(t, parent, "-c", "protocol.file.allow=always", "submodule", "add", "-q", child, "sql/pkg")
	cfg := gitinfo.Config{Root: filepath.Join(parent, "sql")}
	info, err := cfg.Make(t.Context(), "pkg")
	require.NoError(t, err)
	require.Equal(t, "v2.0", info.Version)
	require.Equal(t, git(t, child, "rev-parse", "HEAD"), info.Revision)
	require.Empty(t, info.Repository, "local clone paths must stay local")
	git(t, filepath.Join(cfg.Root, "pkg"), "remote", "set-url", "origin", "git@example.org:org/pkg.git")
	info, err = cfg.Make(t.Context(), "pkg")
	require.NoError(t, err)
	require.Equal(t, "git@example.org:org/pkg.git", info.Repository)
}

func TestMissingHead(t *testing.T) {
	root := setupGit(t)
	require.NoError(t, os.Mkdir(filepath.Join(root, "pkg"), 0755))
	cfg := gitinfo.Config{Root: root}
	require.Error(t, cfg.Generate(t.Context(), "pkg"))
	require.NoFileExists(t, filepath.Join(root, "pkg/gitinfo.json"))
}

func TestGitCancellation(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("requires /bin/sh for the blocking Git wrapper")
	}
	root := setupGit(t)
	git(t, root, "commit", "--allow-empty", "-qm", "initial")
	dir := filepath.Join(root, "pkg")
	require.NoError(t, os.Mkdir(dir, 0755))
	name := filepath.Join(dir, "gitinfo.json")
	const manual = `{"package":"pkg","version":"manual"}`
	require.NoError(t, os.WriteFile(name, []byte(manual), 0644))

	// Signal when the requested subcommand starts so cancellation cannot
	// race with process startup. exec keeps the sleeper in the same process.
	cfg := gitinfo.Config{Root: root, GitBin: filepath.Join(root, "git-wrapper")}
	const script = `#!/bin/sh
if [ "$3" = "$BLOCK_GIT_COMMAND" ]; then
    : > "$2/$3.started"
    exec sleep 30
fi
exec git "$@"
`
	require.NoError(t, os.WriteFile(cfg.GitBin, []byte(script), 0755))
	for _, command := range []string{"log", "config"} {
		t.Run(command, func(t *testing.T) {
			t.Setenv("BLOCK_GIT_COMMAND", command)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- cfg.Generate(ctx, "pkg") }()
			require.Eventually(t, func() bool {
				_, err := os.Stat(filepath.Join(dir, command+".started"))
				return err == nil
			}, 5*time.Second, 10*time.Millisecond)
			cancel()
			select {
			case err := <-done:
				require.ErrorIs(t, err, context.Canceled)
			case <-time.After(5 * time.Second):
				t.Fatal("Git command did not stop after cancellation")
			}
			data, err := os.ReadFile(name)
			require.NoError(t, err)
			require.Equal(t, manual, string(data))
		})
	}
}

func TestExpiredContext(t *testing.T) {
	ctx, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	cfg := gitinfo.Config{}
	_, err := cfg.ReadOrMake(ctx, fstest.MapFS{}, "pkg")
	require.ErrorIs(t, err, context.DeadlineExceeded)
	_, _, err = cfg.Preview(ctx, "pkg")
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestManualMetadata(t *testing.T) {
	root := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	require.NoError(t, os.Mkdir(filepath.Join(root, "pkg"), 0755))
	cfg := gitinfo.Config{Root: root, File: "meta.json"}
	name := filepath.Join(root, "pkg/meta.json")
	const manual = `{"package":"pkg","version":"local","extra":42}`
	for _, bin := range []string{"git", filepath.Join(root, "no-such-git")} {
		cfg.GitBin = bin
		_, err := cfg.Make(t.Context(), "pkg")
		require.Error(t, err)
		require.NoError(t, os.WriteFile(name, []byte(manual), 0644))
		require.NoError(t, cfg.Generate(t.Context(), "pkg"))
		data, err := os.ReadFile(name)
		require.NoError(t, err)
		require.Equal(t, manual, string(data))
		info, err := cfg.ReadOrMake(t.Context(), os.DirFS(root), "pkg")
		require.NoError(t, err)
		require.Equal(t, gitinfo.Info{Package: "pkg", Version: "local"}, info)

		require.NoError(t, os.WriteFile(name, []byte("{}"), 0644))
		require.ErrorContains(t, cfg.Generate(t.Context(), "pkg"), "expected package")
		require.NoError(t, os.Remove(name))
		require.ErrorIs(t, cfg.Generate(t.Context(), "pkg"), fs.ErrNotExist)
		_, err = cfg.ReadOrMake(t.Context(), os.DirFS(root), "pkg")
		require.Error(t, err)
		require.NoFileExists(t, name)
	}
}

func TestReadErrors(t *testing.T) {
	cfg := gitinfo.Config{Root: t.TempDir()}
	for _, data := range []string{
		"{", "null", "{}",
		`{"version":"v1"}`,
		`{"package":"other","version":"v1"}`,
		`{"package":"pkg","version":"  "}`,
		`{"package":"pkg","version":"v1","modified":"bad"}`,
	} {
		fsys := fstest.MapFS{"pkg/gitinfo.json": {Data: []byte(data)}}
		_, err := cfg.ReadOrMake(t.Context(), fsys, "pkg")
		require.ErrorContains(t, err, "pkg/gitinfo.json", data)
		require.NotErrorIs(t, err, fs.ErrNotExist)
	}
}

type deniedFS struct{}

func (deniedFS) Open(string) (fs.File, error) { return nil, fs.ErrPermission }

func TestReadOrMakePermissionError(t *testing.T) {
	cfg := gitinfo.Config{Root: t.TempDir()}
	_, err := cfg.ReadOrMake(t.Context(), deniedFS{}, "pkg")
	require.ErrorIs(t, err, fs.ErrPermission)
}

func TestReadRepository(t *testing.T) {
	for origin, want := range map[string]string{
		"https://token@example.org/pkg.git":         "https://example.org/pkg.git",
		"ssh://git:secret@example.org:2222/pkg.git": "ssh://git@example.org:2222/pkg.git",
		"git@example.org:team/pkg.git":              "git@example.org:team/pkg.git",
		"file:///private/pkg.git":                   "",
		"/private/pkg.git":                          "",
	} {
		data := `{"package":"pkg","version":"v1","repository":"` + origin + `"}`
		fsys := fstest.MapFS{"pkg/gitinfo.json": {Data: []byte(data)}}
		info, err := gitinfo.Config{}.Read(fsys, "pkg")
		require.NoError(t, err)
		require.Equal(t, want, info.Repository)
	}
}

func TestInvalidPaths(t *testing.T) {
	cfg := gitinfo.Config{Root: t.TempDir()}
	require.NoError(t, os.WriteFile(filepath.Join(cfg.Root, "file"), nil, 0644))
	for _, pkg := range []string{"", ".", "..", "../pkg", "/pkg", "a//b", `a\b`, "file", "missing"} {
		require.Error(t, cfg.Generate(t.Context(), pkg), pkg)
	}
	for _, name := range []string{".", "..", "../file", "/file", `a\b`} {
		cfg.File = name
		_, err := cfg.Read(fstest.MapFS{}, "pkg")
		require.ErrorContains(t, err, "filename")
	}
}

func TestFailedReplacement(t *testing.T) {
	root := setupGit(t)
	git(t, root, "commit", "--allow-empty", "-qm", "test")
	dir := filepath.Join(root, "pkg")
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "gitinfo.json"), 0755))
	cfg := gitinfo.Config{Root: root}
	require.Error(t, cfg.Generate(t.Context(), "pkg"))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.True(t, entries[0].IsDir())
}

//go:embed testdata/sql
var resources embed.FS

func TestEmbedded(t *testing.T) {
	fsys, err := fs.Sub(resources, "testdata/sql")
	require.NoError(t, err)
	cfg := gitinfo.Config{Root: "not-on-disk", GitBin: "not-installed"}
	info, err := cfg.ReadOrMake(t.Context(), fsys, "pkg1")
	require.NoError(t, err)
	require.Equal(t, gitinfo.Info{Package: "pkg1", Version: "v1.0"}, info)
}
