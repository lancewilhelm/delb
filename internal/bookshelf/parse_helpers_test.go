package bookshelf

import (
	"encoding/json"
	"testing"
)

func TestRawHasVersion2(t *testing.T) {
	cases := map[string]bool{
		``:                             false,
		`null`:                         false,
		`[]`:                           false,
		`{}`:                           false,
		`{"version":null}`:             false,
		`{"version":"2"}`:              false,
		`{"version":1}`:                false,
		`{"version":2.5}`:              false,
		`{"version":2}`:                true,
		`{"version":2.0,"x":[1]}`:      true,
		`{"version":2`:                 false,
		`{"bookcases":[],"version":3}`: false,
	}
	for raw, want := range cases {
		if got := RawHasVersion2([]byte(raw)); got != want {
			t.Errorf("RawHasVersion2(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestParseSafeNonNegInt(t *testing.T) {
	type result struct {
		n  int
		ok bool
	}
	cases := map[string]result{
		``:                 {0, false},
		`null`:             {0, false},
		`"3"`:              {0, false},
		`-1`:               {0, false},
		`1.5`:              {0, false},
		`0`:                {0, true},
		`42`:               {42, true},
		`9007199254740991`: {9007199254740991, true},
		`9007199254740992`: {0, false},
		`1e400`:            {0, false},
		`{`:                {0, false},
	}
	for raw, want := range cases {
		n, ok := parseSafeNonNegInt([]byte(raw))
		if (result{n, ok}) != want {
			t.Errorf("parseSafeNonNegInt(%q) = (%d, %v), want (%d, %v)", raw, n, ok, want.n, want.ok)
		}
	}
}

func TestParsePlacement(t *testing.T) {
	base := `"caseId":"c","shelfId":"s","stackId":"k","x":4,"horizontal":true,"order":1`
	cases := map[string]string{
		``:                       `null`,
		`null`:                   `null`,
		`[]`:                     `null`,
		`{"caseId":"c"}`:         `null`,
		`{` + base + `}`:         `{"caseId":"c","shelfId":"s","stackId":"k","x":4,"horizontal":true,"order":1}`,
		`{` + base + `,"x":1.5}`: `null`,
		`{` + base + `,"bookX":7,"width":30.9,"height":-2.5,"dormant":false}`:   `{"caseId":"c","shelfId":"s","stackId":"k","x":4,"bookX":7,"horizontal":true,"order":1,"width":30,"height":-2,"dormant":false}`,
		`{` + base + `,"bookX":7.5,"width":"30","height":null,"dormant":"yes"}`: `{"caseId":"c","shelfId":"s","stackId":"k","x":4,"horizontal":true,"order":1}`,
		`{` + base + `,"bookX":null,"width":null,"dormant":null}`:               `{"caseId":"c","shelfId":"s","stackId":"k","x":4,"horizontal":true,"order":1}`,
	}
	for raw, want := range cases {
		got, err := json.Marshal(ParsePlacement([]byte(raw)))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("ParsePlacement(%q) = %s, want %s", raw, got, want)
		}
	}
}
