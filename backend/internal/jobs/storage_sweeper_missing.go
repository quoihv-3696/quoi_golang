package jobs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
)

// reportMissing duyệt ngược application_documents theo keyset và ghi WARN dòng trỏ tới tệp không còn; không sửa DB.
func (s *StorageSweeper) reportMissing(ctx context.Context, repo *repository.StorageSweepRepository, files *storage.LocalStorage) (int, error) {
	missing := 0
	var before uint
	for {
		rows, err := repo.DocumentsBefore(ctx, before, sweepBatch)
		if err != nil {
			return missing, fmt.Errorf("đọc application_documents: %w", err)
		}
		for _, d := range rows {
			f, err := files.Open(d.StoragePath)
			if err == nil {
				_ = f.Close()
				continue
			}
			if errors.Is(err, fs.ErrNotExist) {
				missing++
				slog.Warn("tài liệu trỏ tới tệp không còn", slog.Uint64("document_id", uint64(d.ID)), slog.String("path", d.StoragePath))
				continue
			}
			slog.Warn("không kiểm tra được tệp tài liệu", slog.Uint64("document_id", uint64(d.ID)), slog.String("path", d.StoragePath), slog.Any("error", err))
		}
		if len(rows) < sweepBatch {
			return missing, nil
		}
		before = rows[len(rows)-1].ID
	}
}
