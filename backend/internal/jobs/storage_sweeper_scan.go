package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"regexp"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
)

// generatedPath khớp đúng tên tệp storage.Save sinh ra: yyyy/mm/<32 hex><.pdf|.jpg|.png> hoặc tệp tạm yyyy/mm/.upload-*.
// Mọi đường dẫn khác không thuộc quyền dọn của hệ thống.
var generatedPath = regexp.MustCompile(`^\d{4}/\d{2}/(?:[0-9a-f]{32}\.(?:pdf|jpg|png)|\.upload-[^/]+)$`)

// errCapReached dừng lượt duyệt khi đã xóa đủ SweepMaxDeletes tệp.
var errCapReached = errors.New("chạm trần số tệp xóa mỗi lượt")

type candidate struct {
	rel    string
	isTemp bool
}

func (s *StorageSweeper) sweep(ctx context.Context) (Result, error) {
	var res Result
	// Phân giải symlink của root (vd. current -> releases/x), nếu không WalkDir chỉ thấy chính symlink.
	root, err := filepath.EvalSymlinks(s.root)
	if err != nil {
		slog.Warn("bỏ lượt dọn tệp: không phân giải được thư mục lưu trữ", slog.String("root", s.root), slog.Any("error", err))
		return res, nil
	}
	files, err := storage.NewLocal(root, 1) // maxBytes chỉ dùng khi Save, ở đây chỉ duyệt và xóa
	if err != nil {
		return res, err
	}
	repo := repository.NewStorageSweepRepository(s.db)

	var batch []candidate
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		paths := make([]string, len(batch))
		for i, c := range batch {
			paths[i] = c.rel
		}
		refs, err := repo.ReferencedPaths(ctx, paths)
		if err != nil {
			return fmt.Errorf("kiểm tham chiếu tệp: %w", err)
		}
		for _, c := range batch {
			if _, used := refs[c.rel]; used {
				continue
			}
			if res.Deleted >= s.maxDeletes {
				res.Capped = true
				return errCapReached
			}
			if err := files.Delete(c.rel); err != nil {
				slog.Warn("không xóa được tệp mồ côi", slog.String("path", c.rel), slog.Any("error", err))
				continue
			}
			res.Deleted++
			if c.isTemp {
				res.TempDeleted++
			}
		}
		batch = batch[:0]
		return nil
	}

	cutoff := s.now().Add(-s.minAge)
	err = files.Walk(func(rel string, modTime time.Time, isTemp bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		res.Scanned++
		if !generatedPath.MatchString(rel) {
			res.Skipped++
			slog.Debug("bỏ qua tệp không đúng mẫu tên của storage", slog.String("path", rel))
			return nil
		}
		if !modTime.Before(cutoff) {
			return nil
		}
		batch = append(batch, candidate{rel: rel, isTemp: isTemp})
		if len(batch) >= sweepBatch {
			return flush()
		}
		return nil
	})
	if err == nil {
		err = flush()
	}
	if errors.Is(err, errCapReached) {
		slog.Warn("dọn tệp mồ côi chạm trần, dừng xóa; lượt sau dọn tiếp", slog.Int("max_deletes", s.maxDeletes))
		err = nil
	}
	if err != nil {
		return res, err
	}
	if res.Skipped > 0 {
		slog.Info("có tệp không đúng mẫu tên, đã giữ nguyên", slog.Int("skipped", res.Skipped))
	}

	res.MissingRows, err = s.reportMissing(ctx, repo, files)
	return res, err
}
