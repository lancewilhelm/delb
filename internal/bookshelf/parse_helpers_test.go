package bookshelf

import "testing"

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
