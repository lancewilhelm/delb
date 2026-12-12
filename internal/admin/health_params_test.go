package admin

import (
	"encoding/json"
	"testing"
)

func TestNormalizeIntParamAcceptsNumbersAndNumericStrings(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want int
	}{
		{"", 20},
		{"null", 20},
		{" null ", 20},
		{"7", 7},
		{"7.9", 7},
		{"-3", 0},
		{"500", 100},
		{`"12"`, 12},
		{`" 12.5 "`, 12},
		{`""`, 0},
		{`"abc"`, 20},
		{"true", 20},
		{"{}", 20},
	} {
		if got := normalizeIntParam(json.RawMessage(tc.raw), 20, 0, 100); got != tc.want {
			t.Errorf("normalizeIntParam(%q) = %d, want %d", tc.raw, got, tc.want)
		}
	}
}
