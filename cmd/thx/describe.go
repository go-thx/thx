package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/go-thx/thx/internal/codegen"
)

// runDescribeRoutes prints the extracted route tree as a table or JSON.
// Usage: thx describe routes [--json] [<package-pattern>]
func runDescribeRoutes(args []string) error {
	flags := flag.NewFlagSet("describe routes", flag.ExitOnError)
	asJSON := flags.Bool("json", false, "print routes as JSON")
	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("parse flags: %w", err)
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get working directory: %w", err)
	}

	tree, err := loadRouteTree(cwd, flags.Arg(0))
	if err != nil {
		return err
	}

	description := codegen.Describe(tree)

	if *asJSON {
		if err := description.WriteJSON(os.Stdout); err != nil {
			return fmt.Errorf("write routes as JSON: %w", err)
		}

		return nil
	}

	if err := description.WriteTable(os.Stdout); err != nil {
		return fmt.Errorf("write routes table: %w", err)
	}

	return nil
}
