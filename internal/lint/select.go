package lint

import (
	"fmt"
	"slices"
	"strings"
)

// SelectRules returns all rules except the disabled ones. Unknown names are an
// error so a typo in -disable does not silently leave a rule enabled.
func SelectRules(rules []Rule, disabledNames []string) ([]Rule, error) {
	isDisabled := make(map[string]bool, len(disabledNames))
	for _, name := range disabledNames {
		isDisabled[name] = true
	}

	if unknownNames := unknownRuleNames(rules, disabledNames); len(unknownNames) > 0 {
		return nil, fmt.Errorf("unknown rules: %s", strings.Join(unknownNames, ", "))
	}

	var selected []Rule
	for _, rule := range rules {
		if !isDisabled[rule.Name()] {
			selected = append(selected, rule)
		}
	}

	return selected, nil
}

func unknownRuleNames(rules []Rule, names []string) []string {
	isKnown := make(map[string]bool, len(rules))
	for _, rule := range rules {
		isKnown[rule.Name()] = true
	}

	var unknownNames []string
	for _, name := range names {
		if !isKnown[name] {
			unknownNames = append(unknownNames, name)
		}
	}

	slices.Sort(unknownNames)

	return unknownNames
}
