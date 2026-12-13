package thx

import (
	"testing"

	"github.com/go-thx/thx/internal/lint"
	"github.com/go-thx/thx/internal/lint/routetable"
)

func TestFieldCheckFor(t *testing.T) {
	queryKeys := &routetable.Keys{}
	formKeys := &routetable.Keys{}

	tests := []struct {
		method       string
		wantKeys     *routetable.Keys
		wantSeverity lint.Severity
		wantChecked  bool
	}{
		{method: methodPost, wantKeys: formKeys, wantSeverity: lint.SeverityError, wantChecked: true},
		{method: methodPut, wantKeys: formKeys, wantSeverity: lint.SeverityError, wantChecked: true},
		{method: methodPatch, wantKeys: formKeys, wantSeverity: lint.SeverityError, wantChecked: true},
		{method: methodGet, wantKeys: queryKeys, wantSeverity: lint.SeverityWarning, wantChecked: true},
		{method: methodDelete, wantKeys: queryKeys, wantSeverity: lint.SeverityWarning, wantChecked: true},
		{method: methodSSE, wantChecked: false},
	}

	for _, test := range tests {
		t.Run(test.method, func(t *testing.T) {
			route := routetable.Route{Method: test.method, Query: queryKeys, Form: formKeys}

			check, isChecked := fieldCheckFor(route)
			if isChecked != test.wantChecked {
				t.Fatalf("checked = %v, want %v", isChecked, test.wantChecked)
			}

			if !isChecked {
				return
			}

			if check.keys != test.wantKeys || check.severity != test.wantSeverity {
				t.Errorf("got keys %p severity %v, want keys %p severity %v", check.keys, check.severity, test.wantKeys, test.wantSeverity)
			}
		})
	}
}
