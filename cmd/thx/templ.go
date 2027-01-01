package main

import (
	"fmt"
	"os"

	"github.com/go-thx/thx/internal/templversion"
)

// warnUnsupportedTempl reports to stderr when the project in the working
// directory uses a templ version thx is not tested with. It never fails the
// command.
func warnUnsupportedTempl() {
	version, err := templversion.Detect(".")
	if err != nil {
		fmt.Fprintf(os.Stderr, "notice: templ version check skipped: %v\n", err)
		return
	}

	if version == "" {
		return
	}

	if warning := templversion.Warning(version); warning != "" {
		fmt.Fprintf(os.Stderr, "warning: %s\n", warning)
	}
}
