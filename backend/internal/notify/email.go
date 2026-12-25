// Package notify : 通知処理 - メール送信
package notify

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"html/template"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/wneessen/go-mail"

	"github.com/twsnmp/twsnmpneo/backend/internal/datastore"
	"github.com/twsnmp/twsnmpneo/backend/internal/i18n"
)

func (m *Manager) canSendMail() bool {
	conf := m.getNotifyConf()
	switch conf.Provider {
	case "google", "microsoft":
		return m.store.HasValidNotifyOAuth2Token(&conf)
	case "mscustom":
		if conf.MailServer == "" {
			return false
		}
		return m.store.HasValidNotifyOAuth2Token(&conf)
	default:
		if conf.MailServer == "" ||
			conf.MailFrom == "" ||
			conf.MailTo == "" {
			return false
		}
	}
	return true
}

func (m *Manager) sendNotifyMail(list []*datastore.EventLogEnt) {
	if !m.canSendMail() {
		return
	}
	conf := m.getNotifyConf()
	nl := getLevelNum(conf.Level)
	if nl == 3 {
		return
	}
	nd := m.getNotifyData(list, nl)
	if nd.failureBody != "" {
		err := m.SendMail(nd.failureSubject, nd.failureBody)
		r := ""
		level := "info"
		if err != nil {
			slog.Error("send mail error", "error", err)
			r = fmt.Sprintf("err=%v", err)
			level = "low"
		}
		m.addEventLog(level, fmt.Sprintf(i18n.Trans("Send notify mail %s"), r))
	}
	if nd.repairBody != "" {
		err := m.SendMail(nd.repairSubject, nd.repairBody)
		r := ""
		level := "info"
		if err != nil {
			slog.Error("send mail error", "error", err)
			r = fmt.Sprintf("err=%v", err)
			level = "low"
		}
		m.addEventLog(level, fmt.Sprintf(i18n.Trans("Send repair mail %s"), r))
	}
}

// SendMail sends an email with the given subject and body.
func (m *Manager) SendMail(subject, body string) error {
	if !m.canSendMail() {
		return nil
	}
	conf := m.getNotifyConf()
	switch conf.Provider {
	case "google":
		return m.sendMailOAuth2("smtp.gmail.com", subject, body)
	case "microsoft":
		return m.sendMailOAuth2("smtp-mail.outlook.com", subject, body)
	case "mscustom":
		return m.sendMailOAuth2(conf.MailServer, subject, body)
	default:
		return m.sendMailSMTP(subject, body)
	}
}

func (m *Manager) sendMailSMTP(subject, body string) error {
	conf := m.getNotifyConf()
	host, portStr, err := net.SplitHostPort(conf.MailServer)
	if err != nil {
		host = conf.MailServer
		portStr = ""
	}

	var options []mail.Option
	options = append(options, mail.WithHELO(defaultSMTPHELO()))

	if portStr != "" {
		if port, err := strconv.Atoi(portStr); err == nil {
			options = append(options, mail.WithPort(port))
		}
	}

	tlsconfig := &tls.Config{
		ServerName: host,
		// #nosec G402
		InsecureSkipVerify: conf.InsecureSkipVerify,
	}
	if conf.InsecureSkipVerify {
		for _, e := range tls.CipherSuites() {
			tlsconfig.CipherSuites = append(tlsconfig.CipherSuites, e.ID)
		}
		tlsconfig.CipherSuites = append(tlsconfig.CipherSuites, tls.TLS_RSA_WITH_AES_128_GCM_SHA256)
		tlsconfig.CipherSuites = append(tlsconfig.CipherSuites, tls.TLS_RSA_WITH_AES_256_GCM_SHA384)
	}
	options = append(options, mail.WithTLSConfig(tlsconfig))

	if strings.HasSuffix(conf.MailServer, ":465") {
		options = append(options, mail.WithSSL())
	} else {
		options = append(options, mail.WithTLSPolicy(mail.TLSOpportunistic))
	}

	if conf.User != "" {
		options = append(options,
			mail.WithSMTPAuth(mail.SMTPAuthAutoDiscover),
			mail.WithUsername(conf.User),
			mail.WithPassword(conf.Password),
		)
	}

	client, err := mail.NewClient(host, options...)
	if err != nil {
		slog.Error("send mail error", "error", err)
		return err
	}

	message := mail.NewMsg()
	if err := message.From(conf.MailFrom); err != nil {
		slog.Error("send mail error", "error", err)
		return err
	}
	for _, rcpt := range strings.Split(conf.MailTo, ",") {
		if !strings.Contains(rcpt, "@") {
			continue
		}
		if err := message.AddTo(rcpt); err != nil {
			slog.Error("send mail error", "error", err)
			return err
		}
	}

	message.Subject(subject)
	message.SetBodyString(mail.TypeTextHTML, body)

	if err := client.DialAndSend(message); err != nil {
		slog.Error("send mail error", "error", err)
		return err
	}

	slog.Info("send mail completed", "to", conf.MailTo)
	return nil
}

