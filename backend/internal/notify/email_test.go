package notify

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"fmt"
	"html/template"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/i18n"
)

func TestMailNotifyTemplate_WithAndWithoutURL(t *testing.T) {
	store, cleanup, err := setupTestDB(t)
	if err != nil {
		t.Fatalf("setupTestDB err=%v", err)
	}
	defer cleanup()

	ctx := context.Background()
	i18n.SetLang("ja")

	now := time.Now().UnixNano()
	list := []*datastore.EventLogEnt{
		{Type: "polling", NodeName: "Server1", Level: "high", Event: "ping timeout", Time: now},
	}

	// 1. With URL
	notifyConf := &datastore.NotifyConfEnt{
		Subject:  "TWSNMP",
		Interval: 60,
		URL:      "http://192.168.1.100:8080",
	}
	if err := store.SaveNotifyConf(ctx, notifyConf); err != nil {
		t.Fatalf("SaveNotifyConf err=%v", err)
	}

	mgr := &Manager{store: store}
	bodyWithURL := mgr.eventLogListToString(false, list)

	if !strings.Contains(bodyWithURL, `href="http://192.168.1.100:8080"`) {
		t.Errorf("expected notification email to contain URL link, got:\n%s", bodyWithURL)
	}
	if !strings.Contains(bodyWithURL, "TWSNMP NEOへ") {
		t.Errorf("expected notification email to contain button text 'TWSNMP NEOへ', got:\n%s", bodyWithURL)
	}

	// 2. Without URL
	notifyConf.URL = ""
	if err := store.SaveNotifyConf(ctx, notifyConf); err != nil {
		t.Fatalf("SaveNotifyConf err=%v", err)
	}
	bodyWithoutURL := mgr.eventLogListToString(false, list)
	if strings.Contains(bodyWithoutURL, `class="totwsnmp"`) {
		t.Errorf("expected notification email to omit URL button when URL is empty, got:\n%s", bodyWithoutURL)
	}

	// 3. English template with URL
	i18n.SetLang("en")
	notifyConf.URL = "https://neo.example.com"
	if err := store.SaveNotifyConf(ctx, notifyConf); err != nil {
		t.Fatalf("SaveNotifyConf err=%v", err)
	}
	bodyEn := mgr.eventLogListToString(false, list)
	if !strings.Contains(bodyEn, `href="https://neo.example.com"`) {
		t.Errorf("expected English email to contain URL link, got:\n%s", bodyEn)
	}
	if !strings.Contains(bodyEn, "Go to TWSNMP NEO") {
		t.Errorf("expected English email to contain 'Go to TWSNMP NEO', got:\n%s", bodyEn)
	}
}

