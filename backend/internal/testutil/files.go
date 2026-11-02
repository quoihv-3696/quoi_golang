package testutil

import "bytes"

// PDF trả nội dung giả có chữ ký pdf, dài size byte (tối thiểu bằng phần đầu), để test upload.
func PDF(size int) []byte {
	return pad([]byte("%PDF-1.7\n"), size)
}

// PNG trả nội dung giả có chữ ký png, dài size byte (tối thiểu bằng phần đầu).
func PNG(size int) []byte {
	return pad([]byte("\x89PNG\r\n\x1a\n"), size)
}

func pad(head []byte, size int) []byte {
	if size <= len(head) {
		return head
	}
	return append(head, bytes.Repeat([]byte{'a'}, size-len(head))...)
}
