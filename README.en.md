# gitinfo

> Package versions from Git or embedded JSON

<p align="center">
  <a href="README.md#readme">Русский</a> |
  <span>English</span>
</p>

---

[![Go Reference](https://pkg.go.dev/badge/github.com/pgmig/gitinfo.svg)](https://pkg.go.dev/github.com/pgmig/gitinfo)

Identify a package of files by its path and version. For example, generate
metadata for each SQL package before embedding it in a migration tool. The
tool can then report the package version even on a host without Git.

## Build and run

Use Go 1.26 or newer. Install the CLI and make sure the installation
directory is on your `PATH`.

```sh
go install github.com/pgmig/gitinfo/cmd/gitinfo@v0.13.0
gitinfo --version
```

`gitinfo --version` reports the CLI version. For a tagged installation,
it comes from Go module metadata. To build locally, run `make build` and
use `./gitinfo`. An explicit `make build VERSION=...` overrides the module version.

To generate metadata for two packages or preview all packages under `sql`, run

```sh
gitinfo --root=sql pkg1 pkg2
gitinfo --root=sql --all --stdout
```

The first invocation writes `sql/pkg1/gitinfo.json` and `sql/pkg2/gitinfo.json`.
The second previews one JSON object per line without writing any files.

- Give package paths relative to `--root` (default `.`), using forward slashes.
  For example, `group/pkg1` stays `group/pkg1` in the JSON. The physical root
  never becomes part of the package name.
- Use `--all` instead of explicit paths to select the immediate non-hidden
  directories under the root in lexical order. Files and symlinks are skipped.
- Use `--file` to change the metadata filename and `--gitbin` to select Git.
  See [CLI options](config.md) for all flags.

## Upgrading from v0.12.1 to v0.13.0

**The Go API and JSON format have changed.** Run
`go get github.com/pgmig/gitinfo@v0.13.0` and install the matching CLI.

1. Set `--root` to the directory containing the packages and pass relative
   paths. Change `gitinfo sql/pkg1` to `gitinfo --root=sql pkg1`.
   Replace `--gi.file` and `--gi.gitbin` with `--file` and `--gitbin`.
2. Regenerate JSON in the source repository before embedding it and rebuild
   the binary. For manual files, add `package` and check `version`. Without
   Git or valid JSON, generation fails. It no longer creates a version
   from the current time.
3. Replace `gitinfo.New(log, cfg)` and `Service` calls with methods on `Config`.
   Rename `GitInfo` to `Info`. Use `cfg.Generate(ctx, pkg)` to write metadata
   and `cfg.Read(fsys, pkg)` with a standard `fs.FS` to read it.
   See the [Go API](#go-api) and the [changelog in Russian](CHANGELOG.md).

## Sources and metadata

Git discovers the nearest repository from each package directory. It may be
a submodule, a standalone checkout or a repository above the package root.
Packages in one repository share the version of HEAD, including when the
latest commit changed files outside those packages.

```json
{
  "package": "pkg1",
  "version": "v1.2.3",
  "repository": "https://example.org/team/sql.git",
  "revision": "4f4575a123456789abcdef0123456789abcdef01",
  "modified": "2026-12-15T12:30:00Z"
}
```

The version follows `git describe --tags --always`, falling back to the
abbreviated commit ID. Generation uses Git's `%(describe:tags=true)` log
format. The revision is the full commit ID and the timestamp is the commit
time in UTC. Local changes are outside this metadata.

The origin is optional. Local clone paths are omitted. HTTP(S) credentials,
URL queries and fragments are removed. SSH addresses such as
`git@example.org:team/sql.git` are supported.

A package distributed without Git can supply its own `gitinfo.json`.

```json
{"package":"pkg1","version":"v1.2.3"}
```

The package must match the requested relative path and the version must
contain a non-whitespace character. Generation prefers Git. When Git is
missing or HEAD is unavailable, the CLI reports that it kept a valid
existing file and leaves its bytes unchanged. Without either source it
exits with an error. A package under a parent repository inherits its HEAD,
so generating there will replace a manually supplied file.

## Embed packages

Place the following file beside the `sql` directory. Run `go generate ./...`
before building. The directive uses `--all` because Go passes wildcards to
generators literally.

```go
package packages

import (
    "embed"
    "io/fs"

    "github.com/pgmig/gitinfo"
)

//go:generate gitinfo --root=sql --all

//go:embed sql
var resources embed.FS

func Info(pkg string) (gitinfo.Info, error) {
    packages, err := fs.Sub(resources, "sql")
    if err != nil {
        return gitinfo.Info{}, err
    }
    return gitinfo.Config{}.Read(packages, pkg)
}
```

## Go API

The library uses only the Go standard library. Its zero-value configuration
uses the current directory, `gitinfo.json` and `git` on PATH.

Methods that can run Git take a `context.Context` as their first argument.
If the context is canceled or its deadline expires while Git is running,
they return the context error even when a valid JSON file exists.

```go
ctx := context.Background()
cfg := gitinfo.Config{Root: "sql"}
info, err := cfg.ReadOrMake(ctx, os.DirFS(cfg.Root), "pkg1")
```

| Method | Source | Writes |
| --- | --- | --- |
| `Read(fsys, pkg)` | Validated JSON in the supplied `fs.FS` | No |
| `Make(ctx, pkg)` | Git at `Root/pkg` | No |
| `ReadOrMake(ctx, fsys, pkg)` | JSON first, Git only if the file is missing | No |
| `Preview(ctx, pkg)` | Git first, existing disk JSON if HEAD is unavailable. Also reports whether Git supplied the data | No |
| `Generate(ctx, pkg)` | Same as `Preview` | Replaces the file only for a successful Git lookup |

The supplied filesystem already starts at the package root. Reading never
prepends `Root`. A malformed or mismatched file causes `ReadOrMake` to fail.
Use `Read` for embedded packages to avoid any disk fallback.

## License

[MIT](LICENSE)
