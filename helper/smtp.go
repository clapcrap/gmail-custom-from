package main

import (
	"bufio"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

const smtpTimeout = 30 * time.Second

type smtpClient struct {
	conn net.Conn
	r    *bufio.Reader
	ext  map[string]string
	loc  *localizer
}

type smtpError struct {
	Code int
	Text string
	loc  *localizer
}

func (e *smtpError) Error() string {
	if e.loc != nil {
		return e.loc.t("helper.smtpError", e.Code, e.Text)
	}
	return fmt.Sprintf("SMTP error %d: %s", e.Code, e.Text)
}

// connectSMTP dials, negotiates TLS as configured, and authenticates.
func connectSMTP(profile Profile, password string, loc *localizer) (*smtpClient, error) {
	if err := validateProfile(profile, loc); err != nil {
		return nil, err
	}
	addr := net.JoinHostPort(profile.SMTPHost, strconv.Itoa(profile.Port))
	dialer := &net.Dialer{Timeout: smtpTimeout}

	var conn net.Conn
	var err error
	switch profile.Security {
	case "ssl": // implicit TLS, typically port 465
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, &tls.Config{
			ServerName: profile.SMTPHost,
			MinVersion: tls.VersionTLS12,
		})
		if err != nil {
			return nil, loc.errf("helper.tlsConnectFailed", addr, err)
		}
	case "starttls", "none":
		if profile.Security == "none" && os.Getenv("GCF_ALLOW_PLAIN_SMTP") != "1" {
			return nil, loc.errf("helper.plainNotAllowed")
		}
		conn, err = dialer.Dial("tcp", addr)
		if err != nil {
			return nil, loc.errf("helper.connectFailed", addr, err)
		}
	}
	conn.SetDeadline(time.Now().Add(smtpTimeout))
	c := &smtpClient{conn: conn, r: bufio.NewReader(conn), loc: loc}

	if _, _, err := c.readReply(); err != nil {
		c.close()
		return nil, loc.errf("helper.noGreeting", err)
	}
	if err := c.ehlo(); err != nil {
		c.close()
		return nil, err
	}

	if profile.Security == "starttls" {
		if _, ok := c.ext["STARTTLS"]; !ok {
			c.close()
			return nil, loc.errf("helper.starttlsUnsupported")
		}
		if err := c.cmdExpect(220, "STARTTLS"); err != nil {
			c.close()
			return nil, err
		}
		tlsConn := tls.Client(conn, &tls.Config{
			ServerName: profile.SMTPHost,
			MinVersion: tls.VersionTLS12,
		})
		if err := tlsConn.Handshake(); err != nil {
			c.close()
			return nil, loc.errf("helper.starttlsHandshakeFailed", err)
		}
		c.conn = tlsConn
		c.r = bufio.NewReader(tlsConn)
		if err := c.ehlo(); err != nil {
			c.close()
			return nil, err
		}
	}

	if err := c.auth(profile.Username, password, loc); err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

func (c *smtpClient) close() {
	if c.conn != nil {
		c.conn.Close()
	}
}

func (c *smtpClient) quit() {
	c.cmd("QUIT")
	c.close()
}

// readReply reads a possibly multi-line SMTP reply.
func (c *smtpClient) readReply() (int, string, error) {
	var lines []string
	for {
		line, err := c.r.ReadString('\n')
		if err != nil {
			return 0, "", err
		}
		line = strings.TrimRight(line, "\r\n")
		if len(line) < 3 {
			return 0, "", c.loc.errf("helper.invalidSmtpResponse", line)
		}
		code, err := strconv.Atoi(line[:3])
		if err != nil {
			return 0, "", c.loc.errf("helper.invalidSmtpResponse", line)
		}
		text := ""
		if len(line) > 4 {
			text = line[4:]
		}
		lines = append(lines, text)
		if len(line) == 3 || line[3] == ' ' {
			return code, strings.Join(lines, "\n"), nil
		}
		if line[3] != '-' {
			return code, strings.Join(lines, "\n"), nil
		}
	}
}

func (c *smtpClient) cmd(format string, args ...interface{}) (int, string, error) {
	line := fmt.Sprintf(format, args...)
	if _, err := c.conn.Write([]byte(line + "\r\n")); err != nil {
		return 0, "", err
	}
	return c.readReply()
}

func (c *smtpClient) cmdExpect(want int, format string, args ...interface{}) error {
	code, text, err := c.cmd(format, args...)
	if err != nil {
		return err
	}
	if code != want {
		return &smtpError{Code: code, Text: text, loc: c.loc}
	}
	return nil
}

func (c *smtpClient) ehlo() error {
	host, err := os.Hostname()
	if err != nil || host == "" || strings.ContainsAny(host, " \r\n") {
		host = "localhost"
	}
	code, text, err := c.cmd("EHLO %s", host)
	if err != nil {
		return err
	}
	if code != 250 {
		// Fall back to HELO for very old servers.
		if err := c.cmdExpect(250, "HELO %s", host); err != nil {
			return err
		}
		c.ext = map[string]string{}
		return nil
	}
	c.ext = parseExtensions(text)
	return nil
}

// parseExtensions parses the EHLO reply body (first line is the greeting).
func parseExtensions(text string) map[string]string {
	ext := map[string]string{}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if i == 0 {
			continue
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, " ", 2)
		key := strings.ToUpper(parts[0])
		val := ""
		if len(parts) == 2 {
			val = strings.ToUpper(parts[1])
		}
		ext[key] = val
		// Old-style "AUTH=PLAIN LOGIN"
		if strings.HasPrefix(key, "AUTH=") {
			ext["AUTH"] = strings.TrimPrefix(key, "AUTH=") + " " + val
		}
	}
	return ext
}

