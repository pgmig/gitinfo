package main

import (
	"os"

	"github.com/LeKovr/go-kit/config"
)

func main() {
	config.Close(run(os.Args[1:], os.Stdout), os.Exit)
}
