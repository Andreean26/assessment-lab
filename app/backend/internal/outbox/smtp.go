package outbox

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
)

// SMTPConfig configures the result-email relay.
type SMTPConfig struct {
	EnabledFlag bool
	Host        string
	Port        int
	Mode        string // none | starttls | tls
	Username    string
	Secret      string
	From        string
}

func (c SMTPConfig) Enabled() bool { return c.EnabledFlag && strings.TrimSpace(c.Host) != "" }

// Send delivers one plain-text message. It never logs the body.
func (c SMTPConfig) Send(to, subject, body string) error {
	if !c.Enabled() {
		return errors.New("SMTP is not configured")
	}
	toAddr, err := mail.ParseAddress(to)
	if err != nil {
		return errors.New("recipient email is invalid")
	}
	from := c.From
	if from == "" {
		from = "no-reply@localhost"
	}
	fromAddr, err := mail.ParseAddress(from)
	if err != nil {
		fromAddr = &mail.Address{Address: from}
	}
	subject = strings.NewReplacer("\r", " ", "\n", " ").Replace(subject)
	msg := "From: " + fromAddr.String() + "\r\n" +
		"To: " + toAddr.String() + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\n" +
		"\r\n" + body

	addr := net.JoinHostPort(c.Host, fmt.Sprintf("%d", c.Port))
	var client *smtp.Client
	switch c.Mode {
	case "tls":
		conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12})
		if err != nil {
			return fmt.Errorf("smtp tls dial: %w", err)
		}
		client, err = smtp.NewClient(conn, c.Host)
		if err != nil {
			return fmt.Errorf("smtp client: %w", err)
		}
	case "starttls", "none", "":
		var err error
		client, err = smtp.Dial(addr)
		if err != nil {
			return fmt.Errorf("smtp dial: %w", err)
		}
		if c.Mode == "starttls" {
			if err := client.StartTLS(&tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}); err != nil {
				_ = client.Close()
				return fmt.Errorf("smtp starttls: %w", err)
			}
		}
	default:
		return fmt.Errorf("unknown SMTP TLS mode %q", c.Mode)
	}
	defer func() { _ = client.Close() }()

	if c.Username != "" {
		auth := smtp.PlainAuth("", c.Username, c.Secret, c.Host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	if err := client.Mail(fromAddr.Address); err != nil {
		return fmt.Errorf("smtp mail from: %w", err)
	}
	if err := client.Rcpt(toAddr.Address); err != nil {
		return fmt.Errorf("smtp rcpt: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		_ = w.Close()
		return fmt.Errorf("smtp write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp close data: %w", err)
	}
	return client.Quit()
}