func TestMailTestTemplate_WithURL(t *testing.T) {
	store, cleanup, err := setupTestDB(t)
	if err != nil {
		t.Fatalf("setupTestDB err=%v", err)
	}
	defer cleanup()

	i18n.SetLang("ja")
	tmplStr := store.LoadMailTemplate("test")
	tmpl, err := template.New("test").Parse(tmplStr)
	if err != nil {
		t.Fatalf("failed to parse test template: %v", err)
	}

	buf := new(bytes.Buffer)
	err = tmpl.Execute(buf, map[string]interface{}{
		"Title": "Test Mail",
		"URL":   "http://192.168.1.50:8080",
	})
	if err != nil {
		t.Fatalf("failed to execute test template: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, `href="http://192.168.1.50:8080"`) {
		t.Errorf("expected test mail to contain URL link, got:\n%s", out)
	}
	if !strings.Contains(out, "TWSNMP NEOへ") {
		t.Errorf("expected test mail to contain 'TWSNMP NEOへ', got:\n%s", out)
	}
}

func TestMailReportTemplate_WithURL(t *testing.T) {
	store, cleanup, err := setupTestDB(t)
	if err != nil {
		t.Fatalf("setupTestDB err=%v", err)
	}
	defer cleanup()

	i18n.SetLang("ja")
	f := template.FuncMap{
		"levelName":     levelName,
		"formatLogTime": formatLogTime,
		"formatScore":   formatScore,
		"scoreClass":    scoreClass,
		"aiScoreClass":  aiScoreClass,
		"formatAITime":  formatAITime,
		"formatCount":   formatCount,
	}
	tmplStr := store.LoadMailTemplate("report")
	tmpl, err := template.New("report").Funcs(f).Parse(tmplStr)
	if err != nil {
		t.Fatalf("failed to parse report template: %v", err)
	}

	buf := new(bytes.Buffer)
	err = tmpl.Execute(buf, map[string]interface{}{
		"Title": "Daily Report",
		"URL":   "http://192.168.1.50:8080",
		"Info":  []reportInfoEnt{},
	})
	if err != nil {
		t.Fatalf("failed to execute report template: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, `href="http://192.168.1.50:8080"`) {
		t.Errorf("expected report mail to contain URL link, got:\n%s", out)
	}
	if !strings.Contains(out, "TWSNMP NEOへ") {
		t.Errorf("expected report mail to contain 'TWSNMP NEOへ', got:\n%s", out)
	}
}

func TestResolveSMTPHELO(t *testing.T) {
	tests := []struct {
		name     string
		hostname string
		want     string
	}{
		{name: "simple ascii", hostname: "twsnmp-host01", want: "twsnmp-host01"},
		{name: "fqdn ascii", hostname: "monitor.example.com", want: "monitor.example.com"},
		{name: "trimmed ascii", hostname: " host01.local ", want: "host01.local"},
		{name: "japanese hostname", hostname: "管理PC-01", want: "localhost"},
		{name: "mixed japanese fqdn", hostname: "デスクトップ.local", want: "localhost"},
		{name: "space in hostname", hostname: "my host", want: "localhost"},
		{name: "crlf injection", hostname: "host\r\nMAIL FROM:<x>", want: "localhost"},
		{name: "underscore", hostname: "my_host", want: "localhost"},
		{name: "leading hyphen", hostname: "-badhost", want: "localhost"},
		{name: "double dot", hostname: "bad..host", want: "localhost"},
		{name: "empty", hostname: "", want: "localhost"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveSMTPHELO(tt.hostname); got != tt.want {
				t.Errorf("resolveSMTPHELO(%q) = %q, want %q", tt.hostname, got, tt.want)
			}
		})
	}
}

func TestResolveTestSMTPPassword(t *testing.T) {
	saved := &datastore.NotifyConfEnt{
		MailServer: "smtp.example.com:587",
		User:       "alice@example.com",
		Password:   "saved-pw",
	}
	tests := []struct {
		name     string
		testConf *datastore.NotifyConfEnt
		saved    *datastore.NotifyConfEnt
		want     string
	}{
		{
			name:     "uses explicit password",
			testConf: &datastore.NotifyConfEnt{MailServer: "smtp.example.com:587", User: "alice@example.com", Password: "new-pw"},
			saved:    saved,
			want:     "new-pw",
		},
		{
			name:     "falls back to saved password when empty and server/user match",
			testConf: &datastore.NotifyConfEnt{MailServer: "smtp.example.com:587", User: "alice@example.com", Password: ""},
			saved:    saved,
			want:     "saved-pw",
		},
		{
			name:     "does not reuse saved password for different server",
			testConf: &datastore.NotifyConfEnt{MailServer: "other.example.com:587", User: "alice@example.com", Password: ""},
			saved:    saved,
			want:     "",
		},
		{
			name:     "does not reuse saved password for different user",
			testConf: &datastore.NotifyConfEnt{MailServer: "smtp.example.com:587", User: "bob@example.com", Password: ""},
			saved:    saved,
			want:     "",
		},
		{
			name:     "empty user returns empty",
			testConf: &datastore.NotifyConfEnt{MailServer: "smtp.example.com:587", User: "", Password: ""},
			saved:    saved,
			want:     "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveTestSMTPPassword(tt.testConf, tt.saved); got != tt.want {
				t.Errorf("resolveTestSMTPPassword() = %q, want %q", got, tt.want)
			}
		})
	}
}

type smtpMockResult struct {
	helo     string
	authLine string
	sent     bool
}

func newSelfSignedTLSConfig(t *testing.T) *tls.Config {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	return &tls.Config{
		Certificates: []tls.Certificate{{
			Certificate: [][]byte{der},
			PrivateKey:  key,
		}},
	}
}

