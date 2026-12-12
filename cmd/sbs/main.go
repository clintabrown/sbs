// Command sbs runs the transfers service.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
)

const usage = `usage: sbs <command>

commands:
  api          run the HTTP API
  worker       run the Transfer file worker
  token        create or revoke API tokens
  healthcheck  check the health endpoint of a running API`

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "api":
		return runAPI(ctx)
	case "worker":
		return runWorker(ctx)
	case "token":
		return runToken(ctx, args[1:])
	case "healthcheck":
		return runHealthcheck(ctx, args[1:])
	default:
		return fmt.Errorf("unknown command %q\n\n%s", args[0], usage)
	}
}
