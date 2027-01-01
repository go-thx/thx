package main

import (
	"errors"
	"flag"
	"fmt"

	"github.com/go-thx/thx/internal/templversion"
)

// runCheckTempl fails when the project in the working directory uses a templ
// version thx does not support, or when that version cannot be determined.
// Usage: thx check templ
func runCheckTempl(args []string) error {
	flags := flag.NewFlagSet("check templ", flag.ExitOnError)
	if err := flags.Parse(args); err != nil {
		return setupError{err: fmt.Errorf("parse flags: %w", err)}
	}

	if flags.NArg() > 0 {
		return setupError{err: fmt.Errorf("unexpected argument %q", flags.Arg(0))}
	}

	version, err := templversion.Detect(".")
	if err != nil {
		return setupError{err: fmt.Errorf("detect templ version: %w", err)}
	}

	if version == "" {
		return setupError{err: errors.New("no templ version found: not in a Go module, no templ dependency, or templ replaced by a local directory")}
	}

	if warning := templversion.Warning(version); warning != "" {
		return errors.New(warning)
	}

	fmt.Printf("templ %s is supported (%s to %s)\n", version, templversion.MinSupported, templversion.MaxSupported)

	return nil
}
