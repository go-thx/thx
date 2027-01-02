package lint

import (
	"encoding/json"
	"fmt"
	"io"
)

// FileDiagnostics groups diagnostics produced for one file.
type FileDiagnostics struct {
	File  string
	Diags []Diagnostic
}

// Format selects how diagnostics are written.
type Format string

const (
	FormatText Format = "text"
	FormatJSON Format = "json"
	// FormatClaudeHook reports to Claude Code when thx lint runs as its hook.
	FormatClaudeHook Format = "claude-hook"
)

// ParseFormat validates a user-supplied format name.
func ParseFormat(name string) (Format, error) {
	format := Format(name)

	switch format {
	case FormatText, FormatJSON, FormatClaudeHook:
		return format, nil
	default:
		return "", fmt.Errorf("unknown format %q (want %s, %s or %s)", name, FormatText, FormatJSON, FormatClaudeHook)
	}
}

// Print writes all diagnostics in the given format.
func Print(w io.Writer, format Format, results []FileDiagnostics) error {
	if format == FormatJSON {
		return printJSON(w, results)
	}

	return printText(w, results)
}

// CountErrors returns the number of error-severity diagnostics.
func CountErrors(results []FileDiagnostics) int {
	errorCount := 0

	for _, result := range results {
		for _, diagnostic := range result.Diags {
			if diagnostic.Severity == SeverityError {
				errorCount++
			}
		}
	}

	return errorCount
}

// printText writes diagnostics in a gcc-style "file:line:col: severity: msg"
// format with 1-based positions.
func printText(w io.Writer, results []FileDiagnostics) error {
	for _, result := range results {
		for _, diagnostic := range result.Diags {
			_, err := fmt.Fprintf(w, "%s:%d:%d: %s: %s (%s)\n",
				result.File, diagnostic.Range.From.Line+1, diagnostic.Range.From.Col+1,
				diagnostic.Severity, diagnostic.Message, diagnostic.Rule)
			if err != nil {
				return fmt.Errorf("write diagnostic: %w", err)
			}
		}
	}

	return nil
}

type jsonDiagnostic struct {
	File     string `json:"file"`
	Line     uint32 `json:"line"`
	Col      uint32 `json:"col"`
	EndLine  uint32 `json:"endLine"`
	EndCol   uint32 `json:"endCol"`
	Severity string `json:"severity"`
	Rule     string `json:"rule"`
	Message  string `json:"message"`
}

// printJSON writes one JSON array of diagnostics with 1-based positions. An
// empty run produces [] rather than null.
func printJSON(w io.Writer, results []FileDiagnostics) error {
	diagnostics := []jsonDiagnostic{}

	for _, result := range results {
		for _, diagnostic := range result.Diags {
			diagnostics = append(diagnostics, jsonDiagnostic{
				File:     result.File,
				Line:     diagnostic.Range.From.Line + 1,
				Col:      diagnostic.Range.From.Col + 1,
				EndLine:  diagnostic.Range.To.Line + 1,
				EndCol:   diagnostic.Range.To.Col + 1,
				Severity: diagnostic.Severity.String(),
				Rule:     diagnostic.Rule,
				Message:  diagnostic.Message,
			})
		}
	}

	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(diagnostics); err != nil {
		return fmt.Errorf("encode diagnostics: %w", err)
	}

	return nil
}
