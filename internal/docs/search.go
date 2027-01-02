package docs

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"
)

const (
	headingWeight = 3.0
	// frequencySaturation dampens repeated words: a word found this many times
	// contributes half of the possible body score.
	frequencySaturation = 1.5
	minStemLength       = 4
)

// stopWords are question words that say nothing about the topic.
var stopWords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "can": true, "do": true,
	"does": true, "for": true, "how": true, "i": true, "in": true, "is": true,
	"it": true, "my": true, "of": true, "on": true, "or": true, "the": true,
	"thx": true, "to": true, "use": true, "what": true, "when": true,
	"which": true, "with": true,
}

// suffixes are cut off to match word forms, such as "pagination" and
// "paginate". Longer ones come first.
var suffixes = []string{"ations", "ation", "ating", "ates", "ate", "ing", "ors", "or", "ed", "es", "e", "s"}

// indexedSection holds the word stems of a section.
type indexedSection struct {
	section Section
	heading map[string]int
	body    map[string]int
}

type scoredSection struct {
	section Section
	score   float64
}

// Search returns up to limit sections that match the words of query, best
// match first. Words that occur in few sections count more.
func (d *Document) Search(query string, limit int) []Section {
	terms := countStems(query)
	index := d.index()

	var matches []scoredSection
	for _, candidate := range index {
		if score := scoreSection(candidate, terms, index); score > 0 {
			matches = append(matches, scoredSection{section: candidate.section, score: score})
		}
	}

	slices.SortStableFunc(matches, func(left, right scoredSection) int {
		return cmp.Compare(right.score, left.score)
	})

	var sections []Section
	for _, match := range matches[:min(limit, len(matches))] {
		sections = append(sections, match.section)
	}

	return sections
}

func (d *Document) index() []indexedSection {
	index := make([]indexedSection, 0, len(d.sections))
	for _, section := range d.sections {
		index = append(index, indexedSection{
			section: section,
			heading: countStems(section.Path),
			body:    countStems(section.text),
		})
	}

	return index
}

func scoreSection(candidate indexedSection, terms map[string]int, index []indexedSection) float64 {
	score := 0.0

	for term := range terms {
		frequency := float64(candidate.body[term])
		relevance := frequency / (frequency + frequencySaturation)

		if candidate.heading[term] > 0 {
			relevance += headingWeight
		}

		score += relevance * rarity(term, index)
	}

	return score
}

// rarity weighs a term by how few sections contain it.
func rarity(term string, index []indexedSection) float64 {
	containing := 0
	for _, candidate := range index {
		if candidate.body[term] > 0 {
			containing++
		}
	}

	return math.Log(1 + float64(len(index))/float64(1+containing))
}

func countStems(text string) map[string]int {
	words := strings.FieldsFunc(strings.ToLower(text), func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsDigit(char)
	})

	stems := map[string]int{}
	for _, word := range words {
		if !stopWords[word] {
			stems[stem(word)]++
		}
	}

	return stems
}

func stem(word string) string {
	for _, suffix := range suffixes {
		base, hasSuffix := strings.CutSuffix(word, suffix)
		if hasSuffix && len(base) >= minStemLength {
			return base
		}
	}

	return word
}
