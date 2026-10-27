package mailer

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSMTPMailer_RejectedRecipientStopsBeforeData(t *testing.T) {
	stub := startSMTPStubReplying(t, map[string]string{"RCPT": "550 5.1.1 mailbox unavailable"})
	m, err := NewSMTP(stub.addr, "no-reply@dvc.local")
	if err != nil {
		t.Fatal(err)
	}
	err = m.Send(context.Background(), Message{To: []string{"an@example.com"}, Subject: "x", Body: "y"})
	if err == nil || !strings.Contains(err.Error(), "RCPT TO an@example.com") || !strings.Contains(err.Error(), "550") {
		t.Fatalf("err = %v, muốn lỗi RCPT TO kèm mã 550", err)
	}
	if n := len(stub.data); n != 0 {
		t.Errorf("người nhận bị từ chối mà vẫn gửi %d nội dung DATA", n)
	}
}

func TestSMTPMailer_RejectedDataReturnsError(t *testing.T) {
	stub := startSMTPStubReplying(t, map[string]string{"DATA": "554 5.5.0 transaction failed"})
	m, err := NewSMTP(stub.addr, "no-reply@dvc.local")
	if err != nil {
		t.Fatal(err)
	}
	err = m.Send(context.Background(), Message{To: []string{"an@example.com"}, Subject: "x", Body: "y"})
	if err == nil || !strings.Contains(err.Error(), "SMTP DATA") {
		t.Errorf("err = %v, muốn lỗi SMTP DATA", err)
	}
}

func TestSMTPMailer_SilentServerHitsDeadline(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() { close(done); _ = ln.Close() })
	go func() {
		// Nhận kết nối nhưng không bao giờ gửi lời chào SMTP.
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		<-done
	}()

	m, err := NewSMTP(ln.Addr().String(), "no-reply@dvc.local")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	err = m.Send(ctx, Message{To: []string{"an@example.com"}, Subject: "x"})
	if err == nil {
		t.Fatal("server im lặng phải báo lỗi khi hết deadline")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("Send treo %v, muốn dừng theo deadline của ctx", elapsed)
	}
}

// Job nền gọi Send với context.Background() (không deadline): server treo thì Send vẫn phải dừng theo timeout mặc định.
func TestSMTPMailer_ContextWithoutDeadlineUsesDefaultTimeout(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() { close(done); _ = ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		<-done
	}()

	m, err := NewSMTP(ln.Addr().String(), "no-reply@dvc.local")
	if err != nil {
		t.Fatal(err)
	}
	if m.timeout != defaultSendTimeout || defaultSendTimeout != 30*time.Second {
		t.Fatalf("timeout mặc định = %v, muốn 30s", m.timeout)
	}
	m.timeout = 300 * time.Millisecond
	result := make(chan error, 1)
	go func() { result <- m.Send(context.Background(), Message{To: []string{"an@example.com"}, Subject: "x"}) }()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("server im lặng phải báo lỗi khi hết timeout mặc định")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Send với context không deadline treo quá 5s, muốn dừng theo timeout mặc định")
	}
}

func TestFakeMailer_ConcurrentSendAndRead(t *testing.T) {
	f := &FakeMailer{}
	const senders = 50
	var wg sync.WaitGroup
	for range senders {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := f.Send(context.Background(), Message{To: []string{"a@x.com"}, Subject: "x"}); err != nil {
				t.Errorf("Send: %v", err)
			}
		}()
		go func() {
			defer wg.Done()
			_ = f.Sent()
		}()
	}
	wg.Wait()
	if got := len(f.Sent()); got != senders {
		t.Errorf("số email ghi nhận = %d, muốn %d", got, senders)
	}
}

// Hủy ctx không có deadline (vd client ngắt request) cũng phải dừng phiên SMTP đang treo.
func TestSMTPMailer_CanceledContextStopsHungSession(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() { close(done); _ = ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		<-done
	}()

	m, err := NewSMTP(ln.Addr().String(), "no-reply@dvc.local")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	start := time.Now()
	err = m.Send(ctx, Message{To: []string{"an@example.com"}, Subject: "x"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, muốn bọc context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("Send treo %v sau khi ctx bị hủy", elapsed)
	}
}
