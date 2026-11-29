// Package ids sinh định danh dùng trong service.
package ids

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// NewUUID trả UUID v4 dạng chuỗi (8-4-4-4-12), nguồn ngẫu nhiên là crypto/rand.
func NewUUID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Go 1.24+: rand.Read không bao giờ trả lỗi (lỗi hệ thống làm process crash), nhánh này chỉ để thỏa chữ ký.
		panic(fmt.Sprintf("đọc crypto/rand: %v", err))
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
