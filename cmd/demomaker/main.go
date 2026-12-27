package main

import (
	"os"

	"github.com/Szmelc-INC/DemoMaker/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		os.Exit(1)
	}
}
