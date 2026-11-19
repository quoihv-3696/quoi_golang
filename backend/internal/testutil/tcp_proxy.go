// Bản sao của notification-service/internal/testutil/tcp_proxy.go (package internal không dùng chung được giữa module); sửa thì
// sửa cả hai.

package testutil

import (
	"net"
	"sync"
	"testing"
)

// Proxy chuyển tiếp TCP tới một đích để test mô phỏng sự cố mạng mà không đụng broker dùng chung: DropAll cắt mọi kết nối
// đang mở (mạng đứt), Pause ngừng đọc dữ liệu client gửi lên (broker treo: write của client nghẽn khi buffer đầy).
type Proxy struct {
	ln     net.Listener
	target string

	mu     sync.Mutex
	conns  map[net.Conn]struct{}
	resume chan struct{} // đóng = đang chuyển tiếp
	paused bool
}

// NewProxy mở proxy ở 127.0.0.1 cổng ngẫu nhiên tới target; đóng khi test xong.
func NewProxy(t *testing.T, target string) *Proxy {
	t.Helper()
	return NewProxyAt(t, "127.0.0.1:0", target)
}

// NewProxyAt như NewProxy nhưng nghe ở addr cho trước (vd. địa chỉ client đang thử nối lại).
func NewProxyAt(t *testing.T, addr, target string) *Proxy {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	resume := make(chan struct{})
	close(resume)
	p := &Proxy{ln: ln, target: target, conns: map[net.Conn]struct{}{}, resume: resume}
	go p.accept()
	t.Cleanup(p.close)
	return p
}

// Addr là host:port client nối vào.
func (p *Proxy) Addr() string { return p.ln.Addr().String() }

// DropAll đóng mọi kết nối đang mở; kết nối mới vẫn được nhận.
func (p *Proxy) DropAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for c := range p.conns {
		_ = c.Close()
	}
	p.conns = map[net.Conn]struct{}{}
}

// Pause ngừng đọc dữ liệu từ client (chiều đích → client vẫn chạy).
func (p *Proxy) Pause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.paused {
		p.paused, p.resume = true, make(chan struct{})
	}
}

func (p *Proxy) close() {
	_ = p.ln.Close()
	p.mu.Lock()
	if p.paused {
		p.paused = false
		close(p.resume)
	}
	p.mu.Unlock()
	p.DropAll()
}

func (p *Proxy) accept() {
	for {
		client, err := p.ln.Accept()
		if err != nil {
			return
		}
		server, err := net.Dial("tcp", p.target)
		if err != nil {
			_ = client.Close()
			continue
		}
		p.mu.Lock()
		p.conns[client], p.conns[server] = struct{}{}, struct{}{}
		p.mu.Unlock()
		go p.pipe(server, client, true)
		go p.pipe(client, server, false)
	}
}

// pipe chép src → dst tới khi một đầu đóng; pausable thì chờ trước mỗi lần đọc khi proxy đang Pause.
func (p *Proxy) pipe(dst, src net.Conn, pausable bool) {
	defer func() { _ = dst.Close(); _ = src.Close() }()
	buf := make([]byte, 32<<10)
	for {
		if pausable {
			p.mu.Lock()
			resume := p.resume
			p.mu.Unlock()
			<-resume
		}
		n, err := src.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}
