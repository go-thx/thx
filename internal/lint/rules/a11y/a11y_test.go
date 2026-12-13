package a11y_test

import (
	"testing"

	"github.com/go-thx/thx/internal/lint/linttest"
	"github.com/go-thx/thx/internal/lint/rules/a11y"
)

func TestImgAlt(t *testing.T) {
	linttest.Run(t, "testdata/img-alt", a11y.ImgAlt{})
}

func TestAnchorHref(t *testing.T) {
	linttest.Run(t, "testdata/anchor-href", a11y.AnchorHref{})
}

func TestButtonType(t *testing.T) {
	linttest.Run(t, "testdata/button-type", a11y.ButtonType{})
}

func TestHTMLLang(t *testing.T) {
	linttest.Run(t, "testdata/html-lang", a11y.HTMLLang{})
}