// SendTestMail sends a test email using the given test configuration.
func SendTestMail(store datastore.DataStore, testConf *datastore.NotifyConfEnt) error {
	m := &Manager{store: store}
	switch testConf.Provider {
	case "google":
		return m.sendTestMailOAuth2("smtp.gmail.com", testConf)
	case "microsoft":
		return m.sendTestMailOAuth2("smtp-mail.outlook.com", testConf)
	case "mscustom":
		return m.sendTestMailOAuth2(testConf.MailServer, testConf)
	default:
		return m.sendTestMailSMTP(testConf)
	}
}

func (m *Manager) sendTestMailSMTP(testConf *datastore.NotifyConfEnt) error {
	host, portStr, err := net.SplitHostPort(testConf.MailServer)
	if err != nil {
		host = testConf.MailServer
		portStr = ""
	}

	var options []mail.Option
	options = append(options, mail.WithHELO(defaultSMTPHELO()))

	if portStr != "" {
		if port, err := strconv.Atoi(portStr); err == nil {
			options = append(options, mail.WithPort(port))
		}
	}

	tlsconfig := &tls.Config{
		ServerName: host,
		// #nosec G402
		InsecureSkipVerify: testConf.InsecureSkipVerify,
	}
	if testConf.InsecureSkipVerify {
		for _, e := range tls.CipherSuites() {
			tlsconfig.CipherSuites = append(tlsconfig.CipherSuites, e.ID)
		}
		tlsconfig.CipherSuites = append(tlsconfig.CipherSuites, tls.TLS_RSA_WITH_AES_128_GCM_SHA256)
		tlsconfig.CipherSuites = append(tlsconfig.CipherSuites, tls.TLS_RSA_WITH_AES_256_GCM_SHA384)
	}
	options = append(options, mail.WithTLSConfig(tlsconfig), mail.WithDialContextFunc(smtpDialContext))

	if strings.HasSuffix(testConf.MailServer, ":465") {
		options = append(options, mail.WithSSL())
	} else {
		options = append(options, mail.WithTLSPolicy(mail.TLSOpportunistic))
	}

	if testConf.User != "" {
		saved := m.getNotifyConf()
		password := resolveTestSMTPPassword(testConf, &saved)
		options = append(options,
			mail.WithSMTPAuth(mail.SMTPAuthAutoDiscover),
			mail.WithUsername(testConf.User),
			mail.WithPassword(password),
		)
	}

	client, err := mail.NewClient(host, options...)
	if err != nil {
		slog.Error("send test mail error", "error", err)
		return err
	}

	message := mail.NewMsg()
	if err := message.From(testConf.MailFrom); err != nil {
		slog.Error("send test mail error", "error", err)
		return err
	}
	for _, rcpt := range strings.Split(testConf.MailTo, ",") {
		if !strings.Contains(rcpt, "@") {
			continue
		}
		if err := message.AddTo(rcpt); err != nil {
			slog.Error("send test mail error", "error", err)
			return err
		}
	}

	t, err := template.New("test").Parse(m.store.LoadMailTemplate("test"))
	if err != nil {
		slog.Error("send test mail error", "error", err)
		return err
	}
	buffer := new(bytes.Buffer)
	if err = t.Execute(buffer, map[string]interface{}{
		"Title": testConf.Subject + i18n.Trans("(test mail)"),
		"URL":   testConf.URL,
	}); err != nil {
		return err
	}
	body := buffer.String()

	message.Subject(testConf.Subject)
	message.SetBodyString(mail.TypeTextHTML, body)

	if err := client.DialAndSend(message); err != nil {
		slog.Error("send test mail error", "error", err)
		return err
	}

	return nil
}

