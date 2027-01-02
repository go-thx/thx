package thx

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"strings"

	"github.com/a-h/templ"
	"github.com/go-thx/thx/internal"
)

// ErrOOBWithoutID is returned when an OOB swap has no selector and the root
// element of its component has no id to target.
var ErrOOBWithoutID = errors.New("thx: OOB component has no root element with an id")

// OOBSwap represents an out-of-band swap targeting a specific element.
type OOBSwap struct {
	selector string
	strategy string
	comp     templ.Component
}

// OOB creates an out-of-band swap that replaces the element with the id of the
// component's root element. A root element without an id fails the response
// with ErrOOBWithoutID.
func OOB(comp templ.Component) OOBSwap {
	return OOBSwap{comp: comp, strategy: SwapOuterHTML}
}

// OOBWithStrategy creates an out-of-band swap with a specific swap strategy
// targeting the given CSS selector.
//
//	thx.OOBWithStrategy("#notifications", thx.SwapInnerHTML, notificationList())
func OOBWithStrategy(selector string, strategy string, comp templ.Component) OOBSwap {
	return OOBSwap{selector: selector, strategy: strategy, comp: comp}
}

// SwapOOB returns a Result that renders the primary component followed by
// one or more out-of-band swaps. For non-HTMX requests, only the primary
// component is rendered.
func SwapOOB(ctx Context, primary templ.Component, swaps ...OOBSwap) Result {
	return &oobResult{ctx: ctx, primary: primary, swaps: swaps}
}

type oobResult struct {
	ctx     Context
	primary templ.Component
	swaps   []OOBSwap
	status  int
}

// WriteResult renders the primary component with layouts, then appends the
// out-of-band swaps for HTMX requests. The swaps render first, so a failing
// swap fails the response before anything is written.
func (r *oobResult) WriteResult(res http.ResponseWriter) error {
	comp := r.primary
	if layouts, ok := r.ctx.Value(layoutsKey{}).([]Layout); ok {
		comp = applyLayouts(r.ctx, comp, layouts)
	}

	swaps, err := r.renderSwaps()
	if err != nil {
		return err
	}

	if r.status > 0 {
		res.WriteHeader(r.status)
	}

	if err := comp.Render(r.ctx, res); err != nil {
		return fmt.Errorf("render primary component: %w", err)
	}

	_, err = res.Write(swaps)
	return err
}

// renderSwaps renders the explicit swaps and the pending flash swap. Only HTMX
// requests process them; other requests consume no flashes.
func (r *oobResult) renderSwaps() ([]byte, error) {
	if !r.ctx.HTMX().IsRequest() {
		return nil, nil
	}

	swaps := r.swaps
	if flashSwap, hasFlash := consumeFlashOOB(r.ctx); hasFlash {
		swaps = append(swaps[:len(swaps):len(swaps)], flashSwap)
	}

	var buffer bytes.Buffer
	for _, swap := range swaps {
		if err := renderOOBSwap(r.ctx, &buffer, swap); err != nil {
			return nil, err
		}
	}

	return buffer.Bytes(), nil
}

// renderOOBSwap renders a swap as an htmx 4 <hx-partial>, which swaps its
// content into the target. Unlike a <template hx-swap-oob> wrapper it keeps
// table rows in their table context and never inserts itself.
func renderOOBSwap(ctx internal.Context, w io.Writer, swap OOBSwap) error {
	var content bytes.Buffer
	if err := swap.comp.Render(ctx, &content); err != nil {
		return fmt.Errorf("render OOB swap: %w", err)
	}

	target, err := swap.target(content.Bytes())
	if err != nil {
		return err
	}

	_, err = fmt.Fprintf(w, `<hx-partial hx-target="%s" hx-swap="%s">%s</hx-partial>`,
		html.EscapeString(target),
		html.EscapeString(swap.strategy),
		content.Bytes(),
	)
	return err
}

// target is the selector the swap replaces: its own, or an id selector for the
// root element of its rendered content.
func (s OOBSwap) target(content []byte) (string, error) {
	if s.selector != "" {
		return s.selector, nil
	}

	id, hasID := rootElementID(content)
	if !hasID {
		return "", ErrOOBWithoutID
	}

	return `[id="` + cssStringEscaper.Replace(id) + `"]`, nil
}

// cssStringEscaper escapes a value for a double-quoted CSS string. An
// attribute selector needs no identifier escaping, and htmx does not split it
// at commas inside the brackets.
var cssStringEscaper = strings.NewReplacer(
	`\`, `\\`,
	`"`, `\"`,
	"\n", `\a `,
	"\r", `\d `,
	"\f", `\c `,
)

// rootElementID returns the id attribute of the first element in markup,
// skipping leading whitespace and comments. It reads only that start tag, so
// it needs well-formed markup like templ renders, not a full HTML parser.
func rootElementID(markup []byte) (string, bool) {
	tag, isElement := firstStartTag(markup)
	if !isElement {
		return "", false
	}

	for tag != "" {
		var name, value string
		name, value, tag = nextAttribute(tag)

		if strings.EqualFold(name, "id") {
			return value, value != ""
		}
	}

	return "", false
}

// firstStartTag returns the attribute section of the first start tag: the
// text between its name and its closing ">".
func firstStartTag(markup []byte) (string, bool) {
	rest := strings.TrimLeft(string(markup), htmlWhitespace)
	for strings.HasPrefix(rest, "<!--") {
		_, afterComment, isClosed := strings.Cut(rest, "-->")
		if !isClosed {
			return "", false
		}

		rest = strings.TrimLeft(afterComment, htmlWhitespace)
	}

	if len(rest) < 2 || rest[0] != '<' || !isASCIILetter(rest[1]) {
		return "", false
	}

	nameEnd := strings.IndexAny(rest, htmlWhitespace+"/>")
	if nameEnd < 0 {
		return "", false
	}

	return rest[nameEnd:], true
}

// nextAttribute reads the attribute at the start of tag and returns it with
// the remaining text. The name is empty once the tag ends.
func nextAttribute(tag string) (name, value, rest string) {
	tag = strings.TrimLeft(tag, htmlWhitespace+"/")
	if tag == "" || tag[0] == '>' {
		return "", "", ""
	}

	nameEnd := strings.IndexAny(tag, htmlWhitespace+"/>=")
	if nameEnd < 0 {
		return "", "", ""
	}

	name, rest = tag[:nameEnd], strings.TrimLeft(tag[nameEnd:], htmlWhitespace)
	if !strings.HasPrefix(rest, "=") {
		return name, "", rest
	}

	rest = strings.TrimLeft(rest[1:], htmlWhitespace)
	if rest == "" {
		return name, "", ""
	}

	if quote := rest[0]; quote == '"' || quote == '\'' {
		rawValue, afterValue, _ := strings.Cut(rest[1:], string(quote))

		return name, html.UnescapeString(rawValue), afterValue
	}

	valueEnd := strings.IndexAny(rest, htmlWhitespace+">")
	if valueEnd < 0 {
		return name, html.UnescapeString(rest), ""
	}

	return name, html.UnescapeString(rest[:valueEnd]), rest[valueEnd:]
}

// htmlWhitespace is the whitespace HTML allows between tag tokens.
const htmlWhitespace = " \t\n\f\r"

func isASCIILetter(char byte) bool {
	return ('a' <= char && char <= 'z') || ('A' <= char && char <= 'Z')
}
