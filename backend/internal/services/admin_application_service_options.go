package services

import (
	"context"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
)

// ServiceOptions trả mọi dịch vụ cho bộ lọc "dịch vụ" của danh sách hồ sơ, cho mọi role cán bộ (API quản lý dịch vụ
// chỉ dành cho manager / super admin). Gồm cả dịch vụ đang tắt và đã xóa mềm vì hồ sơ cũ của chúng vẫn còn.
func (s *AdminApplicationService) ServiceOptions(ctx context.Context) ([]dto.AdminServiceOption, error) {
	rows, err := s.store.Services.Options(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]dto.AdminServiceOption, len(rows))
	for i, r := range rows {
		items[i] = dto.AdminServiceOption{ID: r.ID, Name: r.Name, Deleted: r.Deleted}
	}
	return items, nil
}
