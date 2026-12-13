package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/go-thx/thx/internal/codegen"
)

// runGenerateRoutes generates typesafe route helpers for all packages
// importing thx.
// Usage: thx generate routes [-o <output-dir>] [<package-pattern>]
func runGenerateRoutes(args []string) error {
	flags := flag.NewFlagSet("generate routes", flag.ExitOnError)
	outputDir := flags.String("o", "gen/routes", "output directory for generated routes")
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

	pkgName := filepath.Base(*outputDir)

	absOut := *outputDir
	if !filepath.IsAbs(absOut) {
		absOut = filepath.Join(cwd, absOut)
	}

	if err := os.MkdirAll(absOut, 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	routeFile, err := codegen.GenerateRouteFile(pkgName)
	if err != nil {
		return fmt.Errorf("failed to generate route.go: %w", err)
	}

	genFile, err := codegen.Generate(tree, pkgName)
	if err != nil {
		return fmt.Errorf("failed to generate gen.go: %w", err)
	}

	if err := os.WriteFile(filepath.Join(absOut, "route.go"), routeFile, 0644); err != nil {
		return fmt.Errorf("failed to write route.go: %w", err)
	}

	if err := os.WriteFile(filepath.Join(absOut, "gen.go"), genFile, 0644); err != nil {
		return fmt.Errorf("failed to write gen.go: %w", err)
	}

	fmt.Printf("Generated routes in %s\n", *outputDir)

	return nil
}

// loadRouteTree loads the packages matching pattern, relative to dir, and
// extracts their route tree. An empty pattern defaults to "./...".
func loadRouteTree(dir, pattern string) (*codegen.RouteTree, error) {
	if pattern == "" {
		pattern = "./..."
	}

	pkgs, err := codegen.LoadPackages(dir, pattern)
	if err != nil {
		return nil, fmt.Errorf("failed to load packages: %w", err)
	}

	if len(pkgs) == 0 {
		return nil, errors.New("no packages importing thx found")
	}

	tree, err := codegen.Extract(pkgs)
	if err != nil {
		return nil, fmt.Errorf("failed to extract routes: %w", err)
	}

	return tree, nil
}
