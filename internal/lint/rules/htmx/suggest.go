package htmx

import (
	"fmt"
	"strings"
)

// maxSuggestionDistanceRatio bounds how far a suggestion may be from the input,
// relative to the input length, so unrelated names are not proposed.
const maxSuggestionDistanceRatio = 3

// closestMatch returns the option with the smallest case-insensitive edit
// distance to input, if it is close enough to be a plausible typo.
func closestMatch(input string, options []string) (string, bool) {
	maxDistance := max(1, len(input)/maxSuggestionDistanceRatio)
	lowerInput := strings.ToLower(input)

	bestOption := ""
	bestDistance := maxDistance + 1
	for _, option := range options {
		distance := editDistance(lowerInput, strings.ToLower(option))
		if distance < bestDistance {
			bestOption = option
			bestDistance = distance
		}
	}

	return bestOption, bestOption != ""
}

// editDistance is the Levenshtein distance between two strings.
func editDistance(source, target string) int {
	previousRow := make([]int, len(target)+1)
	for column := range previousRow {
		previousRow[column] = column
	}

	for row := 1; row <= len(source); row++ {
		currentRow := make([]int, len(target)+1)
		currentRow[0] = row

		for column := 1; column <= len(target); column++ {
			substitutionCost := 1
			if source[row-1] == target[column-1] {
				substitutionCost = 0
			}

			currentRow[column] = min(
				previousRow[column]+1,
				currentRow[column-1]+1,
				previousRow[column-1]+substitutionCost,
			)
		}

		previousRow = currentRow
	}

	return previousRow[len(target)]
}

func withSuggestion(message, input string, options []string) string {
	if suggestion, hasSuggestion := closestMatch(input, options); hasSuggestion {
		return fmt.Sprintf("%s (did you mean %q?)", message, suggestion)
	}

	return message
}
