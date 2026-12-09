package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"mime"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

func testProfile() Profile {
	return Profile{
		ID:          "test1",
		DisplayName: "河合 テスト",
		FromAddress: "info@example.com",
		SMTPHost:    "smtp.example.com",
		Port:        465,
		Security:    "ssl",
		Username:    "info@example.com",
	}
}

func TestBuildMessageBccNotInHeaders(t *testing.T) {
	msg := Message{
		To:      []string{"宛先 太郎 <taro@example.net>"},
		Cc:      []string{"cc@example.net"},
		Bcc:     []string{"secret@example.net"},
		Subject: "日本語の件名テストです。これは少し長めの件名で折り返し確認用です。",
		Text:    "本文です。\n2行目",
		HTML:    "<p>本文です。</p>",
	}
	data, from, rcpts, err := buildMessage(testProfile(), msg, time.Date(2026, 12, 9, 15, 0, 0, 0, time.FixedZone("JST", 9*3600)), newLocalizer("ja-JP"))
	if err != nil {
		t.Fatal(err)
	}
	if from != "info@example.com" {
		t.Errorf("envelope from = %s", from)
	}
	if len(rcpts) != 3 {
		t.Errorf("recipients = %v, want 3 (incl. Bcc)", rcpts)
	}
	s := string(data)
	headerEnd := strings.Index(s, "\r\n\r\n")
	headers := s[:headerEnd]
	if strings.Contains(headers, "secret@example.net") || strings.Contains(headers, "Bcc:") {
		t.Errorf("Bcc leaked into headers:\n%s", headers)
	}
	if !strings.Contains(s, "multipart/alternative") {
		t.Error("expected multipart/alternative")
	}
	// Subject must round-trip through RFC 2047 decoding.
	var subjectLine string
	for _, line := range strings.Split(headers, "\r\n") {
		if strings.HasPrefix(line, "Subject: ") {
			subjectLine = strings.TrimPrefix(line, "Subject: ")
		}
	}
	dec := &mime.WordDecoder{}
	decoded, err := dec.DecodeHeader(subjectLine)
	if err != nil {
		t.Fatalf("decode subject: %v", err)
	}
	// Note: continuation lines of the folded subject are not joined here;
	// check the first encoded word decodes to a prefix of the subject.
	if !strings.HasPrefix(msg.Subject, decoded) && decoded != msg.Subject {
		t.Errorf("decoded subject prefix mismatch: %q", decoded)
	}
	// From display name must be encoded (non-ASCII).
	if !strings.Contains(headers, "=?UTF-8?B?") {
		t.Errorf("expected encoded-word in headers:\n%s", headers)
	}
	// Body base64 must decode back.
	if !strings.Contains(s, base64.StdEncoding.EncodeToString([]byte("本文です。\r\n2行目"))) {
		t.Error("text body base64 not found")
	}
}

func TestBuildMessageRejectsHeaderInjection(t *testing.T) {
	msg := Message{To: []string{"a@example.net"}, Subject: "x\r\nBcc: evil@example.net", Text: "hi"}
	if _, _, _, err := buildMessage(testProfile(), msg, time.Now(), newLocalizer("en-US")); err == nil {
		t.Error("expected error for CRLF in subject")
	}
	msg = Message{To: []string{"not an address"}, Subject: "x", Text: "hi"}
	if _, _, _, err := buildMessage(testProfile(), msg, time.Now(), newLocalizer("en-US")); err == nil {
		t.Error("expected error for invalid address")
	}
	msg = Message{Subject: "x", Text: "hi"}
	if _, _, _, err := buildMessage(testProfile(), msg, time.Now(), newLocalizer("en-US")); err == nil {
		t.Error("expected error for no recipients")
	}
}

func TestEncodeHeaderTextWordLength(t *testing.T) {
	long := strings.Repeat("あいうえおかきくけこ", 20)
	enc := encodeHeaderText(long)
	for _, word := range strings.Fields(enc) {
		if len(word) > 75 {
			t.Errorf("encoded word too long (%d): %s", len(word), word)
		}
	}
	dec := &mime.WordDecoder{}
	decoded, err := dec.DecodeHeader(strings.ReplaceAll(enc, "\r\n ", " "))
	if err != nil {
		t.Fatal(err)
	}
	if decoded != long {
		t.Errorf("round trip mismatch")
	}
}

