package storage_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
)

var (
	pdfFile  = append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("a"), 100)...)
	pngFile  = append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 100)...)
	jpegFile = append([]byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00"), bytes.Repeat([]byte{1}, 100)...)
)

func newStorage(t *testing.T, maxBytes int64) (*storage.LocalStorage, string) {
	t.Helper()
	root := t.TempDir()
	s, err := storage.NewLocal(root, maxBytes)
	if err != nil {
		t.Fatal(err)
	}
	return s, root
}

// countFiles đếm tệp thật (kể cả tệp tạm) để chắc tệp lỗi không nằm lại trên ổ đĩa.
func countFiles(t *testing.T, root string) int {
	t.Helper()
	n := 0
	err := filepath.WalkDir(root, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestLocalStorage_SavesAllowedTypesByContent(t *testing.T) {
	s, _ := newStorage(t, 1<<20)
	pathPattern := regexp.MustCompile(`^\d{4}/\d{2}/[0-9a-f]{32}\.(pdf|png|jpg)$`)
	cases := []struct {
		name, fileName, mime, ext string
		data                      []byte
	}{
		{"pdf", "to-khai.pdf", "application/pdf", ".pdf", pdfFile},
		{"png", "anh.png", "image/png", ".png", pngFile},
		// Đuôi tên sai không quan trọng: loại tệp lấy theo nội dung.
		{"jpeg đặt tên .png", "chan-dung.png", "image/jpeg", ".jpg", jpegFile},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := s.Save(context.Background(), "../../"+tc.fileName, bytes.NewReader(tc.data))
			if err != nil {
				t.Fatal(err)
			}
			if !pathPattern.MatchString(got.Path) || filepath.Ext(got.Path) != tc.ext {
				t.Errorf("Path = %q, muốn yyyy/mm/<id>%s", got.Path, tc.ext)
			}
			if got.MimeType != tc.mime || got.Size != int64(len(tc.data)) || got.FileName != tc.fileName {
				t.Errorf("Stored = %+v; muốn %s, %d byte, tên gốc không kèm thư mục", got, tc.mime, len(tc.data))
			}
			r, err := s.Open(got.Path)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = r.Close() }()
			if content, _ := io.ReadAll(r); !bytes.Equal(content, tc.data) {
				t.Error("nội dung đọc lại khác nội dung đã lưu")
			}
		})
	}
}

func TestLocalStorage_RejectsUnsupportedTypeWithoutLeavingFiles(t *testing.T) {
	s, root := newStorage(t, 1<<20)
	for name, data := range map[string][]byte{
		"text":  []byte("đây là văn bản, không phải pdf"),
		"html":  []byte("<html><script>alert(1)</script></html>"),
		"empty": {},
	} {
		if _, err := s.Save(context.Background(), name+".pdf", bytes.NewReader(data)); !errors.Is(err, storage.ErrUnsupportedType) {
			t.Errorf("%s: err = %v, muốn ErrUnsupportedType", name, err)
		}
	}
	if n := countFiles(t, root); n != 0 {
		t.Errorf("còn %d tệp sau khi từ chối, muốn 0", n)
	}
}

func TestLocalStorage_RejectsTooLargeWithoutLeavingFiles(t *testing.T) {
	s, root := newStorage(t, int64(len(pdfFile)))
	if _, err := s.Save(context.Background(), "vua-du.pdf", bytes.NewReader(pdfFile)); err != nil {
		t.Fatalf("tệp đúng bằng giới hạn phải được nhận: %v", err)
	}
	big := append(append([]byte{}, pdfFile...), 'x')
	if _, err := s.Save(context.Background(), "qua-lon.pdf", bytes.NewReader(big)); !errors.Is(err, storage.ErrTooLarge) {
		t.Errorf("err = %v, muốn ErrTooLarge", err)
	}
	if n := countFiles(t, root); n != 1 {
		t.Errorf("còn %d tệp, muốn đúng 1 (tệp hợp lệ)", n)
	}
}

func TestLocalStorage_CanceledContextDoesNotSave(t *testing.T) {
	s, root := newStorage(t, 1<<20)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Save(ctx, "a.pdf", bytes.NewReader(pdfFile)); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, muốn context.Canceled", err)
	}
	if n := countFiles(t, root); n != 0 {
		t.Errorf("còn %d tệp, muốn 0", n)
	}
}

func TestLocalStorage_RejectsPathTraversal(t *testing.T) {
	s, _ := newStorage(t, 1<<20)
	for _, p := range []string{"", ".", "..", "../secret", "a/../../secret", "/etc/passwd", `..\secret`} {
		if _, err := s.Open(p); !errors.Is(err, storage.ErrInvalidPath) {
			t.Errorf("Open(%q): err = %v, muốn ErrInvalidPath", p, err)
		}
		if err := s.Delete(p); !errors.Is(err, storage.ErrInvalidPath) {
			t.Errorf("Delete(%q): err = %v, muốn ErrInvalidPath", p, err)
		}
	}
}

func TestLocalStorage_DeleteIsIdempotent(t *testing.T) {
	s, root := newStorage(t, 1<<20)
	got, err := s.Save(context.Background(), "a.pdf", bytes.NewReader(pdfFile))
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		if err := s.Delete(got.Path); err != nil {
			t.Fatalf("Delete lần %d: %v", i+1, err)
		}
	}
	if n := countFiles(t, root); n != 0 {
		t.Errorf("còn %d tệp sau khi xóa", n)
	}
	if _, err := s.Open(got.Path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Open tệp đã xóa: err = %v, muốn not exist", err)
	}
}

func TestAllowedTypes_SortedAndMatchesSaveableTypes(t *testing.T) {
	want := []string{"application/pdf", "image/jpeg", "image/png"}
	if got := storage.AllowedTypes(); !slices.Equal(got, want) {
		t.Errorf("AllowedTypes = %v, muốn %v", got, want)
	}
}
