// Command rag is the ragkit CLI. See `rag help`.
package main

import (
	"context"
	"os"

	"github.com/chasehammett/ragkit/internal/app"
)

func main() {
	os.Exit(app.Main(context.Background(), os.Args[1:], app.Env{
		Stdout: os.Stdout, Stderr: os.Stderr, Getenv: os.Getenv,
	}))
}
