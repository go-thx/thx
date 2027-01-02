package main

import (
	"flag"
	"fmt"
	"os"
	"runtime/debug"

	"github.com/go-thx/thx/internal/mcp"
)

const (
	mcpServerName  = "thx"
	unknownVersion = "unknown"
)

const mcpInstructions = `thx is a Go library for building web apps with templ and htmx.
Use docs before writing thx code: it returns the documentation of the exact thx version the project uses.
Use routes to see which routes the project registers.
Use lint after changing .templ files.`

// runMCP serves the thx tools to an MCP client over stdin and stdout until the
// client closes stdin. Stdout carries protocol messages only.
// Usage: thx mcp
func runMCP(args []string) error {
	flags := flag.NewFlagSet("mcp", flag.ExitOnError)
	if err := flags.Parse(args); err != nil {
		return setupError{err: fmt.Errorf("parse flags: %w", err)}
	}

	if flags.NArg() > 0 {
		return setupError{err: fmt.Errorf("unexpected argument %q", flags.Arg(0))}
	}

	info := mcp.Info{Name: mcpServerName, Version: thxVersion()}
	server := mcp.NewServer(info, mcpInstructions, docsTool(), routesTool(), lintTool())

	if err := server.Serve(os.Stdin, os.Stdout); err != nil {
		return fmt.Errorf("serve mcp: %w", err)
	}

	return nil
}

// thxVersion returns the module version this binary was built from.
func thxVersion() string {
	buildInfo, isAvailable := debug.ReadBuildInfo()
	if !isAvailable || buildInfo.Main.Version == "" {
		return unknownVersion
	}

	return buildInfo.Main.Version
}
