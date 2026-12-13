package thx_test

import (
	"testing"

	"github.com/go-thx/thx/internal/lint/linttest"
	"github.com/go-thx/thx/internal/lint/rules/thx"
)

func TestVerbMismatch(t *testing.T) {
	linttest.Run(t, "testdata/app/verb-mismatch", thx.VerbMismatch{})
}

func TestLiteralRoute(t *testing.T) {
	linttest.Run(t, "testdata/app/literal-route", thx.LiteralRoute{})
}

func TestUnknownRoute(t *testing.T) {
	linttest.Run(t, "testdata/app/unknown-route", thx.UnknownRoute{})
}

func TestFormUnknownField(t *testing.T) {
	linttest.Run(t, "testdata/app/form-unknown-field", thx.FormUnknownField{})
}

func TestQueryUnknownParam(t *testing.T) {
	linttest.Run(t, "testdata/app/query-unknown-param", thx.QueryUnknownParam{})
}
