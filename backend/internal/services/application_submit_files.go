package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
)

// SubmitPart là một ô tệp (file_1..file_N, N = dto.MaxApplicationFiles) của form nộp hồ sơ: tên ô, tên tệp gốc và nội dung.
type SubmitPart struct {
	Name     string
	FileName string
	Content  io.Reader
}

// savedFile là tệp đã lưu vào storage, thuộc trường file fieldKey.
type savedFile struct {
	fieldKey string
	stored   storage.Stored
}

// saveFiles lưu các tệp mà trường file của form dùng, theo thứ tự trường rồi thứ tự công dân gán. Lỗi ở tệp nào thì xóa
// các tệp đã lưu rồi trả lỗi: sai loại → 422 ở trường dùng tệp, quá lớn → 413.
func (s *ApplicationSubmitService) saveFiles(ctx context.Context, sub formschema.Submission, parts []SubmitPart) ([]savedFile, error) {
	byName := make(map[string]SubmitPart, len(parts))
	for _, p := range parts {
		byName[p.Name] = p
	}
	var saved []savedFile
	for _, f := range sub.Fields {
		for _, name := range sub.Files[f.Key] {
			part := byName[name]
			stored, err := s.storage.Save(ctx, part.FileName, part.Content)
			if err != nil {
				s.deleteFiles(saved)
				return nil, saveFileError(f, name, err)
			}
			saved = append(saved, savedFile{fieldKey: f.Key, stored: stored})
		}
	}
	return saved, nil
}

func saveFileError(f formschema.Field, part string, err error) error {
	switch {
	case errors.Is(err, storage.ErrUnsupportedType):
		return apperr.Invalid(f.Key, fmt.Sprintf("%s: tệp ở ô %s chỉ nhận định dạng pdf, jpg hoặc png", f.Label, part))
	case errors.Is(err, storage.ErrTooLarge):
		return apperr.TooLarge(fmt.Sprintf("%s: tệp ở ô %s vượt dung lượng cho phép", f.Label, part))
	}
	return fmt.Errorf("lưu tệp ở ô %s: %w", part, err)
}

// deleteFiles xóa tệp đã lưu khi nộp hồ sơ không thành công.
func (s *ApplicationSubmitService) deleteFiles(files []savedFile) {
	deleteStored(s.storage, files)
}

// deleteStored xóa tệp đã lưu của một thao tác không thành công (nộp hồ sơ, nộp bổ sung); tệp không xóa được chỉ ghi
// log (không còn gì để hoàn tác).
func deleteStored(files storage.Storage, saved []savedFile) {
	for _, f := range saved {
		if err := files.Delete(f.stored.Path); err != nil {
			slog.Error("không xóa được tệp của thao tác lỗi", slog.String("path", f.stored.Path), slog.Any("error", err))
		}
	}
}
