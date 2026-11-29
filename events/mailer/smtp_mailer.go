package mailer

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"time"
)

// defaultSendTimeout giới hạn một lần gửi khi ctx không có deadline (vd. job nền dùng context.Background()).
const defaultSendTimeout = 30 * time.Second

// SMTPMailer gửi email qua một SMTP server không xác thực (Mailpit khi dev).
type SMTPMailer struct {
	addr    string
	from    *mail.Address
	now     func() time.Time
	timeout time.Duration
}

// NewSMTP nhận địa chỉ gửi dạng "Tên hiển thị <email>" hoặc chỉ email.
func NewSMTP(addr, from string) (*SMTPMailer, error) {
	sender, err := mail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("MAIL_FROM=%q không hợp lệ: %w", from, err)
	}
	return &SMTPMailer{addr: addr, from: sender, now: time.Now, timeout: defaultSendTimeout}, nil
}

func (s *SMTPMailer) Send(ctx context.Context, m Message) error {
	if len(m.To) == 0 {
		return errors.New("email không có người nhận")
	}
	data, err := buildMessage(s.from, s.now(), m)
	if err != nil {
		return err
	}
	// RCPT TO chỉ nhận địa chỉ thuần: "Tên <email>" phải rút về email (build đã kiểm nên parse không lỗi).
	rcpts := make([]string, len(m.To))
	for i, addr := range m.To {
		parsed, err := mail.ParseAddress(addr)
		if err != nil { // không đưa địa chỉ vào lỗi: lỗi này đi vào log / DB / header DLQ
			return fmt.Errorf("địa chỉ người nhận thứ %d không hợp lệ", i+1)
		}
		rcpts[i] = parsed.Address
	}
	// Không có deadline thì SMTP server treo (lúc dial hoặc giữa hội thoại) sẽ giữ Send mãi: đặt hạn mặc định.
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.timeout)
		defer cancel()
	}

	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", s.addr)
	if err != nil {
		return fmt.Errorf("kết nối SMTP %s: %w", s.addr, err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	// ctx bị hủy (kể cả khi không có deadline) thì đóng kết nối để lệnh SMTP đang chờ dừng ngay.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	if err := s.session(conn, rcpts, data); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("gửi email bị dừng: %w (%v)", ctxErr, err)
		}
		return err
	}
	return nil
}

// session chạy hội thoại SMTP trên kết nối đã mở: MAIL FROM, RCPT TO, DATA, QUIT.
func (s *SMTPMailer) session(conn net.Conn, to []string, data []byte) error {
	host, _, _ := net.SplitHostPort(s.addr)
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("mở phiên SMTP: %w", err)
	}
	defer func() { _ = c.Close() }()

	if err := c.Mail(s.from.Address); err != nil {
		return fmt.Errorf("SMTP MAIL FROM: %w", err)
	}
	for _, addr := range to {
		if err := c.Rcpt(addr); err != nil {
			return fmt.Errorf("SMTP RCPT TO: %w", err) // không kèm địa chỉ (dữ liệu cá nhân)
		}
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("SMTP DATA: %w", err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("ghi nội dung email: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("kết thúc nội dung email: %w", err)
	}
	return c.Quit()
}
