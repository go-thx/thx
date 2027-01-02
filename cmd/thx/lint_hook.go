package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/go-thx/thx/internal/lint"
)

// errBlockingFindings signals findings to Claude Code, which only hands a
// hook's stderr back to Claude when the hook exits with exitHookBlock.
var errBlockingFindings = errors.New("findings reported to claude code")

// hookInput is the part of the event Claude Code writes to a hook's stdin that
// the linter needs.
type hookInput struct {
	// StopHookActive is set when Claude is already working because a stop hook
	// blocked it before. Blocking again could keep it going forever.
	StopHookActive bool `json:"stop_hook_active"`
}

// readHookInput decodes the hook event. No input at all yields an empty event,
// so the command also works outside a hook.
func readHookInput(reader io.Reader) (hookInput, error) {
	var input hookInput

	err := json.NewDecoder(reader).Decode(&input)
	if err != nil && !errors.Is(err, io.EOF) {
		return hookInput{}, fmt.Errorf("decode claude code hook input: %w", err)
	}

	return input, nil
}

func readHookInputFromStdin() (hookInput, error) {
	if isTerminal(os.Stdin) {
		return hookInput{}, nil
	}

	return readHookInput(os.Stdin)
}

func isTerminal(file *os.File) bool {
	info, err := file.Stat()

	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// reportToHook prints diagnostics to stderr and blocks when there are errors.
// Warnings alone stay silent, as Claude would not see them anyway.
func reportToHook(results []lint.FileDiagnostics, hasParseFailure bool) error {
	if !hasParseFailure && lint.CountErrors(results) == 0 {
		return nil
	}

	if err := lint.Print(os.Stderr, lint.FormatText, results); err != nil {
		return fmt.Errorf("print diagnostics: %w", err)
	}

	return errBlockingFindings
}
