package htmx

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	parser "github.com/a-h/templ/parser/v2"

	"github.com/go-thx/thx/internal/lint"
)

// Script sources are compared in a normalized form, lowercase letters and
// digits only, so "/assets/hx-sse.min.js", a CDN URL and the generated
// routes.Assets().HxSseMinJs() all match "hxsse".
const (
	coreScriptMarker      = "htmx"
	extensionScriptPrefix = "hx"
)

// attributeExtensions maps each extension attribute to its extension.
var attributeExtensions = buildAttributeExtensions()

func buildAttributeExtensions() map[string]string {
	extensions := map[string]string{}
	for extension, names := range extensionAttributes {
		for _, name := range names {
			extensions[name] = extension
		}
	}

	return extensions
}

// ExtensionNames lists the extensions whose attributes the rules know.
func ExtensionNames() []string {
	return slices.Sorted(maps.Keys(extensionAttributes))
}

// ValidateExtensions rejects names that are not a known extension.
func ValidateExtensions(names []string) error {
	for _, name := range names {
		if _, isKnown := extensionAttributes[name]; !isKnown {
			return fmt.Errorf("unknown htmx extension %q (known: %s)", name, strings.Join(ExtensionNames(), ", "))
		}
	}

	return nil
}

// ExtensionNotLoaded flags extension attributes, like hx-sse:connect, in a
// module whose templates never load that extension's script. htmx ignores
// them without it. It is a warning because detection only sees <script>
// tags: with a bundler, name the loaded extensions with -ext or in the
// configuration file instead.
type ExtensionNotLoaded struct {
	// Enabled overrides detection when not nil.
	Enabled []string
}

func (ExtensionNotLoaded) Name() string {
	return "htmx/extension-not-loaded"
}

func (r ExtensionNotLoaded) Check(pass *lint.Pass, node parser.Node) {
	element, isElement := node.(*parser.Element)
	if !isElement {
		return
	}

	for _, attribute := range lint.StaticAttributes(element) {
		base, isHtmx := BaseName(attribute)
		extension, isExtensionAttribute := attributeExtensions[base]
		if !isHtmx || !isExtensionAttribute {
			continue
		}

		enabled, isDecidable := r.enabledExtensions(pass.File.Project)
		if !isDecidable || enabled[extension] {
			continue
		}

		pass.Report(lint.Diagnostic{
			Message:  r.message(attribute.Name, extension),
			Severity: lint.SeverityWarning,
			Range:    attribute.NameRange,
		})
	}
}

// enabledExtensions reports false when nothing can be said: no override,
// and no template loads htmx through a <script> tag.
func (r ExtensionNotLoaded) enabledExtensions(project *lint.Project) (map[string]bool, bool) {
	if r.Enabled != nil {
		return setOf(r.Enabled), true
	}

	if project == nil {
		return nil, false
	}

	return loadedExtensions(project.ScriptSources())
}

func (r ExtensionNotLoaded) message(written, extension string) string {
	if r.Enabled != nil {
		return fmt.Sprintf("%s needs the %s extension, which is not among the enabled extensions", written, extension)
	}

	return fmt.Sprintf("%s needs the %s extension, but no template of this module loads an hx-%s script; load it, or enable it with -ext or in the config file if a bundler does",
		written, extension, extension)
}

// loadedExtensions finds the extensions the given script sources load. It
// reports false when none of them loads htmx itself, so the scripts are
// evidently bundled elsewhere.
func loadedExtensions(sources []string) (map[string]bool, bool) {
	loaded := map[string]bool{}
	isCoreLoaded := false

	for _, source := range sources {
		normalized := normalizeSource(source)
		isCoreLoaded = isCoreLoaded || strings.Contains(normalized, coreScriptMarker)

		for extension := range extensionAttributes {
			if strings.Contains(normalized, extensionScriptPrefix+extension) {
				loaded[extension] = true
			}
		}
	}

	return loaded, isCoreLoaded
}

func normalizeSource(source string) string {
	return strings.Map(func(character rune) rune {
		if !unicode.IsLetter(character) && !unicode.IsDigit(character) {
			return -1
		}

		return unicode.ToLower(character)
	}, source)
}

func setOf(names []string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}

	return set
}
