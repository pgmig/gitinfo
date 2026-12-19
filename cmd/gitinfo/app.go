package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime/debug"
	"strings"

	"github.com/LeKovr/go-kit/config"
	"github.com/LeKovr/go-kit/slogger"

	"github.com/pgmig/gitinfo"
)

type options struct {
	config.EnableShowVersion
	config.EnableConfigDefGen
	config.EnableConfigDump

	Logger  slogger.Config `group:"Logging Options"`
	GitInfo gitinfo.Config `group:"Package Options"`
	All     bool           `long:"all" description:"Process immediate non-hidden package directories under root"`
	Stdout  bool           `long:"stdout" description:"Print one JSON object per package without writing files"`
	Args    struct {
		Packages []string `description:"Package paths relative to root"`
	} `positional-args:"yes"`
}

// Set by make build with -ldflags. go install records the module version instead.
var version string

func cliVersion(override string, info *debug.BuildInfo) string {
	if override != "" {
		return override
	}
	if info != nil && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "0.0-dev"
}

// Run executes the CLI and passes its exit status to exitFunc.
func Run(ctx context.Context, exitFunc func(int)) {
	config.Close(run(ctx, os.Args[1:], os.Stdout), exitFunc)
}

func run(ctx context.Context, args []string, out io.Writer) (err error) {
	buildInfo, _ := debug.ReadBuildInfo()
	config.SetApplicationVersion("gitinfo", cliVersion(version, buildInfo))
	var cfg options
	if err := config.Open(&cfg, args...); err != nil {
		return err
	}
	if err := slogger.Setup(cfg.Logger, nil); err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, slogger.Close())
	}()

	packages := cfg.Args.Packages
	if cfg.All {
		if len(packages) != 0 {
			return errors.New("cannot combine --all with explicit packages")
		}
		entries, err := os.ReadDir(cfg.GitInfo.Root)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
				packages = append(packages, entry.Name())
			}
		}
		if len(packages) == 0 {
			return fmt.Errorf("no package directories under %s", cfg.GitInfo.Root)
		}
	}
	if len(packages) == 0 {
		return errors.New("specify packages or --all")
	}

	enc := json.NewEncoder(out)
	for _, pkg := range packages {
		slog.DebugContext(ctx, "Processing package", "package", pkg)
		if cfg.Stdout {
			info, _, err := cfg.GitInfo.Preview(ctx, pkg)
			if err != nil {
				return err
			}
			if err := enc.Encode(info); err != nil {
				return err
			}
		} else if err := cfg.GitInfo.Generate(ctx, pkg); err != nil {
			return err
		}
	}
	return nil
}
