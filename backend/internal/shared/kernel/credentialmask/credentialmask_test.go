// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package credentialmask

import "testing"

// Built by concatenation so the fixture is not itself a scannable secret.
var stripeSecret = "sk_" + "live_51H8xN2eZvKYlo2CFAKEfakefake0000"

func TestMaskTextMasksEveryCredentialShapeAndKeepsTheLabel(t *testing.T) {
	for name, tc := range map[string]struct{ text, want string }{
		"password":           {"password: hunter2secret", "password: [masked]"},
		"passwort":           {"Passwort: Quokka7", "Passwort: [masked]"},
		"kennwort":           {"Kennwort = Quokka7", "Kennwort = [masked]"},
		"pin":                {"PIN: 4711", "PIN: [masked]"},
		"bracket in value":   {"password: ab[cd1234", "password: [masked]"},
		"quoted passphrase":  {`password: "correct horse battery staple" ok`, `password: "[masked]" ok`},
		"single-quoted":      {"pwd='correct horse'", "pwd='[masked]'"},
		"passphrase to eol":  {"Passwort: correct horse battery\nBis bald", "Passwort: [masked]\nBis bald"},
		"secret value":       {"Secret: s3cr3t-Value9 thanks", "Secret: [masked] thanks"},
		"api key value":      {"API key: abc123def456", "API key: [masked]"},
		"api key, letters":   {"API key: abcdefghijkl", "API key: [masked]"},
		"client secret":      {"client secret: abcdwxyz", "client secret: [masked]"},
		"secret_key":         {"secret_key=abcd", "secret_key=[masked]"},
		"unclosed quote":     {"password: \"hunter two\nnext", "password: \"[masked]\nnext"},
		"unclosed single":    {"Passwort: 'it is mine\nnext", "Passwort: '[masked]\nnext"},
		"prose secret":       {"The secret: preparation wins deals", "The secret: preparation wins deals"},
		"prose token":        {"Token: unit economics", "Token: unit economics"},
		"short token":        {"Token: ab12", "Token: ab12"},
		"value that is [x":   {"password: [hunter2]", "password: [masked]"},
		"pin code":           {"PIN-Code: 4711", "PIN-Code: [masked]"},
		"passcode":           {"Passcode: 993311", "Passcode: [masked]"},
		"token":              {"Token: abcd1234efgh", "Token: [masked]"},
		"label line, value":  {"Your access\nPassword:\n  Quokka7\nthanks", "Your access\nPassword:\n  [masked]\nthanks"},
		"login above":        {"Login: anna.portal\nPassword: Quokka7", "Login: [masked]\nPassword: [masked]"},
		"user above, crlf":   {"Benutzer: anna\r\nKennwort: Quokka7\r\n", "Benutzer: [masked]\r\nKennwort: [masked]\r\n"},
		"url userinfo":       {"postgres://svc:S3cr3tPass@db.internal:5432/prod", "postgres://svc:[masked]@db.internal:5432/prod"},
		"vendor key":         {"use " + stripeSecret + " now", "use [masked] now"},
		"github token":       {"ghp_16C7e42F292c6912E7710c838347Ae178B4a", "[masked]"},
		"aws access key":     {"id AKIAIOSFODNN7EXAMPLE here", "id [masked] here"},
		"jwt":                {"eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U", "[masked]"},
		"pem block":          {"key:\n-----BEGIN PRIVATE KEY-----\nMIIEow\n-----END PRIVATE KEY-----\nbye", "key:\n[masked]\nbye"},
		"prose about it":     {"Reset your password via the portal.", "Reset your password via the portal."},
		"heading over prose": {"Password\nClick the link below to choose one.", "Password\nClick the link below to choose one."},
		"login without pair": {"Login: anna.portal\nSee you soon", "Login: anna.portal\nSee you soon"},
		"a word with pin":    {"Spin: 4711", "Spin: 4711"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := MaskText(tc.text); got != tc.want {
				t.Errorf("MaskText(%q) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}

// No rule finds a masked value again, so a second pass over stored text changes
// nothing and reports nothing.
func TestMaskedTextMasksToItself(t *testing.T) {
	text := "Login: anna\nPasswort: Quokka7\nPassword:\nQuokka8\nToken: abcd1234\npwd: ab[cd1234\npassword: \"correct horse\"\nPIN: 47 11\npassword: \"open quote\nAPI key: abcdefghijkl\nhttps://u:pw12@h.example/ " + stripeSecret
	once := MaskText(text)
	twice, found := Replace([]byte(once), Text, func(string) string { return Marker })
	if string(twice) != once || len(found) != 0 {
		t.Errorf("a second pass found %v in masked text:\nonce  %q\ntwice %q", found, once, twice)
	}
}

// The JSON lane reads an encoded document. A "pin" or "token" key there is the
// payload's own, so only the shared rules apply.
func TestTheJSONLaneSkipsTheTextOnlyRules(t *testing.T) {
	marker := func(kind string) string { return "<" + kind + ">" }
	for name, tc := range map[string]struct{ text, want string }{
		"pin key":       {`{"pin": true}`, `{"pin": true}`},
		"token key":     {`{"token": "abcd1234"}`, `{"token": "abcd1234"}`},
		"password key":  {`{"password": "hunter2"}`, `{"password": "<credential_assignment>"}`},
		"bracket value": {`{"content": "password: ab[cd1234"}`, `{"content": "password: <credential_assignment>"}`},
		"escaped break": {`"Password:\nQuokka7"`, `"Password:\nQuokka7"`},
	} {
		t.Run(name, func(t *testing.T) {
			if got, _ := Replace([]byte(tc.text), JSON, marker); string(got) != tc.want {
				t.Errorf("Replace(%q, JSON) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}

// A Kelvin sign is no ASCII word character. A key label spelled with one starts
// a match after "api", and that match has no \b when matched on its own.
func TestAKelvinSignLabelInsideAWordIsMasked(t *testing.T) {
	if got := MaskText("apiKey: Quokka7-x9!"); got != "apiKey: [masked]" {
		t.Errorf("MaskText = %q, want the value masked", got)
	}
}

func TestBookingLinksKeepTheRouteWithoutGuestControl(t *testing.T) {
	const input = `{"mail":"https://app.example/#/book/manage-Ab_12-C, /#/book/proposal-x_y and /#/book/public, %2F%23%2Fbook%2Fmanage-Abcd, \/#\/book\/proposal-Abcd"}`
	const want = `{"mail":"https://app.example/#/book/manage-[masked], /#/book/proposal-[masked] and /#/book/public, %2F%23%2Fbook%2Fmanage-[masked], \/#\/book\/proposal-[masked]"}`
	for _, lane := range []Lane{Text, JSON} {
		got, kinds := Replace([]byte(input), lane, func(string) string { return Marker })
		if string(got) != want || len(kinds) != 4 || MaskText(string(got)) != want {
			t.Fatalf("lane %d: %q, kinds %v", lane, got, kinds)
		}
	}
}

func TestSigningLinksProtectTheDocumentAfterMasking(t *testing.T) {
	for _, route := range []string{"https://app.hellosign.com/t/", "https://na1.docusign.net/Signing/EmailStart.aspx?", "https://gateway.example/?url=https%3A%2F%2Fapp.hellosign.com%2Ft%2F"} {
		input := route + "test-token?view=private&user=first"
		masked := MaskText(input)
		if masked != route+Marker || !ContainsSigningLink(masked) || MaskText(masked) != masked {
			t.Fatalf("unsafe link %q", masked)
		}
	}
	for _, ordinary := range []string{"https://app.hellosign.com.example/t/test", "https://docusign.net/support", "a signed NDA"} {
		if ContainsSigningLink(ordinary) || MaskText(ordinary) != ordinary {
			t.Fatalf("ordinary text changed: %q", ordinary)
		}
	}
}

func TestSigningTokenEndsAtTheJSONField(t *testing.T) {
	const input = `{"body":"https:\/\/eu.docusign.net\/Signing\/EmailStart.aspx?a=one\u0026b=two\nnext","keep":true}`
	const want = `{"body":"https:\/\/eu.docusign.net\/Signing\/EmailStart.aspx?[masked]\nnext","keep":true}`
	got, kinds := Replace([]byte(input), JSON, func(string) string { return Marker })
	if string(got) != want || len(kinds) != 1 {
		t.Fatalf("wrong boundary %s", got)
	}
}
