package html_test

import (
	"testing"

	"github.com/go-thx/thx/internal/lint/linttest"
	"github.com/go-thx/thx/internal/lint/rules/html"
)

func TestDuplicateAttr(t *testing.T) {
	linttest.Run(t, "testdata/duplicate-attr", html.DuplicateAttr{})
}
