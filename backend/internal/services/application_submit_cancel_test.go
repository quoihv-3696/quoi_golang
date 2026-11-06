package services_test

import (
	"context"
	"io"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
)

// cancelAfterSaves lưu như storage thật rồi hủy context của request sau lần lưu thứ n: giống client ngắt kết nối ngay
// khi các tệp vừa lên xong, trước lúc transaction chạy.
type cancelAfterSaves struct {
	storage.Storage
	cancel context.CancelFunc
	n      int
	saved  *int
}

func (s cancelAfterSaves) Save(ctx context.Context, name string, r io.Reader) (storage.Stored, error) {
	stored, err := s.Storage.Save(ctx, name, r)
	if *s.saved++; *s.saved == s.n {
		s.cancel()
	}
	return stored, err
}

// Client ngắt sau khi tệp đã lưu: transaction không theo context của request nên vẫn commit, hồ sơ giữ đủ tệp. Nếu
// transaction dùng context đã hủy thì hoặc lỗi rồi xóa tệp (công dân tưởng chưa nộp), hoặc tệ hơn là COMMIT đã chạy mà
// tệp bị xóa.
func TestApplicationSubmit_ClientCancelAfterUploadStillCommitsWithFiles(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	local, err := storage.NewLocal(f.dir, oneMiB)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(asCitizen(f.citizen))
	defer cancel()
	parts := validParts()
	saved := 0
	svc := services.NewApplicationSubmitService(repository.NewApplicationStore(f.db),
		cancelAfterSaves{Storage: local, cancel: cancel, n: len(parts), saved: &saved},
		services.NewActivityLogService(repository.NewActivityLogRepository(f.db)), f.emails)

	result, err := svc.Submit(ctx, f.citizen, f.service.ID, validFormData, "", "", parts)
	if err != nil {
		t.Fatalf("nộp khi client vừa ngắt: %v", err)
	}
	if ctx.Err() == nil {
		t.Fatal("context phải đã bị hủy trước transaction")
	}
	if n := f.count(t, &models.Application{}); n != 1 || result.Code == "" {
		t.Fatalf("có %d hồ sơ, mã %q; muốn 1 hồ sơ có mã", n, result.Code)
	}
	if docs, files := f.count(t, &models.ApplicationDocument{}), len(f.storedFiles(t)); docs != 3 || files != 3 {
		t.Errorf("có %d tài liệu và %d tệp; muốn 3 và 3", docs, files)
	}
}