func (m *Manager) sendMailOAuth2(server, subject, body string) error {
	token := refreshOAuth2Token(m.store)
	if token == nil {
		return fmt.Errorf("oauth2 token not found or invalid")
	}
	conf := m.getNotifyConf()
	host, portStr, err := net.SplitHostPort(server)
	var port int
	if err != nil {
		host = server
	} else {
		port, _ = strconv.Atoi(portStr)
	}
	opts := []mail.Option{
		mail.WithHELO(defaultSMTPHELO()),
		mail.WithTLSPortPolicy(mail.TLSMandatory),
		mail.WithSMTPAuth(mail.SMTPAuthXOAUTH2),
		mail.WithUsername(conf.User),
		mail.WithPassword(token.AccessToken),
	}
	if port > 0 {
		opts = append(opts, mail.WithPort(port))
	}
	client, err := mail.NewClient(host, opts...)
	if err != nil {
		return err
	}
	message := mail.NewMsg()
	if err := message.From(conf.MailFrom); err != nil {
		return err
	}
	for _, rcpt := range strings.Split(conf.MailTo, ",") {
		if !strings.Contains(rcpt, "@") {
			continue
		}
		if err := message.AddTo(rcpt); err != nil {
			return err
		}
	}

	message.Subject(subject)
	message.SetBodyString(mail.TypeTextHTML, body)
	return client.DialAndSend(message)
}

func (m *Manager) sendTestMailOAuth2(server string, testConf *datastore.NotifyConfEnt) error {
	token := refreshOAuth2Token(m.store)
	if token == nil {
		return fmt.Errorf("oauth2 token not found or invalid")
	}
	host, portStr, err := net.SplitHostPort(server)
	var port int
	if err != nil {
		host = server
	} else {
		port, _ = strconv.Atoi(portStr)
	}
	opts := []mail.Option{
		mail.WithHELO(defaultSMTPHELO()),
		mail.WithTLSPortPolicy(mail.TLSMandatory),
		mail.WithSMTPAuth(mail.SMTPAuthXOAUTH2),
		mail.WithUsername(testConf.User),
		mail.WithPassword(token.AccessToken),
	}
	if testConf.Provider == "mscustom" {
		opts = append(opts, mail.WithDialContextFunc(smtpDialContext))
	} else {
		opts = append(opts, mail.WithDialContextFunc(publicDialContext))
	}
	if port > 0 {
		opts = append(opts, mail.WithPort(port))
	}
	client, err := mail.NewClient(host, opts...)
	if err != nil {
		return err
	}
	message := mail.NewMsg()
	if err := message.From(testConf.MailFrom); err != nil {
		return err
	}
	for _, rcpt := range strings.Split(testConf.MailTo, ",") {
		if !strings.Contains(rcpt, "@") {
			continue
		}
		if err := message.AddTo(rcpt); err != nil {
			return err
		}
	}
	t, err := template.New("test").Parse(m.store.LoadMailTemplate("test"))
	if err != nil {
		slog.Error("send test mail error", "error", err)
		return err
	}
	buffer := new(bytes.Buffer)
	if err = t.Execute(buffer, map[string]interface{}{
		"Title": testConf.Subject + i18n.Trans("(test mail)"),
		"URL":   testConf.URL,
	}); err != nil {
		return err
	}
	body := buffer.String()
	message.Subject(testConf.Subject)
	message.SetBodyString(mail.TypeTextHTML, body)
	return client.DialAndSend(message)
}

func defaultSMTPHELO() string {
	hostname, err := os.Hostname()
	if err != nil {
		return "localhost"
	}
	return resolveSMTPHELO(hostname)
}

func resolveSMTPHELO(hostname string) string {
	h := strings.TrimSpace(hostname)
	if isValidSMTPHELO(h) {
		return h
	}
	return "localhost"
}

func isValidSMTPHELO(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	if host[0] == '.' || host[0] == '-' || host[len(host)-1] == '.' || host[len(host)-1] == '-' {
		return false
	}
	prevDot := false
	for i := 0; i < len(host); i++ {
		b := host[i]
		switch {
		case b >= 'a' && b <= 'z', b >= 'A' && b <= 'Z', b >= '0' && b <= '9', b == '-':
			prevDot = false
		case b == '.':
			if prevDot {
				return false
			}
			prevDot = true
		default:
			return false
		}
	}
	return true
}

func resolveTestSMTPPassword(testConf, saved *datastore.NotifyConfEnt) string {
	if testConf == nil || testConf.User == "" {
		return ""
	}
	if testConf.Password != "" {
		return testConf.Password
	}
	if saved != nil && saved.Password != "" &&
		testConf.MailServer == saved.MailServer &&
		testConf.User == saved.User {
		return saved.Password
	}
	return ""
}
