package config

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/go-thx/thx/internal/lint"
	"github.com/go-thx/thx/internal/lint/gomod"
	"github.com/go-thx/thx/internal/lint/rules"
	"github.com/go-thx/thx/internal/lint/rules/html"
	"github.com/go-thx/thx/internal/lint/rules/htmx"
)

// Resolver selects the rules for each file from the command line flags and the
// configuration file of the Go module the file belongs to.
type Resolver struct {
	flags   Settings
	modules *gomod.Finder
	// ruleSets caches one rule set per module root. Files outside a module
	// share the one under the empty root.
	ruleSets map[string]ruleSet
}

// NewResolver validates the flags, so a bad one fails even when no file is
// linted. Flags take precedence over configuration files.
func NewResolver(flags Settings) (*Resolver, error) {
	if _, err := newRuleSet(projectConfig{Settings: flags}); err != nil {
		return nil, err
	}

	return &Resolver{
		flags:    flags,
		modules:  gomod.NewFinder(),
		ruleSets: map[string]ruleSet{},
	}, nil
}

// RulesFor returns the rules that apply to the file at filePath.
func (r *Resolver) RulesFor(filePath string) ([]lint.Rule, error) {
	root := ""
	if module := r.modules.ForDir(filepath.Dir(filePath)); module != nil {
		root = module.Root
	}

	rulesOfModule, err := r.ruleSetFor(root)
	if err != nil {
		return nil, err
	}

	if root == "" {
		return rulesOfModule.rules, nil
	}

	relativePath, err := relativeSlashPath(root, filePath)
	if err != nil {
		return nil, err
	}

	return rulesOfModule.rulesFor(relativePath)
}

func (r *Resolver) ruleSetFor(root string) (ruleSet, error) {
	if cached, isCached := r.ruleSets[root]; isCached {
		return cached, nil
	}

	loaded, err := r.loadRuleSet(root)
	if err != nil {
		return ruleSet{}, err
	}

	r.ruleSets[root] = loaded

	return loaded, nil
}

func (r *Resolver) loadRuleSet(root string) (ruleSet, error) {
	flagsOnly := projectConfig{Settings: r.flags}
	if root == "" {
		return newRuleSet(flagsOnly)
	}

	configPath, err := findConfigFile(root)
	if err != nil {
		return ruleSet{}, fmt.Errorf("find config file: %w", err)
	}

	if configPath == "" {
		return newRuleSet(flagsOnly)
	}

	config, err := loadProjectConfig(configPath)
	if err != nil {
		return ruleSet{}, fmt.Errorf("load %s: %w", configPath, err)
	}

	config.Settings = config.replacedBy(r.flags)

	loaded, err := newRuleSet(config)
	if err != nil {
		return ruleSet{}, fmt.Errorf("apply %s: %w", configPath, err)
	}

	return loaded, nil
}

func relativeSlashPath(root, filePath string) (string, error) {
	absolutePath, err := filepath.Abs(filePath)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", filePath, err)
	}

	relativePath, err := filepath.Rel(root, absolutePath)
	if err != nil {
		return "", fmt.Errorf("locate %s in module %s: %w", filePath, root, err)
	}

	return filepath.ToSlash(relativePath), nil
}

// ruleSet holds the configured rules of one module.
type ruleSet struct {
	// rules are the enabled rules before any override.
	rules     []lint.Rule
	all       []lint.Rule
	disabled  []string
	overrides []Override
}

func newRuleSet(config projectConfig) (ruleSet, error) {
	options, err := ruleOptions(config.Settings)
	if err != nil {
		return ruleSet{}, err
	}

	all := rules.All(options)

	enabled, err := lint.SelectRules(all, config.Disable)
	if err != nil {
		return ruleSet{}, fmt.Errorf("disable rules: %w", err)
	}

	for index, override := range config.Overrides {
		if _, err := lint.SelectRules(all, override.Disable); err != nil {
			return ruleSet{}, fmt.Errorf("overrides[%d]: disable rules: %w", index, err)
		}
	}

	return ruleSet{rules: enabled, all: all, disabled: config.Disable, overrides: config.Overrides}, nil
}

func (s ruleSet) rulesFor(relativePath string) ([]lint.Rule, error) {
	disabled := slices.Clone(s.disabled)
	for _, override := range s.overrides {
		if override.matches(relativePath) {
			disabled = append(disabled, override.Disable...)
		}
	}

	if len(disabled) == len(s.disabled) {
		return s.rules, nil
	}

	selected, err := lint.SelectRules(s.all, disabled)
	if err != nil {
		return nil, fmt.Errorf("select rules for %s: %w", relativePath, err)
	}

	return selected, nil
}

func ruleOptions(settings Settings) (rules.Options, error) {
	if err := htmx.ValidateExtensions(settings.Extensions); err != nil {
		return rules.Options{}, fmt.Errorf("enable extensions: %w", err)
	}

	classes, err := loadClasses(settings.ClassesFrom)
	if err != nil {
		return rules.Options{}, fmt.Errorf("load classes: %w", err)
	}

	return rules.Options{
		Extensions:     settings.Extensions,
		DeniedElements: lowercased(settings.DenyElements),
		Classes:        classes,
	}, nil
}

func loadClasses(stylesheets []string) (html.ClassSet, error) {
	if len(stylesheets) == 0 {
		return html.ClassSet{}, nil
	}

	return html.LoadClassSet(stylesheets)
}

func lowercased(names []string) []string {
	lowercaseNames := make([]string, 0, len(names))
	for _, name := range names {
		lowercaseNames = append(lowercaseNames, strings.ToLower(name))
	}

	return lowercaseNames
}
