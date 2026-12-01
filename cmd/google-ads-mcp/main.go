package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nemoagent/google-ads-mcp-go/internal/gads"
	"github.com/nemoagent/google-ads-mcp-go/internal/httpserver"
)

func main() {
	args := os.Args[1:]
	for _, arg := range args {
		if arg == "--version" {
			fmt.Println(gads.Version)
			return
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	if len(args) > 0 && args[0] == "login" {
		err = login(ctx, args[1:])
	} else {
		err = run(ctx, args)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "google-ads-mcp failed: %v\n", err)
		stop()
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	cfg := gads.ConfigFromEnv()
	if httpMode(args) {
		return httpserver.Run(ctx, cfg)
	}
	return gads.NewServer(cfg).MCP().Run(ctx, &mcp.StdioTransport{})
}

func login(ctx context.Context, args []string) error {
	cfg := gads.ConfigFromEnv()
	noBrowser := false
	for _, arg := range args {
		if arg != "--no-browser" {
			return fmt.Errorf("unknown login option %q (only --no-browser)", arg)
		}
		noBrowser = true
	}
	return gads.Login(ctx, cfg.ClientID, cfg.ClientSecret, !noBrowser, os.Stdout, os.Stderr)
}

func httpMode(args []string) bool {
	for _, arg := range args {
		if arg == "--http" || arg == "http" || arg == "--transport=http" {
			return true
		}
	}
	return strings.EqualFold(strings.TrimSpace(os.Getenv("GOOGLE_ADS_MCP_TRANSPORT")), "http")
}
