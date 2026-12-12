package spines

import (
	"encoding/json"
	"testing"
)

func TestParseMiniCoverSettings(t *testing.T) {
	parse := func(raw string) (*MiniCoverSettings, bool) {
		var v any
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			t.Fatal(err)
		}
		return ParseMiniCoverSettings(v)
	}

	if got, ok := parse(`{}`); !ok || *got != DefaultMiniCoverSettings() {
		t.Fatalf("empty object = %+v %v, want defaults", got, ok)
	}
	want := MiniCoverSettings{SpineSource: "plain", SpineFit: "stretch", SpineOffset: -0.12, BackStyle: "blur", Orientation: "rtl", Resolution: "standard", BleedMm: 2, FoldMarks: false, TrimMarks: true}
	got, ok := parse(`{"spineSource":"plain","spineFit":"stretch","spineOffset":-0.123,"backStyle":"blur","orientation":"rtl","resolution":"standard","bleedMm":2,"foldMarks":false,"trimMarks":true,"extra":1}`)
	if !ok || *got != want {
		t.Fatalf("full object = %+v %v, want %+v", got, ok, want)
	}

	for _, raw := range []string{
		`null`, `[]`, `"book"`,
		`{"spineSource":"cover"}`, `{"spineSource":1}`,
		`{"spineFit":"fill"}`, `{"spineFit":null}`,
		`{"spineOffset":1.5}`, `{"spineOffset":"0"}`,
		`{"backStyle":"gradient"}`, `{"orientation":"ttb"}`, `{"resolution":"low"}`,
		`{"bleedMm":3}`, `{"bleedMm":1.5}`, `{"bleedMm":"1"}`,
		`{"foldMarks":"true"}`, `{"trimMarks":0}`,
	} {
		if got, ok := parse(raw); ok || got != nil {
			t.Errorf("%s = %+v %v, want rejected", raw, got, ok)
		}
	}
}
