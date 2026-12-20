package parser_test

import (
	"strings"
	"testing"

	"receiver/parser"
)

// Email seperti yang dikirim SendGrid (x.ai/SpaceXSI): body text/html dengan
// charset="iso-8859-1" dan base64. Dulu gagal dengan `message: unhandled charset "iso-8859-1"`.
func TestParseEmailHandlesISO88591Body(t *testing.T) {
	// "<html><body>Kode 609-650. Café</body></html>" di-encode latin-1 lalu base64
	// (karakter é = byte 0xE9).
	raw := "From: noreply@em7846.x.ai\r\n" +
		"To: elangindah49@tokoinaja.my.id\r\n" +
		"Subject: Grok confirmation code: 609-650\r\n" +
		"Content-Type: text/html; charset=\"iso-8859-1\"\r\n" +
		"Content-Transfer-Encoding: base64\r\n" +
		"\r\n" +
		"PGh0bWw+PGJvZHk+S29kZSA2MDktNjUwLiBDYWbpPC9ib2R5PjwvaHRtbD4=\r\n"

	parsed, err := parser.ParseEmail(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseEmail: %v", err)
	}
	if !strings.Contains(parsed.HtmlBody, "Kode 609-650") {
		t.Fatalf("HtmlBody = %q", parsed.HtmlBody)
	}
	// Byte 0xE9 (latin-1) harus dikonversi menjadi é UTF-8 (0xC3 0xA9).
	if !strings.Contains(parsed.HtmlBody, "Café") {
		t.Fatalf("karakter latin-1 tidak dikonversi: %q", parsed.HtmlBody)
	}
}
