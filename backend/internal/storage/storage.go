package storage

import (
	"context"
	"errors"
	"io"
	"maps"
	"slices"
)

var (
	// ErrUnsupportedType: nội dung tệp không phải pdf, jpeg hay png (kiểm theo nội dung, không theo đuôi tên).
	ErrUnsupportedType = errors.New("loại tệp không được hỗ trợ")
	// ErrTooLarge: tệp vượt giới hạn kích thước cấu hình (MAX_UPLOAD_MB).
	ErrTooLarge = errors.New("tệp vượt quá dung lượng cho phép")
	// ErrInvalidPath: đường dẫn lưu trữ không hợp lệ hoặc trỏ ra ngoài thư mục gốc.
	ErrInvalidPath = errors.New("đường dẫn tệp không hợp lệ")
)

// Stored mô tả một tệp đã lưu; Path là đường dẫn tương đối dùng để ghi vào DB.
type Stored struct {
	Path     string
	FileName string
	MimeType string
	Size     int64
}

// Storage lưu tệp đính kèm hồ sơ. Tệp không được serve tĩnh; handler phải kiểm quyền rồi mới Open.
type Storage interface {
	Save(ctx context.Context, fileName string, r io.Reader) (Stored, error)
	Open(path string) (io.ReadCloser, error)
	Delete(path string) error
}

// allowedTypes là các MIME type được nhận, kèm đuôi tệp khi lưu.
var allowedTypes = map[string]string{
	"application/pdf": ".pdf",
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
}

// AllowedTypes trả các MIME type được nhận, đã sắp xếp; nguồn cho GET /upload-limits.
func AllowedTypes() []string {
	return slices.Sorted(maps.Keys(allowedTypes))
}
