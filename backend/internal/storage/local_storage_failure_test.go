package storage_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
)

var errDiskGone = errors.New("đọc đứt giữa chừng")

// brokenReader trả đủ data rồi lỗi giữa chừng, giống upload bị ngắt.
type brokenReader struct {
	data []byte
}

func (r *brokenReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, errDiskGone
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

func TestLocalStorage_MidStreamErrorLeavesNoFile(t *testing.T) {
	s, root := newStorage(t, 1<<20)
	// Đủ 512 byte đầu để Peek qua được bước kiểm loại tệp; lỗi xảy ra khi đang copy.
	body := append(append([]byte{}, pdfFile...), bytes.Repeat([]byte("a"), 4096)...)
	_, err := s.Save(context.Background(), "dang-tai.pdf", &brokenReader{data: body})
	if !errors.Is(err, errDiskGone) {
		t.Fatalf("err = %v, muốn lỗi đọc giữa chừng", err)
	}
	if n := countFiles(t, root); n != 0 {
		t.Errorf("còn %d tệp tạm sau khi lỗi, muốn 0", n)
	}
}

func TestLocalStorage_SavedFileIsOwnerOnly(t *testing.T) {
	s, root := newStorage(t, 1<<20)
	got, err := s.Save(context.Background(), "ho-so.pdf", bytes.NewReader(pdfFile))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(got.Path)))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm&0o007 != 0 {
		t.Errorf("quyền tệp = %o, không được đọc/ghi bởi người khác (muốn bit other = 0)", perm)
	}
}

func TestNewLocal_FailsWhenRootIsAFile(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "chan")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := storage.NewLocal(filepath.Join(blocker, "luu-tru"), 1<<20)
	if err == nil || !strings.Contains(err.Error(), "tạo thư mục lưu trữ") {
		t.Errorf("err = %v, muốn lỗi tạo thư mục lưu trữ", err)
	}
}

func TestLocalStorage_DeleteFailureIsReported(t *testing.T) {
	s, root := newStorage(t, 1<<20)
	got, err := s.Save(context.Background(), "a.pdf", bytes.NewReader(pdfFile))
	if err != nil {
		t.Fatal(err)
	}
	// Thay tệp bằng thư mục không rỗng: os.Remove thất bại và không phải lỗi "không tồn tại".
	full := filepath.Join(root, filepath.FromSlash(got.Path))
	if err := os.Remove(full); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(full, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(full, "con.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	err = s.Delete(got.Path)
	if err == nil || errors.Is(err, os.ErrNotExist) {
		t.Errorf("Delete thư mục không rỗng: err = %v, muốn lỗi khác not-exist", err)
	}
}

func TestLocalStorage_StripsWindowsStyleDirectories(t *testing.T) {
	s, _ := newStorage(t, 1<<20)
	got, err := s.Save(context.Background(), `C:\Users\an\..\to-khai.pdf`, bytes.NewReader(pdfFile))
	if err != nil {
		t.Fatal(err)
	}
	if got.FileName != "to-khai.pdf" {
		t.Errorf("FileName = %q, muốn bỏ phần thư mục kiểu Windows", got.FileName)
	}
}

func TestNewLocal_RejectsNonPositiveLimit(t *testing.T) {
	for _, limit := range []int64{0, -1} {
		if _, err := storage.NewLocal(t.TempDir(), limit); err == nil {
			t.Errorf("NewLocal(maxBytes=%d) phải báo lỗi", limit)
		}
	}
}
