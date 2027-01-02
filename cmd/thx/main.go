package main

import (
	"errors"
	"fmt"
	"os"
)

const usage = `usage:
  thx generate routes [-o <output-dir>] [<package-pattern>]
  thx describe routes [--json] [<package-pattern>]
  thx check templ
  thx lint [-format text|json|claude-hook] [-disable rule,...] [-ext name,...]
           [-deny-elements name,...] [-classes-from file.css,...] [<pattern> ...]`

const (
	exitFailure = 1
	exitSetup   = 2
	// exitHookBlock is the exit code Claude Code requires of a blocking hook.
	exitHookBlock = 2
)

// errFindings signals a failed run whose details were already printed.
var errFindings = errors.New("findings reported")

// setupError marks failures in usage or environment rather than in the
// checked code, which exit with exitSetup.
type setupError struct {
	err error
}

func (e setupError) Error() string {
	return e.err.Error()
}

func (e setupError) Unwrap() error {
	return e.err
}

// main is the entry point for the thx CLI.
func main() {
	if len(os.Args) < 2 {
		exitWithUsage()
	}

	err := run(os.Args[1], os.Args[2:])
	if err == nil {
		return
	}

	os.Exit(reportError(err))
}

func run(command string, args []string) error {
	switch {
	case command == "generate" && len(args) > 0 && args[0] == "routes":
		warnUnsupportedTempl()
		return runGenerateRoutes(args[1:])
	case command == "describe" && len(args) > 0 && args[0] == "routes":
		warnUnsupportedTempl()
		return runDescribeRoutes(args[1:])
	case command == "check" && len(args) > 0 && args[0] == "templ":
		return runCheckTempl(args[1:])
	case command == "lint":
		warnUnsupportedTempl()
		return runLint(args)
	default:
		exitWithUsage()
		return nil
	}
}

// reportError prints err unless it was already reported and returns the exit
// code matching its kind.
func reportError(err error) int {
	if errors.Is(err, errFindings) {
		return exitFailure
	}

	if errors.Is(err, errBlockingFindings) {
		return exitHookBlock
	}

	fmt.Fprintln(os.Stderr, err)

	var setupErr setupError
	if errors.As(err, &setupErr) {
		return exitSetup
	}

	return exitFailure
}

func exitWithUsage() {
	fmt.Fprintln(os.Stderr, usage)
	os.Exit(exitSetup)
}