func startMockSMTPServer(t *testing.T, expectedUser, expectedPass string) (string, <-chan smtpMockResult) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen mock smtp: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	tlsCfg := newSelfSignedTLSConfig(t)

	resCh := make(chan smtpMockResult, 1)
	go func() {
		var res smtpMockResult
		defer func() { resCh <- res }()

		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

		reader := bufio.NewReader(conn)
		write := func(s string) {
			_, _ = fmt.Fprintf(conn, "%s\r\n", s)
		}
		write("220 mock.local ESMTP ready")
		expectedAuth := base64.StdEncoding.EncodeToString([]byte("\x00" + expectedUser + "\x00" + expectedPass))
		inData := false
		encrypted := false
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if inData {
				if line == "." {
					inData = false
					res.sent = true
					write("250 2.0.0 OK")
				}
				continue
			}
			upper := strings.ToUpper(line)
			switch {
			case strings.HasPrefix(upper, "EHLO "):
				res.helo = strings.TrimSpace(line[5:])
				write("250-mock.local")
				if !encrypted {
					write("250 STARTTLS")
				} else {
					write("250 AUTH PLAIN")
				}
			case strings.HasPrefix(upper, "HELO "):
				res.helo = strings.TrimSpace(line[5:])
				write("250 mock.local")
			case upper == "STARTTLS":
				write("220 2.0.0 Ready to start TLS")
				tlsConn := tls.Server(conn, tlsCfg)
				if err := tlsConn.Handshake(); err != nil {
					return
				}
				conn = tlsConn
				reader = bufio.NewReader(conn)
				encrypted = true
			case strings.HasPrefix(upper, "AUTH PLAIN "):
				res.authLine = strings.TrimSpace(line[11:])
				if res.authLine == expectedAuth {
					write("235 2.7.0 Authentication successful")
				} else {
					write("535 5.7.8 Authentication credentials invalid")
				}
			case strings.HasPrefix(upper, "MAIL FROM:"), strings.HasPrefix(upper, "RCPT TO:"):
				write("250 2.1.0 OK")
			case upper == "DATA":
				inData = true
				write("354 Start mail input; end with <CRLF>.<CRLF>")
			case upper == "QUIT":
				write("221 Bye")
				return
			default:
				write("250 OK")
			}
		}
	}()
	return ln.Addr().String(), resCh
}

func TestSendTestMail_UsesSavedPasswordAndValidHELO(t *testing.T) {
	store, cleanup, err := setupTestDB(t)
	if err != nil {
		t.Fatalf("setupTestDB err=%v", err)
	}
	defer cleanup()

	addr, resCh := startMockSMTPServer(t, "alice@example.com", "saved-secret")
	saved := &datastore.NotifyConfEnt{
		Provider:           "smtp",
		MailServer:         addr,
		InsecureSkipVerify: true,
		User:               "alice@example.com",
		Password:           "saved-secret",
		MailFrom:           "from@example.com",
		MailTo:             "to@example.com",
		Subject:            "Test",
	}
	if err := store.SaveNotifyConf(context.Background(), saved); err != nil {
		t.Fatalf("SaveNotifyConf err=%v", err)
	}

	testConf := *saved
	testConf.Password = ""
	if err := SendTestMail(store, &testConf); err != nil {
		t.Fatalf("SendTestMail with empty password failed: %v", err)
	}

	res := waitSMTPResult(t, resCh)
	if !res.sent {
		t.Errorf("expected mock SMTP server to receive message")
	}
	if !isValidSMTPHELO(res.helo) {
		t.Errorf("expected valid ASCII HELO hostname, got %q", res.helo)
	}
}

func waitSMTPResult(t *testing.T, resCh <-chan smtpMockResult) smtpMockResult {
	t.Helper()
	select {
	case res := <-resCh:
		return res
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for mock SMTP server")
		return smtpMockResult{}
	}
}

func TestSendTestMail_DoesNotReuseSavedPasswordForDifferentUser(t *testing.T) {
	store, cleanup, err := setupTestDB(t)
	if err != nil {
		t.Fatalf("setupTestDB err=%v", err)
	}
	defer cleanup()

	addr, resCh := startMockSMTPServer(t, "alice@example.com", "saved-secret")
	saved := &datastore.NotifyConfEnt{
		Provider:           "smtp",
		MailServer:         addr,
		InsecureSkipVerify: true,
		User:               "alice@example.com",
		Password:           "saved-secret",
		MailFrom:           "from@example.com",
		MailTo:             "to@example.com",
		Subject:            "Test",
	}
	if err := store.SaveNotifyConf(context.Background(), saved); err != nil {
		t.Fatalf("SaveNotifyConf err=%v", err)
	}

	testConf := *saved
	testConf.User = "bob@example.com"
	testConf.Password = ""
	if err := SendTestMail(store, &testConf); err == nil {
		t.Fatalf("expected SendTestMail to fail auth when User differs and Password is empty")
	} else if !strings.Contains(err.Error(), "535") && !strings.Contains(strings.ToLower(err.Error()), "auth") {
		t.Fatalf("expected auth error, got: %v", err)
	}

	res := waitSMTPResult(t, resCh)
	if res.sent {
		t.Errorf("expected message not to be sent")
	}
	wantNot := base64.StdEncoding.EncodeToString([]byte("\x00bob@example.com\x00saved-secret"))
	if res.authLine == wantNot {
		t.Errorf("saved password must not be sent for a different user")
	}
}
