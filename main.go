package main

import (
	"os"

	"github.com/user/elevate/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		os.Exit(1)
	}
}
