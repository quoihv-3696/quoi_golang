package services

import (
	"context"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// resolveAdminTab kiểm tab của danh sách / số liệu hồ sơ phía cán bộ. Rỗng: super admin all, còn lại holding; staff
// không có tab all.
func resolveAdminTab(staff *models.StaffAccount, tab string) (string, error) {
	switch tab {
	case "":
		if staff.Role == models.RoleSuperAdmin {
			return repository.TabAll, nil
		}
		return repository.TabHolding, nil
	case repository.TabHolding, repository.TabHandled:
		return tab, nil
	case repository.TabAll:
		if staff.Role == models.RoleStaff {
			return "", apperr.Invalid("tab", "Cán bộ chỉ xem được tab holding hoặc handled")
		}
		return tab, nil
	}
	return "", apperr.Invalid("tab", "Tab phải là holding, handled hoặc all")
}

// StatusCounts đếm hồ sơ của tab theo từng trạng thái bằng một truy vấn (thẻ số liệu ở trang tổng quan), cùng phạm vi
// và cách kiểm tab như List.
func (s *AdminApplicationService) StatusCounts(ctx context.Context, staff *models.StaffAccount,
	tab string) (dto.ApplicationStatusCountsResponse, error) {
	t, err := resolveAdminTab(staff, tab)
	if err != nil {
		return dto.ApplicationStatusCountsResponse{}, err
	}
	counts, err := s.store.Applications.AdminStatusCounts(ctx, scopeOf(staff), repository.AdminApplicationFilter{Tab: t})
	if err != nil {
		return dto.ApplicationStatusCountsResponse{}, err
	}
	return dto.ApplicationStatusCountsResponse{
		Received:           counts[models.StatusReceived],
		Processing:         counts[models.StatusProcessing],
		SupplementRequired: counts[models.StatusSupplementRequired],
		Approved:           counts[models.StatusApproved],
		Rejected:           counts[models.StatusRejected],
	}, nil
}
