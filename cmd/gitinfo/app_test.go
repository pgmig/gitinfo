package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LeKovr/go-kit/config"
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

func TestRunErrors(t *testing.T) {
	root := setupCLI(t)
	t.Chdir(root)
	require.NoError(t, os.WriteFile("file", nil, 0644))
	for _, tc := range []struct {
		args []string
		code int
	}{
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
		code := -1
		config.Close(run(tc.args, io.Discard), func(c int) { code = c })
		require.Equal(t, tc.code, code, tc.args)
	}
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
		cmd := exec.Command("git", args...)
		cmd.Dir = live
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s", out)
	}
	var buf bytes.Buffer
	require.NoError(t, run([]string{"--root", root, "--all", "--stdout"}, &buf))
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.Len(t, lines, 2)
	var info gitinfo.Info
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &info))
	require.Equal(t, "live", info.Package)
	require.Equal(t, "v2", info.Version)
	require.JSONEq(t, manual, lines[1])
	require.NoFileExists(t, filepath.Join(live, "gitinfo.json"))

	buf.Reset()
	require.NoError(t, run([]string{"--root", root, "--all"}, &buf))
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
	require.NoError(t, run(args, &buf))
	require.Equal(t, "{\"package\":\"b\",\"version\":\"v1\"}\n{\"package\":\"a\",\"version\":\"v1\"}\n", buf.String())
}
