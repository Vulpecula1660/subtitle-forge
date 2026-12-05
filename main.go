package main

import (
	"os"

	"github.com/Vulpecula1660/subtitle-forge/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