func (c *smtpClient) auth(username, password string, loc *localizer) error {
	mechs := c.ext["AUTH"]
	switch {
	case strings.Contains(mechs, "PLAIN"):
		blob := base64.StdEncoding.EncodeToString([]byte("\x00" + username + "\x00" + password))
		code, text, err := c.cmd("AUTH PLAIN %s", blob)
		if err != nil {
			return err
		}
		if code == 334 {
			code, text, err = c.cmd("%s", blob)
			if err != nil {
				return err
			}
		}
		if code != 235 {
			return authError(loc, code, text)
		}
		return nil
	case strings.Contains(mechs, "LOGIN"):
		code, text, err := c.cmd("AUTH LOGIN")
		if err != nil {
			return err
		}
		if code != 334 {
			return authError(loc, code, text)
		}
		code, text, err = c.cmd("%s", base64.StdEncoding.EncodeToString([]byte(username)))
		if err != nil {
			return err
		}
		if code != 334 {
			return authError(loc, code, text)
		}
		code, text, err = c.cmd("%s", base64.StdEncoding.EncodeToString([]byte(password)))
		if err != nil {
			return err
		}
		if code != 235 {
			return authError(loc, code, text)
		}
		return nil
	default:
		return loc.errf("helper.authUnsupported")
	}
}

func authError(loc *localizer, code int, text string) error {
	if code == 535 {
		return loc.errf("helper.authFailed", text)
	}
	return &smtpError{Code: code, Text: text, loc: loc}
}

// testConnection authenticates and checks that MAIL FROM is accepted,
// without sending any mail.
func testConnection(profile Profile, password string, loc *localizer) (string, error) {
	c, err := connectSMTP(profile, password, loc)
	if err != nil {
		return "", err
	}
	defer c.quit()

	code, text, err := c.cmd("MAIL FROM:<%s>", profile.FromAddress)
	if err != nil {
		return "", err
	}
	if code != 250 {
		return "", loc.errf("helper.fromRejectedDetail", profile.FromAddress, code, text)
	}
	c.cmd("RSET")
	return loc.t("helper.testConnectionOk", profile.FromAddress), nil
}

func smtpSend(profile Profile, password, envelopeFrom string, recipients []string, data []byte, loc *localizer) error {
	c, err := connectSMTP(profile, password, loc)
	if err != nil {
		return err
	}
	defer c.quit()

	code, text, err := c.cmd("MAIL FROM:<%s>", envelopeFrom)
	if err != nil {
		return err
	}
	if code != 250 {
		return loc.errf("helper.fromRejected", envelopeFrom, code, text)
	}
	for _, rcpt := range recipients {
		code, text, err := c.cmd("RCPT TO:<%s>", rcpt)
		if err != nil {
			return err
		}
		if code != 250 && code != 251 {
			return loc.errf("helper.rcptRejected", rcpt, code, text)
		}
	}
	if err := c.cmdExpect(354, "DATA"); err != nil {
		return err
	}
	if _, err := c.conn.Write(dotStuff(data)); err != nil {
		return err
	}
	code, text, err = c.readReply()
	if err != nil {
		return err
	}
	if code != 250 {
		return &smtpError{Code: code, Text: text, loc: loc}
	}
	return nil
}

// dotStuff escapes lines starting with '.' and appends the DATA terminator.
func dotStuff(data []byte) []byte {
	s := strings.ReplaceAll(string(data), "\r\n.", "\r\n..")
	if strings.HasPrefix(s, ".") {
		s = "." + s
	}
	if !strings.HasSuffix(s, "\r\n") {
		s += "\r\n"
	}
	s += ".\r\n"
	return []byte(s)
}
