package htmx

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// vendoredAssets holds the htmx build the reference app ships, relative to
// this package.
var vendoredAssets = filepath.Join("..", "..", "..", "test", "gen", "assets")

func readAsset(t *testing.T, name string) string {
	t.Helper()

	content, err := os.ReadFile(filepath.Join(vendoredAssets, name))
	if err != nil {
		t.Fatalf("read vendored asset %s: %v", name, err)
	}

	return string(content)
}

// appearsInBuild reports whether the minified source mentions the attribute,
// either literally or as the bare name htmx prefixes at runtime (the verbs
// are built as "hx-" + verb).
func appearsInBuild(source, name string) bool {
	bareName := strings.TrimPrefix(name, attributePrefix)

	return strings.Contains(source, name) || strings.Contains(source, `"`+bareName+`"`)
}

func TestCoreAttributesExistInVendoredBuild(t *testing.T) {
	source := readAsset(t, "htmx.min.js")

	for _, name := range slices.Concat(coreAttributes, []string{eventAttribute, statusAttribute}) {
		if !appearsInBuild(source, name) {
			t.Errorf("%s is listed as a core attribute but missing from htmx.min.js", name)
		}
	}
}

func TestExtensionAttributesExistInVendoredBuild(t *testing.T) {
	for extension, names := range extensionAttributes {
		source := readAsset(t, "hx-"+extension+".min.js")

		for _, name := range names {
			if !appearsInBuild(source, name) {
				t.Errorf("%s is listed for the %s extension but missing from hx-%s.min.js", name, extension, extension)
			}
		}
	}
}

func TestRemovedAttributesAreGoneFromCore(t *testing.T) {
	source := readAsset(t, "htmx.min.js")

	for name := range removedAttributes {
		if !strings.HasPrefix(name, attributePrefix) {
			continue
		}

		exactName := regexp.MustCompile(regexp.QuoteMeta(name) + `[^a-z-]`)
		if exactName.MatchString(source) {
			t.Errorf("%s is listed as removed but htmx.min.js still reads it", name)
		}
	}
}

func TestTriggerModifiersExistInVendoredBuild(t *testing.T) {
	source := readAsset(t, "htmx.min.js")

	for name := range triggerModifiers {
		if !strings.Contains(source, "."+name) {
			t.Errorf("%s is listed as a trigger modifier but htmx.min.js never reads it", name)
		}
	}
}
