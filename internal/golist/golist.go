// Package golist queries the go command for module information.
package golist

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Module runs "go list -m" in dir and returns its output for modulePath,
// rendered with the given template. Extra flags go before the module path.
func Module(dir, modulePath, format string, flags ...string) (string, error) {
	args := append([]string{"list", "-m", "-f", format}, flags...)

	command := exec.Command("go", append(args, modulePath)...)
	command.Dir = dir

	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("go list -m %s: %w", modulePath, withStderr(err))
	}

	return strings.TrimSpace(string(output)), nil
}

// withStderr adds what the go command printed, which its exit status omits.
func withStderr(err error) error {
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return err
	}

	return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exitErr.Stderr)))
}
