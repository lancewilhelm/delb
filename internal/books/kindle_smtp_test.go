package books_test

import (
	"strings"
	"testing"

	"github.com/lancewilhelm/delb/internal/kindle"
	"github.com/lancewilhelm/delb/internal/kindle/googletest"
)

func TestAdminCanSwitchKindleDeliveryWithoutDisconnectingGmail(t *testing.T) {
	t.Setenv("DELB_KINDLE_SMTP_HOST", "environment-relay.example.invalid")
	t.Setenv("DELB_KINDLE_SMTP_PORT", "587")
	t.Setenv("DELB_KINDLE_FROM", "environment@example.invalid")
	t.Setenv("DELB_KINDLE_SMTP_USER", "")
	t.Setenv("DELB_KINDLE_SMTP_PASSWORD", "")
	t.Setenv("DELB_KINDLE_MAX_ATTACHMENT_MIB", "17")
	relay, err := kindle.LoadSMTP()
	if err != nil {
		t.Fatal(err)
	}
	google := googletest.New(t)
	reader := buildKindleSite(t, relay, google.URL)
	admin := reader.account("admin@example.invalid", "admin")
	origin := reader.server.URL
	const route = "/api/settings/admin/kindle-smtp"
	const password = "test-only-smtp-password"
	const form = `{"host":"smtp.example.invalid","port":587,"from":"smtp@example.invalid","username":"relay-user","password":"` + password + `","maxAttachmentMiB":19}`

	// A Reader cannot read or mutate the shared SMTP setup.
	reader.do("GET", route, "", "", "", "", 403)
	reader.do("PUT", route, "application/json", form, origin, "", 403)
	reader.do("PUT", route+"/preference", "application/json", `{"preferSMTP":true}`, origin, "", 403)
	reader.do("DELETE", route, "", "", origin, "", 403)
	admin.do("PUT", route, "application/json", form, "https://untrusted.example.invalid", "", 403)
	admin.do("PUT", route+"/preference", "application/json", `{}`, origin, "", 400)

	callback := admin.startGmail(gmailConnect)
	admin.do("GET", callback, "", "", "", "", 303)
	assertSender := func(wantKind, wantAddress string, wantMiB int64) {
		t.Helper()
		got := reader.availability()
		if got.Sender != wantKind || got.SenderAddress != wantAddress || got.MaxAttachmentBytes != wantMiB<<20 {
			t.Fatalf("reader availability = %+v, want %s from %s (%d MiB)", got, wantKind, wantAddress, wantMiB)
		}
	}
	assertSender("gmail", "books@example.invalid", 23)

	_, raw := admin.do("PUT", route, "application/json", form, origin, "", 200)
	if strings.Contains(raw, password) || !strings.Contains(raw, `"passwordSaved":true`) {
		t.Fatal("save response exposed the password or omitted the saved status")
	}
	var stored string
	if err := admin.db.QueryRow(`SELECT value FROM global_secrets WHERE id = 'kindleSMTP'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, password) {
		t.Fatal("SMTP password stored in plaintext")
	}
	assertSender("smtp", "smtp@example.invalid", 19)

	blank := strings.Replace(form, password, "", 1)
	admin.do("PUT", route, "application/json", blank, origin, "", 200)
	admin.do("PUT", route, "application/json", strings.Replace(blank, "smtp.example.invalid", "other.example.invalid", 1), origin, "", 400)
	if err := admin.db.QueryRow(`SELECT value FROM global_secrets WHERE id = 'kindleSMTP'`).Scan(&stored); err != nil || !strings.Contains(stored, "smtp.example.invalid") {
		t.Fatalf("failed save changed the relay: %v", err)
	}
	admin.do("PUT", route+"/preference", "application/json", `{"preferSMTP":false}`, origin, "", 200)
	assertSender("gmail", "books@example.invalid", 23)
	admin.do("PUT", route+"/preference", "application/json", `{"preferSMTP":true}`, origin, "", 200)
	assertSender("smtp", "smtp@example.invalid", 19)
	admin.do("DELETE", route, "", "", origin, "", 200)
	assertSender("smtp", "environment@example.invalid", 17)
	if !admin.gmailStatus().Connected {
		t.Fatal("switching the active sender disconnected Gmail")
	}
}