func TestNativeMessagingFraming(t *testing.T) {
	var buf bytes.Buffer
	req := &Request{ID: "1", Action: "ping"}
	data, _ := json.Marshal(req)
	var lenBuf [4]byte
	binary.LittleEndian.PutUint32(lenBuf[:], uint32(len(data)))
	buf.Write(lenBuf[:])
	buf.Write(data)

	var out bytes.Buffer
	// serveNativeMessaging returns EOF after one message; that's expected.
	_ = serveNativeMessaging(&buf, &out)
	if out.Len() < 4 {
		t.Fatal("no response")
	}
	n := binary.LittleEndian.Uint32(out.Bytes()[:4])
	var resp Response
	if err := json.Unmarshal(out.Bytes()[4:4+n], &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.OK || resp.ID != "1" {
		t.Errorf("unexpected response: %+v", resp)
	}
}

func TestParseExtensions(t *testing.T) {
	ext := parseExtensions("smtp.example.com\nSTARTTLS\nAUTH PLAIN LOGIN\nSIZE 10485760")
	if _, ok := ext["STARTTLS"]; !ok {
		t.Error("STARTTLS not parsed")
	}
	if ext["AUTH"] != "PLAIN LOGIN" {
		t.Errorf("AUTH = %q", ext["AUTH"])
	}
}

func TestDotStuff(t *testing.T) {
	out := string(dotStuff([]byte("line1\r\n.hidden\r\nend")))
	want := "line1\r\n..hidden\r\nend\r\n.\r\n"
	if out != want {
		t.Errorf("dotStuff = %q, want %q", out, want)
	}
}

// fakeSMTP is a minimal in-process SMTP server for flow tests.
type fakeSMTP struct {
	ln       net.Listener
	mailFrom string
	rcpts    []string
	data     string
	authUser string
}

func startFakeSMTP(t *testing.T) *fakeSMTP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{ln: ln}
	go f.serve()
	return f
}

func (f *fakeSMTP) port() int { return f.ln.Addr().(*net.TCPAddr).Port }

func (f *fakeSMTP) serve() {
	conn, err := f.ln.Accept()
	if err != nil {
		return
	}
	defer conn.Close()
	r := bufio.NewReader(conn)
	fmt.Fprintf(conn, "220 fake.example ESMTP\r\n")
	inData := false
	var dataLines []string
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		if inData {
			if line == "." {
				inData = false
				f.data = strings.Join(dataLines, "\r\n")
				fmt.Fprintf(conn, "250 OK queued\r\n")
				continue
			}
			dataLines = append(dataLines, line)
			continue
		}
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "EHLO"):
			fmt.Fprintf(conn, "250-fake.example\r\n250 AUTH PLAIN LOGIN\r\n")
		case strings.HasPrefix(upper, "AUTH PLAIN"):
			parts := strings.Split(line, " ")
			if len(parts) == 3 {
				raw, _ := base64.StdEncoding.DecodeString(parts[2])
				fields := strings.Split(string(raw), "\x00")
				if len(fields) == 3 {
					f.authUser = fields[1]
				}
			}
			fmt.Fprintf(conn, "235 Authentication successful\r\n")
		case strings.HasPrefix(upper, "MAIL FROM:"):
			f.mailFrom = line
			fmt.Fprintf(conn, "250 OK\r\n")
		case strings.HasPrefix(upper, "RCPT TO:"):
			f.rcpts = append(f.rcpts, line)
			fmt.Fprintf(conn, "250 OK\r\n")
		case upper == "DATA":
			inData = true
			fmt.Fprintf(conn, "354 End data with <CR><LF>.<CR><LF>\r\n")
		case upper == "RSET":
			fmt.Fprintf(conn, "250 OK\r\n")
		case upper == "QUIT":
			fmt.Fprintf(conn, "221 Bye\r\n")
			return
		default:
			fmt.Fprintf(conn, "502 Command not implemented\r\n")
		}
	}
}

