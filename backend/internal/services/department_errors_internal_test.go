package services

import (
	"errors"
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// Unique index chặn request chen vào giữa lúc kiểm mã / trưởng phòng và lúc ghi: phải ra 409, không phải 500.
// (Khó tạo đúng khoảnh khắc chen bằng request thật nên kiểm hàm đổi lỗi trực tiếp.)
func TestConflictOnDuplicate(t *testing.T) {
	var appErr *apperr.Error
	if err := conflictOnDuplicate(repository.ErrDuplicate); !errors.As(err, &appErr) || appErr.Status != http.StatusConflict {
		t.Errorf("ErrDuplicate → %v; muốn 409", err)
	}
	other := errors.New("db down")
	if err := conflictOnDuplicate(other); !errors.Is(err, other) || errors.As(err, &appErr) {
		t.Errorf("lỗi khác phải giữ nguyên (500), được %v", err)
	}
}
