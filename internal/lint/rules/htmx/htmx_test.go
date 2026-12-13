package htmx_test

import (
	"testing"

	"github.com/go-thx/thx/internal/lint/linttest"
	"github.com/go-thx/thx/internal/lint/rules/htmx"
)

func TestUnknownAttr(t *testing.T) {
	linttest.Run(t, "testdata/unknown-attr", htmx.UnknownAttr{})
}

func TestRemovedAttr(t *testing.T) {
	linttest.Run(t, "testdata/removed-attr", htmx.RemovedAttr{})
}

func TestSwapSyntax(t *testing.T) {
	linttest.Run(t, "testdata/swap-syntax", htmx.SwapSyntax{})
}

func TestTriggerSyntax(t *testing.T) {
	linttest.Run(t, "testdata/trigger-syntax", htmx.TriggerSyntax{})
}

func TestTargetExists(t *testing.T) {
	linttest.Run(t, "testdata/target-exists/partials", htmx.TargetExists{})
}

func TestExtensionNotLoaded(t *testing.T) {
	linttest.Run(t, "testdata/extension-not-loaded/scripts/pages", htmx.ExtensionNotLoaded{})
}

func TestExtensionNotLoadedWithoutScriptTags(t *testing.T) {
	linttest.Run(t, "testdata/extension-not-loaded/bundled", htmx.ExtensionNotLoaded{})
}

func TestExtensionNotLoadedOverride(t *testing.T) {
	linttest.Run(t, "testdata/extension-not-loaded/override", htmx.ExtensionNotLoaded{Enabled: []string{"ws"}})
}
