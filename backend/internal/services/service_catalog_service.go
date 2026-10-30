package services

import (
	"context"
	"errors"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// ServiceCatalogService là danh mục dịch vụ công khai cho công dân: chỉ dịch vụ đang nhận hồ sơ (bật, chưa xóa).
type ServiceCatalogService struct {
	categories *repository.ServiceCategoryRepository
	services   *repository.ServiceTypeRepository
}

func NewServiceCatalogService(store *repository.ServiceTypeStore) *ServiceCatalogService {
	return &ServiceCatalogService{categories: store.Categories, services: store.Services}
}

// Categories trả nhóm có dịch vụ đang nhận hồ sơ, theo thứ tự hiển thị.
func (s *ServiceCatalogService) Categories(ctx context.Context) ([]models.ServiceCategory, error) {
	return s.categories.ListWithActiveServices(ctx)
}

// List trả dịch vụ đang nhận hồ sơ, xếp theo tên; q tìm không dấu theo tên / mã, categoryID 0 = mọi nhóm.
func (s *ServiceCatalogService) List(ctx context.Context, q string, categoryID uint, p pagination.Page) ([]repository.ServiceTypeRow, int64, error) {
	if err := validateKeyword(q); err != nil {
		return nil, 0, err
	}
	active := true
	return s.services.List(ctx, repository.ServiceTypeFilter{Q: q, CategoryID: categoryID, IsActive: &active, OrderByName: true}, p)
}

// Get trả dịch vụ đang nhận hồ sơ; không có, đã xóa hoặc đang tắt đều là 404.
func (s *ServiceCatalogService) Get(ctx context.Context, id uint) (*repository.ServiceTypeRow, error) {
	row, err := s.services.Find(ctx, id)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && !row.IsActive) {
		return nil, apperr.NotFound(msgServiceNotFound)
	}
	return row, err
}
