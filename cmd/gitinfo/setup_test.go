package main

import (
	"testing"

	"github.com/LeKovr/go-kit/config"
	"github.com/stretchr/testify/require"
)

func TestConfigOpen(t *testing.T) {
	setupCLI(t)
	var cfg options
	require.NoError(t, config.Open(&cfg, "--debug", "pkg"))
	require.True(t, cfg.Logger.Debug)
	require.Equal(t, []string{"pkg"}, cfg.Args.Packages)
	require.Equal(t, ".", cfg.GitInfo.Root)
	require.Equal(t, "gitinfo.json", cfg.GitInfo.File)
	require.Equal(t, "git", cfg.GitInfo.GitBin)
}
