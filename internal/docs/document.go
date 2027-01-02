package docs

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const pathSeparator = " > "

var (
	headingPattern = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*$`)
	fencePattern   = regexp.MustCompile("^\\s*(`{3,}|~{3,})(.*)$")
)

// Section is a heading with the text up to the next heading.
type Section struct {
	// ID is the heading's GitHub anchor, e.g. "form-and-query-binding".
	ID string
	// Path joins the titles of the enclosing sections and this one.
	Path  string
	Level int
	title string
	text  string
}

// Markdown returns the heading and the text below it, without subsections.
func (s Section) Markdown() string {
	return strings.TrimSpace(s.text)
}

// Document is a Markdown file split into sections, in order.
type Document struct {
	sections []Section
}

// Parse splits Markdown source at its headings. Text before the first heading
// is dropped.
func Parse(source string) *Document {
	document := &Document{}
	usedIDs := map[string]int{}
	openFence := ""

	for line := range strings.Lines(source) {
		heading := headingPattern.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
		if openFence == "" && heading != nil {
			document.open(len(heading[1]), heading[2], usedIDs)
		}

		openFence = nextFence(openFence, line)
		document.appendText(line)
	}

	return document
}

// nextFence returns the code fence open after line, or "" outside a block. A
// block ends at a bare fence of the same character that is at least as long.
func nextFence(openFence, line string) string {
	match := fencePattern.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
	if match == nil {
		return openFence
	}

	marker, info := match[1], match[2]
	if openFence == "" {
		return marker
	}

	if strings.HasPrefix(marker, openFence) && strings.TrimSpace(info) == "" {
		return ""
	}

	return openFence
}

func (d *Document) open(level int, title string, usedIDs map[string]int) {
	id := slug(title)
	repetition := usedIDs[id]
	usedIDs[id]++

	if repetition > 0 {
		id = fmt.Sprintf("%s-%d", id, repetition)
	}

	d.sections = append(d.sections, Section{
		ID:    id,
		Path:  d.parentPath(level) + title,
		Level: level,
		title: title,
	})
}

// parentPath returns the path of the section that encloses a new one of the
// given level, ready to be extended.
func (d *Document) parentPath(level int) string {
	for _, section := range slices.Backward(d.sections) {
		if section.Level < level {
			return section.Path + pathSeparator
		}
	}

	return ""
}

func (d *Document) appendText(line string) {
	if len(d.sections) == 0 {
		return
	}

	d.sections[len(d.sections)-1].text += line
}

// Contents lists the IDs and titles of all sections, indented by level.
func (d *Document) Contents() string {
	if len(d.sections) == 0 {
		return ""
	}

	topLevel := d.sections[0].Level
	for _, section := range d.sections {
		topLevel = min(topLevel, section.Level)
	}

	var contents strings.Builder
	for _, section := range d.sections {
		indent := strings.Repeat("  ", section.Level-topLevel)
		fmt.Fprintf(&contents, "%s- %s: %s\n", indent, section.ID, section.title)
	}

	return contents.String()
}

// Section returns the Markdown of a section including its subsections.
func (d *Document) Section(id string) (markdown string, isFound bool) {
	index := d.indexOf(id)
	if index < 0 {
		return "", false
	}

	var text strings.Builder
	for _, section := range d.sections[index:d.endOf(index)] {
		text.WriteString(section.text)
	}

	return strings.TrimSpace(text.String()), true
}

func (d *Document) indexOf(id string) int {
	return slices.IndexFunc(d.sections, func(section Section) bool {
		return section.ID == id
	})
}

// endOf returns the index after the last subsection of the section at index.
func (d *Document) endOf(index int) int {
	end := index + 1
	for end < len(d.sections) && d.sections[end].Level > d.sections[index].Level {
		end++
	}

	return end
}

// slug derives the anchor GitHub gives a heading.
func slug(title string) string {
	return strings.Map(func(char rune) rune {
		switch {
		case char == ' ':
			return '-'
		case char == '-' || char == '_' || unicode.IsLetter(char) || unicode.IsDigit(char):
			return unicode.ToLower(char)
		default:
			return -1
		}
	}, title)
}
