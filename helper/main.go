// Gmail Custom From helper: Native Messaging host that sends mail via a
// rental-server SMTP account and stores passwords in the Windows
// Credential Manager. Standard library only.
package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

const version = "0.2.0"

// credentialTargetPrefix is the prefix of Credential Manager target names.
const credentialTargetPrefix = "GmailCustomFrom/"

type Profile struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	FromAddress string `json:"fromAddress"`
	SMTPHost    string `json:"smtpHost"`
	Port        int    `json:"port"`
	Security    string `json:"security"` // "ssl" (implicit TLS) or "starttls"
	Username    string `json:"username"`
}

type Message struct {
	To      []string `json:"to"`
	Cc      []string `json:"cc"`
	Bcc     []string `json:"bcc"`
	Subject string   `json:"subject"`
	HTML    string   `json:"html"`
	Text    string   `json:"text"`
}

type Request struct {
	ID        string  `json:"id"`
	Action    string  `json:"action"`
	Profile   Profile `json:"profile"`
	ProfileID string  `json:"profileId"`
	Password  string  `json:"password"` // transient override, never stored by helper unless action=setPassword
	Message   Message `json:"message"`
	TestTo    string  `json:"testTo"`
	Lang      string  `json:"lang"` // display language code, e.g. "ja-JP"
}

type Response struct {
	ID    string      `json:"id"`
	OK    bool        `json:"ok"`
	Error string      `json:"error,omitempty"`
	Data  interface{} `json:"data,omitempty"`
}

// parseCommand returns the first real command argument. Chrome launches
// native messaging hosts with the caller origin
// (chrome-extension://<id>/) and, on Windows, --parent-window=<hwnd>;
// those must be ignored, not treated as unknown commands.
func parseCommand(args []string) string {
	for _, a := range args {
		if strings.HasPrefix(a, "chrome-extension://") || strings.HasPrefix(a, "--parent-window=") {
			continue
		}
		return a
	}
	return ""
}

func main() {
	if cmd := parseCommand(os.Args[1:]); cmd != "" {
		switch cmd {
		case "version", "--version", "-v":
			fmt.Println("gmail-custom-from-helper", version)
			return
		case "purge-credentials":
			loc := newLocalizer(os.Getenv("GCF_LANG"))
			n, err := credPurgeAll(loc)
			if err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			fmt.Println(loc.t("helper.purgedCredentials", n))
			return
		default:
			fmt.Fprintln(os.Stderr, "unknown argument:", cmd)
			os.Exit(2)
		}
	}
	if err := serveNativeMessaging(os.Stdin, os.Stdout); err != nil && err != io.EOF {
		fmt.Fprintln(os.Stderr, "native messaging error:", err)
		os.Exit(1)
	}
}

// serveNativeMessaging reads length-prefixed JSON requests until EOF.
func serveNativeMessaging(r io.Reader, w io.Writer) error {
	for {
		req, err := readNativeMessage(r)
		if err != nil {
			return err
		}
		resp := handleRequest(req)
		if err := writeNativeMessage(w, resp); err != nil {
			return err
		}
	}
}

func readNativeMessage(r io.Reader) (*Request, error) {
	var lenBuf [4]byte
	if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
		return nil, err
	}
	length := binary.LittleEndian.Uint32(lenBuf[:])
	if length > 64*1024*1024 {
		return nil, fmt.Errorf("message too large: %d bytes", length)
	}
	buf := make([]byte, length)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	var req Request
	if err := json.Unmarshal(buf, &req); err != nil {
		return nil, fmt.Errorf("invalid JSON request: %w", err)
	}
	return &req, nil
}

func writeNativeMessage(w io.Writer, resp *Response) error {
	data, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	var lenBuf [4]byte
	binary.LittleEndian.PutUint32(lenBuf[:], uint32(len(data)))
	if _, err := w.Write(lenBuf[:]); err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func handleRequest(req *Request) *Response {
	loc := newLocalizer(req.Lang)
	resp := &Response{ID: req.ID}
	fail := func(err error) *Response {
		resp.OK = false
		resp.Error = err.Error()
		return resp
	}

	switch req.Action {
	case "ping":
		resp.OK = true
		resp.Data = map[string]interface{}{"version": version}

	case "setPassword":
		id := firstNonEmpty(req.ProfileID, req.Profile.ID)
		if id == "" {
			return fail(loc.errf("helper.profileIdRequired"))
		}
		if req.Password == "" {
			return fail(loc.errf("helper.passwordEmpty"))
		}
		if err := credSet(loc, id, req.Profile.Username, req.Password); err != nil {
			return fail(err)
		}
		resp.OK = true

	case "deletePassword":
		id := firstNonEmpty(req.ProfileID, req.Profile.ID)
		if id == "" {
			return fail(loc.errf("helper.profileIdRequired"))
		}
		if err := credDelete(loc, id); err != nil {
			return fail(err)
		}
		resp.OK = true

	case "hasPassword":
		id := firstNonEmpty(req.ProfileID, req.Profile.ID)
		_, found, err := credGet(loc, id)
		if err != nil {
			return fail(err)
		}
		resp.OK = true
		resp.Data = map[string]interface{}{"hasPassword": found}

	case "testConnection":
		password, err := resolvePassword(req, loc)
		if err != nil {
			return fail(err)
		}
		detail, err := testConnection(req.Profile, password, loc)
		if err != nil {
			return fail(err)
		}
		resp.OK = true
		resp.Data = map[string]interface{}{"detail": detail}

	case "sendTest":
		if strings.TrimSpace(req.TestTo) == "" {
			return fail(loc.errf("helper.testToMissing"))
		}
		msg := Message{
			To:      []string{req.TestTo},
			Subject: loc.t("helper.testMailSubject"),
			Text:    loc.t("helper.testMailText"),
			HTML:    loc.t("helper.testMailHtml"),
		}
		if err := sendMessage(req, msg, loc); err != nil {
			return fail(err)
		}
		resp.OK = true

	case "send":
		if err := sendMessage(req, req.Message, loc); err != nil {
			return fail(err)
		}
		resp.OK = true

	default:
		return fail(loc.errf("helper.unknownAction", req.Action))
	}
	return resp
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func resolvePassword(req *Request, loc *localizer) (string, error) {
	if req.Password != "" {
		return req.Password, nil
	}
	id := firstNonEmpty(req.ProfileID, req.Profile.ID)
	pw, found, err := credGet(loc, id)
	if err != nil {
		return "", err
	}
	if !found {
		return "", loc.errf("helper.passwordNotSaved")
	}
	return pw, nil
}

func sendMessage(req *Request, msg Message, loc *localizer) error {
	password, err := resolvePassword(req, loc)
	if err != nil {
		return err
	}
	data, envelopeFrom, recipients, err := buildMessage(req.Profile, msg, time.Now(), loc)
	if err != nil {
		return err
	}
	return smtpSend(req.Profile, password, envelopeFrom, recipients, data, loc)
}
