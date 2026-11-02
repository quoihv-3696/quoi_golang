package mailer

import (
	"bufio"
	"context"
	"errors"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"strings"
	"testing"
	"time"
)

// smtpStub là SMTP server tối giản chạy trong test: nhận một email rồi đưa lệnh và nội dung qua channel.
type smtpStub struct {
	addr     string
	commands chan []string
	data     chan string
}

func startSMTPStub(t *testing.T) *smtpStub {
	t.Helper()
	return startSMTPStubReplying(t, nil)
}

// startSMTPStubReplying như startSMTPStub, nhưng trả dòng replies[LỆNH] thay cho "250 ok" (vd. RCPT bị 550).
func startSMTPStubReplying(t *testing.T, replies map[string]string) *smtpStub {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	s := &smtpStub{addr: ln.Addr().String(), commands: make(chan []string, 1), data: make(chan string, 1)}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		r, w := bufio.NewReader(conn), conn
		reply := func(line string) { _, _ = io.WriteString(w, line+"\r\n") }
		reply("220 stub")
		var cmds []string
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			cmd := strings.TrimSpace(line)
			cmds = append(cmds, cmd)
			verb := strings.ToUpper(strings.SplitN(cmd, " ", 2)[0])
			switch {
			case replies[verb] != "":
				reply(replies[verb])
			case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
				reply("250 stub")
			case cmd == "DATA":
				reply("354 go")
				var body strings.Builder
				for {
					l, err := r.ReadString('\n')
					if err != nil || l == ".\r\n" {
						break
					}
					body.WriteString(l)
				}
				s.data <- body.String()
				reply("250 queued")
			case cmd == "QUIT":
				s.commands <- cmds
				reply("221 bye")
				return
			default:
				reply("250 ok")
			}
		}
	}()
	return s
}

func TestSMTPMailer_SendsUTF8Mail(t *testing.T) {
	stub := startSMTPStub(t)
	m, err := NewSMTP(stub.addr, "Dịch vụ công <no-reply@dvc.local>")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	msg := Message{To: []string{"an@example.com", "binh@example.com"}, Subject: "Hồ sơ HS-20261027-000001 đã được tiếp nhận",
		Body: "Xin chào Nguyễn Văn An,\nHồ sơ của bạn đã được tiếp nhận."}
	if err := m.Send(ctx, msg); err != nil {
		t.Fatalf("Send: %v", err)
	}

	cmds := strings.Join(<-stub.commands, "\n")
	for _, want := range []string{"MAIL FROM:<no-reply@dvc.local>", "RCPT TO:<an@example.com>", "RCPT TO:<binh@example.com>"} {
		if !strings.Contains(cmds, want) {
			t.Errorf("thiếu lệnh %q trong:\n%s", want, cmds)
		}
	}

	parsed, err := mail.ReadMessage(strings.NewReader(<-stub.data))
	if err != nil {
		t.Fatalf("email không đúng định dạng RFC 5322: %v", err)
	}
	subject, _ := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	body, _ := io.ReadAll(quotedprintable.NewReader(parsed.Body))
	from, _ := mail.ParseAddress(parsed.Header.Get("From"))
	if subject != msg.Subject || strings.TrimRight(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n") != msg.Body || from.Name != "Dịch vụ công" {
		t.Errorf("tiêu đề %q, người gửi %q, nội dung %q; muốn giữ nguyên tiếng Việt", subject, from.Name, body)
	}
	if ct := parsed.Header.Get("Content-Type"); ct != "text/plain; charset=UTF-8" {
		t.Errorf("Content-Type = %q", ct)
	}
}

func TestSMTPMailer_Errors(t *testing.T) {
	if _, err := NewSMTP("localhost:1025", "không phải email"); err == nil {
		t.Error("MAIL_FROM sai định dạng phải báo lỗi")
	}
	m, err := NewSMTP("127.0.0.1:1", "no-reply@dvc.local")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Send(context.Background(), Message{Subject: "x"}); err == nil {
		t.Error("email không có người nhận phải báo lỗi")
	}
	if err := m.Send(context.Background(), Message{To: []string{"a@x.com\r\nBcc: hacker@x.com"}}); err == nil {
		t.Error("địa chỉ có xuống dòng (chèn header) phải bị từ chối")
	}
	if err := m.Send(context.Background(), Message{To: []string{"không phải email"}}); err == nil {
		t.Error("địa chỉ người nhận sai định dạng phải bị từ chối")
	}
	if err := m.Send(context.Background(), Message{To: []string{"a@x.com"}}); err == nil {
		t.Error("SMTP không kết nối được phải báo lỗi")
	}
}

func TestFakeMailer(t *testing.T) {
	f := &FakeMailer{}
	_ = f.Send(context.Background(), Message{To: []string{"a@x.com"}, Subject: "1"})
	sent := f.Sent()
	sent[0].Subject = "bị sửa"
	if got := f.Sent(); len(got) != 1 || got[0].Subject != "1" {
		t.Errorf("Sent() = %+v, muốn 1 email và trả bản sao", got)
	}
	f.Err = errors.New("smtp hỏng")
	if err := f.Send(context.Background(), Message{}); err == nil || len(f.Sent()) != 1 {
		t.Error("Err khác nil thì Send phải trả lỗi và không ghi nhận email")
	}
}

// RCPT TO phải là địa chỉ thuần: người nhận dạng "Tên <email>" mà gửi nguyên chuỗi thì SMTP server từ chối.
func TestSMTPMailer_RecipientWithDisplayNameUsesBareAddress(t *testing.T) {
	stub := startSMTPStub(t)
	m, err := NewSMTP(stub.addr, "no-reply@dvc.local")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.Send(ctx, Message{To: []string{"Nguyễn Văn An <an@example.com>"}, Subject: "x", Body: "y"}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	cmds := strings.Join(<-stub.commands, "\n")
	if !strings.Contains(cmds, "RCPT TO:<an@example.com>") || strings.Contains(cmds, "Nguy") {
		t.Errorf("RCPT TO phải dùng địa chỉ thuần, lệnh gửi:\n%s", cmds)
	}
}
