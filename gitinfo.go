// Package gitinfo identifies a package of files by its relative path and
// version. Generated metadata can travel with the package in an embedded FS.
package gitinfo

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Info describes a package. Package and Version are required.
type Info struct {
	Package    string    `json:"package"`
	Version    string    `json:"version"`
	Repository string    `json:"repository,omitempty"`
	Revision   string    `json:"revision,omitempty"`
	Modified   time.Time `json:"modified,omitzero"`
}

// Config locates packages on disk. Its zero value uses the working directory,
// gitinfo.json and the git executable on PATH.
type Config struct {
	Root   string `long:"root" default:"." description:"Directory containing packages"`
	File   string `long:"file" default:"gitinfo.json" description:"Metadata filename within each package"`
	GitBin string `long:"gitbin" default:"git" description:"Git executable"`
}

func validatePackage(pkg string) error {
	if !fs.ValidPath(pkg) || pkg == "." || strings.Contains(pkg, `\`) || !filepath.IsLocal(pkg) {
		return fmt.Errorf("invalid package path %q", pkg)
	}
	return nil
}

func (c Config) filename(pkg string) (string, error) {
	if err := validatePackage(pkg); err != nil {
		return "", err
	}
	file := cmp.Or(c.File, "gitinfo.json")
	if !filepath.IsLocal(file) || file == "." || strings.ContainsAny(file, `/\`) {
		return "", fmt.Errorf("invalid metadata filename %q", file)
	}
	return path.Join(pkg, file), nil
}

// Read reads and validates pkg's metadata. Paths are relative to fsys,
// independent of Root. Use fs.Sub to select a directory inside an embed.FS.
func (c Config) Read(fsys fs.FS, pkg string) (Info, error) {
	name, err := c.filename(pkg)
	if err != nil {
		return Info{}, err
	}
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return Info{}, fmt.Errorf("read %s: %w", name, err)
	}
	var info Info
	if err := json.Unmarshal(data, &info); err != nil {
		return Info{}, fmt.Errorf("parse %s: %w", name, err)
	}
	if info.Package != pkg {
		return Info{}, fmt.Errorf("%s: expected package %q, got %q", name, pkg, info.Package)
	}
	if strings.TrimSpace(info.Version) == "" {
		return Info{}, fmt.Errorf("%s: missing version", name)
	}
	info.Repository = repositoryURL(info.Repository)
	return info, nil
}

// ReadOrMake uses Git under Root only when the file is missing from fsys.
// It never writes a file.
func (c Config) ReadOrMake(ctx context.Context, fsys fs.FS, pkg string) (Info, error) {
	if err := ctx.Err(); err != nil {
		return Info{}, err
	}
	info, err := c.Read(fsys, pkg)
	if errors.Is(err, fs.ErrNotExist) {
		return c.Make(ctx, pkg)
	}
	return info, err
}

// Preview returns the metadata Generate would use. fromGit is false when
// Git cannot supply HEAD and a valid file on disk is used instead.
func (c Config) Preview(ctx context.Context, pkg string) (info Info, fromGit bool, err error) {
	info, err = c.Make(ctx, pkg)
	if err == nil {
		return info, true, nil
	}
	if !errors.Is(err, errNoHead) {
		return Info{}, false, err
	}
	saved, readErr := c.Read(os.DirFS(cmp.Or(c.Root, ".")), pkg)
	if readErr != nil {
		return Info{}, false, errors.Join(err, readErr)
	}
	slog.InfoContext(ctx, "Using existing package metadata", "package", pkg, "reason", err)
	return saved, false, nil
}

// Generate refreshes pkg's file from Git. If HEAD is unavailable, an existing
// valid file is kept byte for byte.
func (c Config) Generate(ctx context.Context, pkg string) error {
	info, fromGit, err := c.Preview(ctx, pkg)
	if err != nil || !fromGit {
		return err
	}
	name, err := c.filename(pkg)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", name, err)
	}
	return writeFile(filepath.Join(c.Root, filepath.FromSlash(name)), append(data, '\n'))
}

// Write in the destination directory so a failed write leaves the old file intact.
func writeFile(name string, data []byte) (err error) {
	f, err := os.CreateTemp(filepath.Dir(name), ".gitinfo-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(f.Name()))
		}
	}()
	_, writeErr := f.Write(data)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}
