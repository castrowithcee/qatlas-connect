package main

import (
	"fmt"
	"os"

	"github.com/castrowithcee/qatlas-connect/internal/cli"
)

func main() {
	if err := cli.PrepareVaultServe(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "qconnect:", err)
		os.Exit(1)
	}
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