func TestSMTPFlowWithFakeServer(t *testing.T) {
	os.Setenv("GCF_ALLOW_PLAIN_SMTP", "1")
	defer os.Unsetenv("GCF_ALLOW_PLAIN_SMTP")
	f := startFakeSMTP(t)
	defer f.ln.Close()

	profile := testProfile()
	profile.SMTPHost = "127.0.0.1"
	profile.Port = f.port()
	profile.Security = "none"

	// Connection test: auth + MAIL FROM, no mail sent.
	detail, err := testConnection(profile, "secret-password", newLocalizer("ja-JP"))
	if err != nil {
		t.Fatalf("testConnection: %v", err)
	}
	if detail == "" {
		t.Error("empty detail")
	}

	// Full send via handleRequest with password override.
	f2 := startFakeSMTP(t)
	defer f2.ln.Close()
	profile.Port = f2.port()
	req := &Request{
		ID:       "2",
		Action:   "send",
		Lang:     "ja-JP",
		Profile:  profile,
		Password: "secret-password",
		Message: Message{
			To:      []string{"taro@example.net"},
			Bcc:     []string{"secret@example.net"},
			Subject: "テスト件名",
			Text:    "本文",
			HTML:    "<p>本文</p>",
		},
	}
	resp := handleRequest(req)
	if !resp.OK {
		t.Fatalf("send failed: %s", resp.Error)
	}
	if f2.authUser != "info@example.com" {
		t.Errorf("auth user = %q", f2.authUser)
	}
	if !strings.Contains(f2.mailFrom, "<info@example.com>") {
		t.Errorf("MAIL FROM = %q", f2.mailFrom)
	}
	if len(f2.rcpts) != 2 {
		t.Errorf("rcpts = %v, want To+Bcc", f2.rcpts)
	}
	if strings.Contains(f2.data, "Bcc:") || strings.Contains(f2.data, "secret@example.net") {
		t.Errorf("Bcc leaked into DATA:\n%s", f2.data)
	}
}

func TestParseCommand(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{nil, ""},
		{[]string{"chrome-extension://lchimdjhkmhojhgimhccmijfehokjjjn/"}, ""},
		{[]string{"chrome-extension://abc/", "--parent-window=12345"}, ""},
		{[]string{"version"}, "version"},
		{[]string{"purge-credentials"}, "purge-credentials"},
	}
	for _, c := range cases {
		if got := parseCommand(c.args); got != c.want {
			t.Errorf("parseCommand(%v) = %q, want %q", c.args, got, c.want)
		}
	}
}

func TestParseLangText(t *testing.T) {
	dict := parseLangText("# comment\n\nkey.one=Hello {0}\nkey.two=line1\\nline2\nno-equals-line\n key.three = spaced \\t tab \n")
	if dict["key.one"] != "Hello {0}" {
		t.Errorf("key.one = %q", dict["key.one"])
	}
	if dict["key.two"] != "line1\nline2" {
		t.Errorf("key.two = %q", dict["key.two"])
	}
	if dict["key.three"] != "spaced \t tab" {
		t.Errorf("key.three = %q", dict["key.three"])
	}
	if _, ok := dict["no-equals-line"]; ok {
		t.Error("line without = must be ignored")
	}
}

func TestLocalizerLanguages(t *testing.T) {
	ja := newLocalizer("ja-JP")
	en := newLocalizer("en-US")
	if ja.t("helper.passwordNotSaved") == en.t("helper.passwordNotSaved") {
		t.Error("ja/en messages should differ")
	}
	if !strings.Contains(ja.t("helper.testConnectionOk", "info@example.com"), "info@example.com") {
		t.Error("placeholder substitution failed (ja)")
	}
	if !strings.Contains(en.t("helper.testConnectionOk", "info@example.com"), "info@example.com") {
		t.Error("placeholder substitution failed (en)")
	}
	// Unknown language falls back to en-US; unknown key falls back to key.
	fr := newLocalizer("fr-FR")
	if fr.t("helper.passwordNotSaved") != en.t("helper.passwordNotSaved") {
		t.Error("unknown language should fall back to en-US")
	}
	if en.t("no.such.key") != "no.such.key" {
		t.Error("unknown key should fall back to the key itself")
	}
	// Path traversal in the language code is rejected.
	if newLocalizer("../ja-JP").code != fallbackLang {
		t.Error("path traversal language code must fall back")
	}
}

func TestHandleRequestErrorLanguage(t *testing.T) {
	jaResp := handleRequest(&Request{ID: "1", Action: "sendTest", Lang: "ja-JP"})
	enResp := handleRequest(&Request{ID: "1", Action: "sendTest", Lang: "en-US"})
	if jaResp.OK || enResp.OK {
		t.Fatal("sendTest without recipient should fail")
	}
	if jaResp.Error == enResp.Error {
		t.Errorf("error language did not switch: %q", jaResp.Error)
	}
	if !strings.Contains(enResp.Error, "test recipient") {
		t.Errorf("unexpected en error: %q", enResp.Error)
	}
}
