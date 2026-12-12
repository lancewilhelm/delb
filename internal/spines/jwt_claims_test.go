package spines

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func testJWT(t *testing.T, payload any) string {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return "header." + base64.RawURLEncoding.EncodeToString(raw) + ".sig"
}

func TestAccountHeadersFromJWT(t *testing.T) {
	cases := []struct {
		name  string
		token string
		want  map[string]string
	}{
		{"not a JWT", "tok-access", nil},
		{"payload is not base64", "header.@@@.sig", nil},
		{"payload is not an object", testJWT(t, []string{"a"}), nil},
		{"no auth claim", testJWT(t, map[string]any{"exp": 1}), nil},
		{"compute residency", testJWT(t, map[string]any{"https://api.openai.com/auth": map[string]any{
			"chatgpt_account_id": "acct-1", "chatgpt_compute_residency": "us",
		}}), map[string]string{"ChatGPT-Account-ID": "acct-1", "x-openai-internal-codex-residency": "us"}},
		{"data residency wins", testJWT(t, map[string]any{"https://api.openai.com/auth": map[string]any{
			"chatgpt_data_residency": "eu", "chatgpt_compute_residency": "us",
		}}), map[string]string{"x-openai-internal-codex-residency": "eu"}},
	}
	for _, tc := range cases {
		if got := accountHeadersFromJWT(tc.token); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: accountHeadersFromJWT = %#v, want %#v", tc.name, got, tc.want)
		}
	}
}

func TestParseOAuthTokensExpiry(t *testing.T) {
	soon := time.Now().Add(10 * time.Minute).Unix()
	body, _ := json.Marshal(map[string]any{
		"access_token": testJWT(t, map[string]any{"exp": soon}), "refresh_token": "r", "expires_in": 3600,
	})
	tokens, err := parseOAuthTokens(body, "")
	if err != nil || tokens.ExpiresAt != soon*1000 {
		t.Fatalf("JWT exp should narrow expiry: got %+v err=%v, want %d", tokens, err, soon*1000)
	}

	late := time.Now().Add(24 * time.Hour).Unix()
	before := time.Now().UTC().UnixMilli()
	body, _ = json.Marshal(map[string]any{
		"access_token": testJWT(t, map[string]any{"exp": late}), "expires_in": -5,
	})
	tokens, err = parseOAuthTokens(body, "keep")
	after := time.Now().UTC().UnixMilli()
	if err != nil || tokens.RefreshToken != "keep" || tokens.ExpiresAt < before || tokens.ExpiresAt > after {
		t.Fatalf("negative expires_in should clamp to now: got %+v err=%v", tokens, err)
	}
}
