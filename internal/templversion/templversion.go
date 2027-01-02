// Package templversion detects the templ version a project uses and checks it
// against the range thx is tested with.
package templversion

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/go-thx/thx/internal/lint/gomod"
)

// Supported range, both ends inclusive. The test suite passes with every templ
// release in it; older releases lack parser API that thx lint needs. Raise
// MaxSupported after running the tests against a newer release.
const (
	MinSupported = "v0.3.1020"
	MaxSupported = "v0.3.1118"
)

const (
	templModulePath = "github.com/a-h/templ"
	versionFormat   = "{{if .Replace}}{{.Replace.Version}}{{else}}{{.Version}}{{end}}"
)

// Detect returns the templ version the module containing dir resolves to,
// honoring replace directives and workspaces. It is empty when there is no
// version to check: dir is outside a module, the module does not depend on
// templ, or templ is replaced by a local directory.
func Detect(dir string) (string, error) {
	if gomod.NewFinder().ForDir(dir) == nil {
		return "", nil
	}

	command := exec.Command("go", "list", "-e", "-m", "-f", versionFormat, templModulePath)
	command.Dir = dir

	output, err := command.Output()
	if err != nil {
		return "", fmt.Errorf("resolve version of %s: %w", templModulePath, withStderr(err))
	}

	return strings.TrimSpace(string(output)), nil
}

// Warning describes why version is outside the supported range. It is empty
// when the version is supported.
func Warning(version string) string {
	switch {
	case semver.Compare(version, MinSupported) < 0:
		return fmt.Sprintf("templ %s is older than the supported range %s to %s, upgrade templ", version, MinSupported, MaxSupported)
	case semver.Compare(version, MaxSupported) > 0:
		return fmt.Sprintf("templ %s is newer than the supported range %s to %s, check for a newer thx release", version, MinSupported, MaxSupported)
	default:
		return ""
	}
}

// withStderr adds what the go command printed, which its exit status omits.
func withStderr(err error) error {
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return err
	}

	return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exitErr.Stderr)))
}
