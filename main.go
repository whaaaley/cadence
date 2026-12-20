package main

import (
	"os"

	"github.com/whaaaley/cadence/src/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}
