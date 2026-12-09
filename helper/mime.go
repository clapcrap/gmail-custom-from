package main

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/mail"
	"strings"
	"time"
)

// buildMessage renders an RFC 5322 message. Bcc recipients are returned in
// the envelope recipient list but never written into the headers.
func buildMessage(profile Profile, msg Message, date time.Time, loc *localizer) (data []byte, envelopeFrom string, recipients []string, err error) {
	if err := validateProfile(profile, loc); err != nil {
		return nil, "", nil, err
	}
	fromAddr, err := mail.ParseAddress(profile.FromAddress)
	if err != nil {
		return nil, "", nil, loc.errf("helper.fromInvalid", profile.FromAddress)
	}
	envelopeFrom = fromAddr.Address

	to, err := parseAddressEntries(msg.To, loc)
	if err != nil {
		return nil, "", nil, loc.errf("helper.recipientFieldError", "To", err)
	}
	cc, err := parseAddressEntries(msg.Cc, loc)
	if err != nil {
		return nil, "", nil, loc.errf("helper.recipientFieldError", "Cc", err)
	}
	bcc, err := parseAddressEntries(msg.Bcc, loc)
	if err != nil {
		return nil, "", nil, loc.errf("helper.recipientFieldError", "Bcc", err)
	}
	if len(to)+len(cc)+len(bcc) == 0 {
		return nil, "", nil, loc.errf("helper.noRecipients")
	}
	for _, list := range [][]*mail.Address{to, cc, bcc} {
		for _, a := range list {
			recipients = append(recipients, a.Address)
		}
	}

	if strings.ContainsAny(msg.Subject, "\r\n") {
		return nil, "", nil, loc.errf("helper.subjectNewline")
	}
	displayName := strings.TrimSpace(profile.DisplayName)
	if strings.ContainsAny(displayName, "\r\n") {
		return nil, "", nil, loc.errf("helper.displayNameNewline")
	}

	var b strings.Builder
	b.WriteString("From: " + formatAddress(displayName, envelopeFrom) + "\r\n")
	if len(to) > 0 {
		b.WriteString("To: " + formatAddressList(to) + "\r\n")
	}
	if len(cc) > 0 {
		b.WriteString("Cc: " + formatAddressList(cc) + "\r\n")
	}
	// Bcc is intentionally not written as a header.
	b.WriteString("Subject: " + encodeHeaderText(msg.Subject) + "\r\n")
	b.WriteString("Date: " + date.Format("Mon, 02 Jan 2006 15:04:05 -0700") + "\r\n")
	b.WriteString("Message-ID: " + newMessageID(envelopeFrom) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("X-Mailer: GmailCustomFrom/" + version + "\r\n")

	text := normalizeCRLF(msg.Text)
	html := normalizeCRLF(msg.HTML)

	switch {
	case text != "" && html != "":
		boundary := newBoundary()
		b.WriteString("Content-Type: multipart/alternative; boundary=\"" + boundary + "\"\r\n")
		b.WriteString("\r\n")
		b.WriteString("This is a multi-part message in MIME format.\r\n")
		writePart(&b, boundary, "text/plain; charset=UTF-8", text)
		writePart(&b, boundary, "text/html; charset=UTF-8", html)
		b.WriteString("--" + boundary + "--\r\n")
	case html != "":
		b.WriteString("Content-Type: text/html; charset=UTF-8\r\n")
		b.WriteString("Content-Transfer-Encoding: base64\r\n")
		b.WriteString("\r\n")
		b.WriteString(base64Wrap(html))
	default:
		b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
		b.WriteString("Content-Transfer-Encoding: base64\r\n")
		b.WriteString("\r\n")
		b.WriteString(base64Wrap(text))
	}

	return []byte(b.String()), envelopeFrom, recipients, nil
}

func validateProfile(p Profile, loc *localizer) error {
	if strings.TrimSpace(p.FromAddress) == "" {
		return loc.errf("helper.fromNotSet")
	}
	if strings.TrimSpace(p.SMTPHost) == "" {
		return loc.errf("helper.smtpHostNotSet")
	}
	if p.Port < 1 || p.Port > 65535 {
		return loc.errf("helper.portInvalid", p.Port)
	}
	switch p.Security {
	case "ssl", "starttls":
	case "none":
		// Only for local tests; the extension UI never offers this.
	default:
		return loc.errf("helper.securityInvalid", p.Security)
	}
	if strings.TrimSpace(p.Username) == "" {
		return loc.errf("helper.usernameNotSet")
	}
	if strings.ContainsAny(p.SMTPHost+p.Username+p.FromAddress, "\r\n") {
		return loc.errf("helper.profileNewline")
	}
	return nil
}

func parseAddressEntries(entries []string, loc *localizer) ([]*mail.Address, error) {
	var out []*mail.Address
	for _, e := range entries {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		if strings.ContainsAny(e, "\r\n") {
			return nil, loc.errf("helper.addressNewline")
		}
		list, err := mail.ParseAddressList(e)
		if err != nil {
			return nil, loc.errf("helper.addressUnparsable", e)
		}
		out = append(out, list...)
	}
	return out, nil
}

func formatAddress(name, addr string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return addr
	}
	if isASCII(name) && !strings.ContainsAny(name, `"<>()[]:;@\,."`) {
		return name + " <" + addr + ">"
	}
	if isASCII(name) {
		return "\"" + strings.ReplaceAll(strings.ReplaceAll(name, `\`, `\\`), `"`, `\"`) + "\" <" + addr + ">"
	}
	return encodeHeaderText(name) + " <" + addr + ">"
}

func formatAddressList(list []*mail.Address) string {
	parts := make([]string, len(list))
	for i, a := range list {
		parts[i] = formatAddress(a.Name, a.Address)
	}
	return strings.Join(parts, ", ")
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// encodeHeaderText encodes non-ASCII header text as RFC 2047 encoded-words
// (UTF-8, B encoding), folded so each word stays within 75 characters.
func encodeHeaderText(s string) string {
	if isASCII(s) {
		return s
	}
	var words []string
	var chunk []byte
	flush := func() {
		if len(chunk) > 0 {
			words = append(words, "=?UTF-8?B?"+base64.StdEncoding.EncodeToString(chunk)+"?=")
			chunk = nil
		}
	}
	for _, r := range s {
		rb := []byte(string(r))
		// 45 bytes -> 60 base64 chars + 12 overhead = 72 <= 75.
		if len(chunk)+len(rb) > 45 {
			flush()
		}
		chunk = append(chunk, rb...)
	}
	flush()
	return strings.Join(words, "\r\n ")
}

func normalizeCRLF(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.ReplaceAll(s, "\n", "\r\n")
}

func base64Wrap(s string) string {
	enc := base64.StdEncoding.EncodeToString([]byte(s))
	var b strings.Builder
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc + "\r\n")
	return b.String()
}

func writePart(b *strings.Builder, boundary, contentType, body string) {
	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: " + contentType + "\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n")
	b.WriteString("\r\n")
	b.WriteString(base64Wrap(body))
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		// crypto/rand failure is practically impossible; fall back to time.
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("%x", buf)
}

func newBoundary() string {
	return "----=_GCF_" + randomHex(16)
}

func newMessageID(from string) string {
	domain := "localhost"
	if at := strings.LastIndex(from, "@"); at >= 0 && at < len(from)-1 {
		domain = from[at+1:]
	}
	return "<" + randomHex(16) + "@" + domain + ">"
}

