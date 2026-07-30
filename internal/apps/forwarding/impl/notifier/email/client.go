package email

import (
	"context"
	"crypto/tls"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"alert-forwarder/internal/config"
)

type Client struct {
	SMTP    config.SMTPConfig
	Timeout time.Duration
}

const (
	PayloadKeySubject  = "subject"
	PayloadKeyHTML     = "html"
	defaultSMTPTimeout = 10 * time.Second
)

func NewClient(smtpConfig config.SMTPConfig, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = defaultSMTPTimeout
	}

	return &Client{
		SMTP:    smtpConfig,
		Timeout: timeout,
	}
}

func (c *Client) Send(ctx context.Context, receiver config.ReceiverConfig, payload map[string]any) error {
	client := c
	if client == nil {
		client = NewClient(config.SMTPConfig{}, defaultSMTPTimeout)
	}
	if strings.TrimSpace(receiver.SMTP.Host) != "" {
		cloned := *client
		cloned.SMTP = receiver.SMTP
		if strings.TrimSpace(receiver.Timeout) != "" {
			timeout, err := time.ParseDuration(receiver.Timeout)
			if err != nil {
				return fmt.Errorf("invalid smtp timeout: %w", err)
			}
			cloned.Timeout = timeout
		}
		client = &cloned
	}
	return client.send(ctx, receiver, payload)
}

func (c *Client) send(ctx context.Context, receiver config.ReceiverConfig, payload map[string]any) error {
	if len(receiver.To) == 0 {
		return fmt.Errorf("receiver to is required")
	}

	if strings.TrimSpace(c.SMTP.Host) == "" {
		return fmt.Errorf("smtp host is required")
	}
	if c.SMTP.Port == 0 {
		return fmt.Errorf("smtp port is required")
	}

	from := firstNonEmpty(c.SMTP.From, c.SMTP.Username)
	if from == "" {
		return fmt.Errorf("smtp from is required")
	}

	subject, htmlBody, err := parsePayload(payload)
	if err != nil {
		return err
	}

	session, err := c.dial(ctx)
	if err != nil {
		return err
	}
	defer session.Close()

	if c.SMTP.Username != "" {
		if err := session.SetDeadline(ctx); err != nil {
			return fmt.Errorf("set smtp deadline: %w", err)
		}
		if ok, _ := session.Client.Extension("AUTH"); !ok {
			return fmt.Errorf("smtp server does not advertise AUTH")
		}

		auth := smtp.PlainAuth("", c.SMTP.Username, c.SMTP.Password, c.SMTP.Host)
		if err := session.Client.Auth(auth); err != nil {
			return fmt.Errorf("authenticate smtp session: %w", err)
		}
	}

	if err := session.SetDeadline(ctx); err != nil {
		return fmt.Errorf("set smtp deadline: %w", err)
	}
	if err := session.Client.Mail(from); err != nil {
		return fmt.Errorf("set smtp sender: %w", err)
	}
	for _, recipient := range receiver.To {
		recipient = strings.TrimSpace(recipient)
		if recipient == "" {
			continue
		}
		if err := session.SetDeadline(ctx); err != nil {
			return fmt.Errorf("set smtp deadline: %w", err)
		}
		if err := session.Client.Rcpt(recipient); err != nil {
			return fmt.Errorf("set smtp recipient %q: %w", recipient, err)
		}
	}

	if err := session.SetDeadline(ctx); err != nil {
		return fmt.Errorf("set smtp deadline: %w", err)
	}
	writer, err := session.Client.Data()
	if err != nil {
		return fmt.Errorf("open smtp data writer: %w", err)
	}

	if err := session.SetDeadline(ctx); err != nil {
		_ = writer.Close()
		return fmt.Errorf("set smtp deadline: %w", err)
	}
	if _, err := writer.Write([]byte(buildMessage(from, receiver.To, subject, htmlBody))); err != nil {
		_ = writer.Close()
		return fmt.Errorf("write smtp message: %w", err)
	}
	if err := session.SetDeadline(ctx); err != nil {
		_ = writer.Close()
		return fmt.Errorf("set smtp deadline: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("close smtp data writer: %w", err)
	}

	if err := session.SetDeadline(ctx); err != nil {
		return fmt.Errorf("set smtp deadline: %w", err)
	}
	if err := session.Client.Quit(); err != nil {
		return fmt.Errorf("close smtp session: %w", err)
	}
	session.Closed = true

	return nil
}

type smtpSession struct {
	Client           *smtp.Client
	Conn             net.Conn
	Closed           bool
	Timeout          time.Duration
	stopContextWatch func()
}

func (c *Client) dial(ctx context.Context) (*smtpSession, error) {
	conn, err := c.dialConn(ctx)
	if err != nil {
		return nil, err
	}

	stopWatch := watchConnOnContext(ctx, conn)

	if err := setConnDeadline(conn, ctx, c.timeout()); err != nil {
		stopWatch()
		_ = conn.Close()
		return nil, fmt.Errorf("set smtp deadline: %w", err)
	}

	client, err := smtp.NewClient(conn, c.SMTP.Host)
	if err != nil {
		stopWatch()
		_ = conn.Close()
		return nil, fmt.Errorf("create smtp client: %w", err)
	}

	return &smtpSession{
		Client:           client,
		Conn:             conn,
		Timeout:          c.timeout(),
		stopContextWatch: stopWatch,
	}, nil
}

func buildMessage(from string, to []string, subject, htmlBody string) string {
	headers := []string{
		"From: " + from,
		"To: " + strings.Join(to, ", "),
		"Subject: " + mime.BEncoding.Encode("UTF-8", subject),
		"MIME-Version: 1.0",
		"Content-Type: text/html; charset=UTF-8",
	}

	return strings.Join(headers, "\r\n") + "\r\n\r\n" + htmlBody
}

func parsePayload(payload map[string]any) (string, string, error) {
	subject, ok := payload[PayloadKeySubject].(string)
	if !ok || strings.TrimSpace(subject) == "" {
		return "", "", fmt.Errorf("payload %q is required", PayloadKeySubject)
	}

	htmlBody, ok := payload[PayloadKeyHTML].(string)
	if !ok || strings.TrimSpace(htmlBody) == "" {
		return "", "", fmt.Errorf("payload %q is required", PayloadKeyHTML)
	}

	return subject, htmlBody, nil
}

func (c *Client) dialConn(ctx context.Context) (net.Conn, error) {
	addr := net.JoinHostPort(c.SMTP.Host, strconv.Itoa(c.SMTP.Port))
	dialer := &net.Dialer{Timeout: defaultSMTPTimeout}
	dialer.Timeout = c.timeout()
	dialer.Deadline = effectiveDeadline(time.Now(), c.timeout(), ctx)

	rawConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		if c.SMTP.UseTLS {
			return nil, fmt.Errorf("dial tls smtp server: %w", err)
		}
		return nil, fmt.Errorf("dial smtp server: %w", err)
	}

	if !c.SMTP.UseTLS {
		return rawConn, nil
	}

	tlsConn := tls.Client(rawConn, &tls.Config{
		MinVersion: tls.VersionTLS12,
		ServerName: c.SMTP.Host,
	})
	if err := setConnDeadline(tlsConn, ctx, c.timeout()); err != nil {
		_ = rawConn.Close()
		return nil, fmt.Errorf("set smtp deadline: %w", err)
	}
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		_ = rawConn.Close()
		return nil, fmt.Errorf("dial tls smtp server: %w", err)
	}

	return tlsConn, nil
}

