package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/go-thx/thx/internal/codegen"
	"github.com/go-thx/thx/internal/lint"
)

const defaultRoutesPattern = "./..."

// runRoutes prints every route the app declares, with its decoded types and
// generated helper.
// Usage: thx routes [-format text|json] [<package-pattern>]
func runRoutes(args []string) error {
	flags := flag.NewFlagSet("routes", flag.ExitOnError)
	formatName := flags.String("format", string(lint.FormatText), "output format: text or json")

	if err := flags.Parse(args); err != nil {
		return setupError{err: fmt.Errorf("parse flags: %w", err)}
	}

	format, err := lint.ParseFormat(*formatName)
	if err != nil {
		return setupError{err: fmt.Errorf("parse -format: %w", err)}
	}

	pattern := defaultRoutesPattern
	if flags.NArg() > 0 {
		pattern = flags.Arg(0)
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get working directory: %w", err)
	}

	tree, err := loadRouteTree(cwd, pattern)
	if err != nil {
		return err
	}

	routes := codegen.List(tree)

	if format == lint.FormatJSON {
		return printRoutesJSON(os.Stdout, routes)
	}

	return printRoutesText(os.Stdout, routes)
}

func printRoutesJSON(w io.Writer, routes []codegen.RouteInfo) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")

	if err := encoder.Encode(routes); err != nil {
		return fmt.Errorf("encode routes as JSON: %w", err)
	}

	return nil
}

// printRoutesText prints the routes as aligned columns. Routes without a
// decoded body show "-" as their input.
func printRoutesText(w io.Writer, routes []codegen.RouteInfo) error {
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)

	fmt.Fprintln(table, "METHOD\tPATH\tQUERY\tINPUT\tHELPER")

	for _, route := range routes {
		input := route.Input
		if input == "" {
			input = "-"
		}

		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", route.Method, route.Path, route.Query, input, route.Helper)
	}

	if err := table.Flush(); err != nil {
		return fmt.Errorf("print routes: %w", err)
	}

	return nil
}
