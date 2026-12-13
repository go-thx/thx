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
