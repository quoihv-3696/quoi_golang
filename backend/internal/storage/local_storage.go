package storage

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// LocalStorage lưu tệp trên ổ đĩa theo dạng <root>/yyyy/mm/<id ngẫu nhiên><đuôi>.
type LocalStorage struct {
	root     string
	maxBytes int64
	now      func() time.Time
}

func NewLocal(root string, maxBytes int64) (*LocalStorage, error) {
	if maxBytes <= 0 {
		return nil, fmt.Errorf("giới hạn kích thước tệp phải dương, nhận %d", maxBytes)
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return nil, fmt.Errorf("tạo thư mục lưu trữ %s: %w", abs, err)
	}
	return &LocalStorage{root: abs, maxBytes: maxBytes, now: time.Now}, nil
}

// Save kiểm loại tệp theo nội dung, ghi ra tệp tạm rồi mới đổi tên, nên tệp lỗi không bao giờ nằm lại.
func (s *LocalStorage) Save(ctx context.Context, fileName string, r io.Reader) (Stored, error) {
	br := bufio.NewReaderSize(r, 512)
	head, err := br.Peek(512)
	if err != nil && !errors.Is(err, io.EOF) {
		return Stored{}, err
	}
	mimeType := http.DetectContentType(head)
	ext, ok := allowedTypes[mimeType]
	if !ok {
		return Stored{}, ErrUnsupportedType
	}

	id, err := randomID()
	if err != nil {
		return Stored{}, err
	}
	rel := filepath.ToSlash(filepath.Join(s.now().Format("2006/01"), id+ext))
	dst := filepath.Join(s.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return Stored{}, err
	}

	tmp, err := os.CreateTemp(filepath.Dir(dst), ".upload-*")
	if err != nil {
		return Stored{}, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // không còn tác dụng sau khi Rename thành công

	n, err := io.Copy(tmp, io.LimitReader(br, s.maxBytes+1))
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return Stored{}, err
	}
	if n > s.maxBytes {
		return Stored{}, ErrTooLarge
	}
	if err := ctx.Err(); err != nil {
		return Stored{}, err
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return Stored{}, err
	}
	return Stored{Path: rel, FileName: baseName(fileName), MimeType: mimeType, Size: n}, nil
}

func (s *LocalStorage) Open(path string) (io.ReadCloser, error) {
	full, err := s.resolve(path)
	if err != nil {
		return nil, err
	}
	return os.Open(full)
}

// Delete xóa tệp; tệp không tồn tại thì coi như đã xóa.
func (s *LocalStorage) Delete(path string) error {
	full, err := s.resolve(path)
	if err != nil {
		return err
	}
	if err := os.Remove(full); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// resolve chặn đường dẫn tuyệt đối và "..", bảo đảm chỉ đọc / xóa được tệp trong thư mục gốc.
func (s *LocalStorage) resolve(path string) (string, error) {
	if path == "" || filepath.IsAbs(path) || strings.Contains(path, `\`) {
		return "", ErrInvalidPath
	}
	clean := filepath.Clean(filepath.FromSlash(path))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", ErrInvalidPath
	}
	return filepath.Join(s.root, clean), nil
}

// baseName bỏ phần thư mục của tên tệp gốc, kể cả đường dẫn kiểu Windows ("C:\\a\\b.pdf" → "b.pdf").
func baseName(name string) string {
	return filepath.Base(strings.ReplaceAll(name, `\`, "/"))
}

func randomID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
