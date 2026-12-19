package gitinfo

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var errNoHead = errors.New("cannot read Git HEAD")

// Make returns metadata for the nearest repository containing Root/pkg.
// Git discovers parent repositories, worktrees and submodules itself.
func (c Config) Make(ctx context.Context, pkg string) (Info, error) {
	if err := ctx.Err(); err != nil {
		return Info{}, err
	}
	if err := validatePackage(pkg); err != nil {
		return Info{}, err
	}
	dir := filepath.Join(c.Root, filepath.FromSlash(pkg))
	stat, err := os.Stat(dir)
	if err != nil {
		return Info{}, err
	}
	if !stat.IsDir() {
		return Info{}, fmt.Errorf("%s is not a directory", dir)
	}
	git := func(args ...string) (string, error) {
		out, err := exec.CommandContext(ctx, cmp.Or(c.GitBin, "git"), append([]string{"-C", dir}, args...)...).Output()
		return strings.TrimSuffix(string(out), "\n"), err
	}

	// Read all commit fields from one snapshot. Without a reachable tag
	// %(describe) is empty and %h supplies the abbreviated revision.
	const format = "--format=%H%x00%h%x00%ct%x00%(describe:tags=true)"
	head, err := git("log", "-1", "--no-show-signature", format, "HEAD")
	// A killed command can return an ExitError. Cancellation must not
	// trigger the fallback to a saved file.
	if ctxErr := ctx.Err(); ctxErr != nil {
		return Info{}, ctxErr
	}
	if err != nil {
		return Info{}, fmt.Errorf("%s: %w: %w", dir, errNoHead, err)
	}
	fields := strings.Split(head, "\x00")
	if len(fields) != 4 || fields[0] == "" || fields[1] == "" || strings.HasPrefix(fields[3], "%(describe") {
		return Info{}, fmt.Errorf("%s: unexpected git log format", dir)
	}
	seconds, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil {
		return Info{}, fmt.Errorf("%s: Git commit time: %w", dir, err)
	}
	origin, err := git("config", "--get", "remote.origin.url")
	if ctxErr := ctx.Err(); ctxErr != nil {
		return Info{}, ctxErr
	}
	if err != nil {
		// git config --get exits with 1 for an unset key.
		exit, ok := errors.AsType[*exec.ExitError](err)
		if !ok || exit.ExitCode() != 1 {
			return Info{}, fmt.Errorf("%s: read Git origin: %w", dir, err)
		}
		origin = ""
	}
	return Info{
		Package:    pkg,
		Version:    cmp.Or(fields[3], fields[1]),
		Repository: repositoryURL(origin),
		Revision:   fields[0],
		Modified:   time.Unix(seconds, 0).UTC(),
	}, nil
}

// Keep network URLs and scp-style remotes. Local paths belong to the build host.
func repositoryURL(origin string) string {
	if !strings.Contains(origin, "://") {
		host, _, ok := strings.Cut(origin, ":")
		if !ok || len(host) <= 1 || strings.ContainsAny(host, `/\`) {
			return ""
		}
		return origin
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.Scheme == "file" {
		return ""
	}
	if u.Scheme == "ssh" && u.User != nil {
		u.User = url.User(u.User.Username())
	} else {
		u.User = nil
	}
	u.RawQuery, u.Fragment, u.ForceQuery = "", "", false
	return u.String()
}
