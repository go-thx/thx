package main

import (
	"strings"
	"testing"
)

func TestReadHookInput(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantActive bool
		wantError  bool
	}{
		{name: "first stop", input: `{"hook_event_name": "Stop", "stop_hook_active": false}`},
		{name: "stop after a block", input: `{"hook_event_name": "Stop", "stop_hook_active": true}`, wantActive: true},
		{name: "other event", input: `{"hook_event_name": "PostToolUse", "tool_name": "Edit"}`},
		{name: "no input", input: ""},
		{name: "malformed input", input: "{", wantError: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input, err := readHookInput(strings.NewReader(test.input))
			if (err != nil) != test.wantError {
				t.Fatalf("got error %v, want error %t", err, test.wantError)
			}

			if input.StopHookActive != test.wantActive {
				t.Errorf("got active %t, want %t", input.StopHookActive, test.wantActive)
			}
		})
	}
}

func TestReportErrorExitCodes(t *testing.T) {
	if got := reportError(errFindings); got != exitFailure {
		t.Errorf("findings: got exit code %d, want %d", got, exitFailure)
	}

	if got := reportError(errBlockingFindings); got != exitHookBlock {
		t.Errorf("blocking findings: got exit code %d, want %d", got, exitHookBlock)
	}
}