func (s *smtpSession) SetDeadline(ctx context.Context) error {
	return setConnDeadline(s.Conn, ctx, s.Timeout)
}

func (s *smtpSession) Close() error {
	if s == nil {
		return nil
	}
	if s.stopContextWatch != nil {
		s.stopContextWatch()
	}
	if s.Closed || s.Client == nil {
		return nil
	}
	s.Closed = true
	return s.Client.Close()
}

func setConnDeadline(conn net.Conn, ctx context.Context, timeout time.Duration) error {
	return conn.SetDeadline(effectiveDeadline(time.Now(), timeout, ctx))
}

func watchConnOnContext(ctx context.Context, conn net.Conn) func() {
	done := make(chan struct{})

	go func() {
		select {
		case <-ctx.Done():
			_ = conn.SetDeadline(time.Now())
			_ = conn.Close()
		case <-done:
		}
	}()

	return func() {
		close(done)
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func (c *Client) timeout() time.Duration {
	if c == nil || c.Timeout <= 0 {
		return defaultSMTPTimeout
	}

	return c.Timeout
}

func effectiveDeadline(now time.Time, timeout time.Duration, ctx context.Context) time.Time {
	if timeout <= 0 {
		timeout = defaultSMTPTimeout
	}

	deadline := now.Add(timeout)
	if ctx == nil {
		return deadline
	}

	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		return ctxDeadline
	}

	return deadline
}
