package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/tradebird-ai/tradebird-cli/internal/cli"
)

var version = "dev"

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	app, err := cli.New(os.Stdout, os.Stderr, version)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(app.Execute(ctx, os.Args[1:]))
}
