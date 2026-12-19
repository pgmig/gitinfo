package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/pgmig/gitinfo"
)

func setupCLI(t *testing.T) string {
	t.Helper()
	for _, key := range []string{"CONFIG_GEN", "CONFIG_DUMP", "DEST", "DEBUG", "FORMAT"} {
		t.Setenv(key, "")
	}
	old := slog.Default()
	t.Cleanup(func() { slog.SetDefault(old) })
	return t.TempDir()
}

func TestCLIVersion(t *testing.T) {
	release := &debug.BuildInfo{Main: debug.Module{Version: "v0.13.0"}}
	require.Equal(t, "custom", cliVersion("custom", release))
	require.Equal(t, "v0.13.0", cliVersion("", release))
	require.Equal(t, "0.0-dev", cliVersion("", nil))
	require.Equal(t, "0.0-dev", cliVersion("", &debug.BuildInfo{}))
	require.Equal(t, "0.0-dev", cliVersion("", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}))
}

func TestEmptyArgsIgnoreProcessFlags(t *testing.T) {
	setupCLI(t)
	original := os.Args
	t.Cleanup(func() { os.Args = original })
	os.Args = []string{"gitinfo", "--version"}

	var out bytes.Buffer
	require.EqualError(t, run(t.Context(), []string{}, &out), "specify packages or --all")
	require.Empty(t, out.String())
}

func TestRunExitCodes(t *testing.T) {
	args := os.Args
	t.Cleanup(func() { os.Args = args })
	root := setupCLI(t)
	t.Chdir(root)
	require.NoError(t, os.WriteFile("file", nil, 0644))
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{}, 1},
		{[]string{"-h"}, 3},
		{[]string{"--version"}, 0},
		{[]string{"-0"}, 2},
		{[]string{"--root=."}, 1},
		{[]string{"--all"}, 1},
		{[]string{"--all", "pkg"}, 1},
		{[]string{"--root=missing", "--all"}, 1},
		{[]string{"file"}, 1},
		{[]string{"--file=.", "pkg"}, 1},
		{[]string{"--stdout", "../pkg"}, 1},
	} {
		os.Args = append([]string{"gitinfo"}, tc.args...)
		var codes []int
		Run(t.Context(), func(code int) { codes = append(codes, code) })
		require.Equal(t, []int{tc.code}, codes, tc.args)
	}
}

func TestRunCanceled(t *testing.T) {
	root := setupCLI(t)
	require.NoError(t, os.Mkdir(filepath.Join(root, "pkg"), 0755))
	name := filepath.Join(root, "pkg", "gitinfo.json")
	require.NoError(t, os.WriteFile(name, []byte(`{"package":"pkg","version":"manual"}`), 0644))
	args := os.Args
	t.Cleanup(func() { os.Args = args })
	os.Args = []string{"gitinfo", "--root", root, "--gitbin", filepath.Join(root, "missing-git"), "pkg"}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	code := -1
	Run(ctx, func(c int) { code = c })
	require.Equal(t, 1, code)

	var out bytes.Buffer
	require.ErrorIs(t, run(ctx, append(os.Args[1:], "--stdout"), &out), context.Canceled)
	require.Empty(t, out.String())
}

func TestLogOpenError(t *testing.T) {
	root := setupCLI(t)
	dest := filepath.Join(root, "missing", "gitinfo.log")
	err := run(t.Context(), []string{"--dest", dest, "pkg"}, io.Discard)
	var pathErr *os.PathError
	require.ErrorAs(t, err, &pathErr)
	require.Equal(t, dest, pathErr.Path)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestLogDestination(t *testing.T) {
	root := setupCLI(t)
	dest := filepath.Join(root, "gitinfo.log")
	args := []string{"--dest", dest, "--stdout", "--gitbin", filepath.Join(root, "missing-git"), "--root", "../../testdata/sql", "pkg1"}
	require.NoError(t, run(t.Context(), args, io.Discard))
	before, err := os.ReadFile(dest)
	require.NoError(t, err)
	require.Contains(t, string(before), "Using existing package metadata")

	slog.Info("after run")
	after, err := os.ReadFile(dest)
	require.NoError(t, err)
	require.Equal(t, before, after, "the CLI must release its log destination before returning")
}

func TestStdoutWriteError(t *testing.T) {
	root := setupCLI(t)
	reader, writer := io.Pipe()
	require.NoError(t, reader.Close())
	args := []string{"--stdout", "--gitbin", filepath.Join(root, "missing-git"), "--root", "../../testdata/sql", "pkg1"}
	require.ErrorIs(t, run(t.Context(), args, writer), io.ErrClosedPipe)
	require.NoError(t, writer.Close())
}

func TestAll(t *testing.T) {
	root := setupCLI(t)
	t.Setenv("GIT_CEILING_DIRECTORIES", root)
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires git")
	}
	for _, dir := range []string{"manual", "live", ".git", ".hidden"} {
		require.NoError(t, os.Mkdir(filepath.Join(root, dir), 0755))
	}
	require.NoError(t, os.WriteFile(filepath.Join(root, "other.txt"), nil, 0644))
	const manual = `{"package":"manual","version":"v1"}`
	name := filepath.Join(root, "manual/gitinfo.json")
	require.NoError(t, os.WriteFile(name, []byte(manual), 0644))
	live := filepath.Join(root, "live")
	for _, args := range [][]string{
		{"init", "-q"},
		{"-c", "user.name=test", "-c", "user.email=test@example.org", "commit", "--allow-empty", "-qm", "init"},
		{"tag", "v2"},
	} {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = live
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s", out)
	}
	var buf bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"--root", root, "--all", "--stdout"}, &buf))
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.Len(t, lines, 2)
	var info gitinfo.Info
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &info))
	require.Equal(t, "live", info.Package)
	require.Equal(t, "v2", info.Version)
	require.JSONEq(t, manual, lines[1])
	require.NoFileExists(t, filepath.Join(live, "gitinfo.json"))

	buf.Reset()
	require.NoError(t, run(t.Context(), []string{"--root", root, "--all"}, &buf))
	require.Empty(t, buf.String())
	saved, err := os.ReadFile(filepath.Join(live, "gitinfo.json"))
	require.NoError(t, err)
	require.JSONEq(t, lines[0], string(saved))
	kept, err := os.ReadFile(name)
	require.NoError(t, err)
	require.Equal(t, manual, string(kept))
}

func TestExplicitPackages(t *testing.T) {
	root := setupCLI(t)
	for _, pkg := range []string{"a", "b"} {
		dir := filepath.Join(root, pkg)
		require.NoError(t, os.Mkdir(dir, 0755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"package":"`+pkg+`","version":"v1"}`), 0644))
	}
	var buf bytes.Buffer
	args := []string{"--gitbin=missing-git", "--stdout", "--file=meta.json", "--root", root, "b", "a"}
	require.NoError(t, run(t.Context(), args, &buf))
	require.Equal(t, "{\"package\":\"b\",\"version\":\"v1\"}\n{\"package\":\"a\",\"version\":\"v1\"}\n", buf.String())
}
