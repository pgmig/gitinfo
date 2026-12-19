package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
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

// Set at build time with -ldflags.
var version = "0.0-dev"

func run(args []string, out io.Writer) error {
	config.SetApplicationVersion("gitinfo", version)
	var cfg options
	if err := config.Open(&cfg, args...); err != nil {
		return err
	}
	if err := slogger.Setup(cfg.Logger, nil); err != nil {
		return err
	}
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
		slog.Debug("Processing package", "package", pkg)
		if cfg.Stdout {
			info, _, err := cfg.GitInfo.Preview(pkg)
			if err != nil {
				return err
			}
			if err := enc.Encode(info); err != nil {
				return err
			}
		} else if err := cfg.GitInfo.Generate(pkg); err != nil {
			return err
		}
	}
	return nil
}
