package services

import (
	"context"
	"errors"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/cache"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// ServiceCatalogService là danh mục dịch vụ công khai cho công dân: chỉ dịch vụ đang nhận hồ sơ (bật, chưa xóa). Trả
// thẳng DTO công khai để cache giữ đúng thứ trả cho client (không giữ trường nội bộ của dịch vụ); bool = lấy từ cache.
type ServiceCatalogService struct {
	categories *repository.ServiceCategoryRepository
	services   *repository.ServiceTypeRepository
	cache      *cache.VersionedCache
}

// NewServiceCatalogService: c nil = không cache, mọi lần đọc vào DB.
func NewServiceCatalogService(store *repository.ServiceTypeStore, c *cache.VersionedCache) *ServiceCatalogService {
	return &ServiceCatalogService{categories: store.Categories, services: store.Services, cache: c}
}

// Categories trả nhóm có dịch vụ đang nhận hồ sơ, theo thứ tự hiển thị.
func (s *ServiceCatalogService) Categories(ctx context.Context) (dto.PublicCategoryListResponse, bool, error) {
	return cache.Load(ctx, s.cache, catalogCategoriesKey, catalogListTTL,
		func(ctx context.Context) (dto.PublicCategoryListResponse, bool, error) {
			rows, err := s.categories.ListWithActiveServices(ctx)
			if err != nil {
				return dto.PublicCategoryListResponse{}, false, err
			}
			items := make([]dto.PublicCategoryResponse, len(rows))
			for i, row := range rows {
				items[i] = dto.NewPublicCategoryResponse(row)
			}
			return dto.PublicCategoryListResponse{Data: items}, true, nil
		})
}

// List trả dịch vụ đang nhận hồ sơ, xếp theo tên; q tìm không dấu theo tên / mã, categoryID 0 = mọi nhóm. Chỉ cache khi
// không tìm kiếm (q tự do = số key vô hạn), trang nằm trong catalogListKey và kết quả không rỗng (category_id không tồn
// tại cho trang rỗng).
func (s *ServiceCatalogService) List(ctx context.Context, q string, categoryID uint, p pagination.Page) (dto.PublicServiceListResponse, bool, error) {
	if err := validateKeyword(q); err != nil {
		return dto.PublicServiceListResponse{}, false, err
	}
	load := func(ctx context.Context) (dto.PublicServiceListResponse, bool, error) {
		active := true
		rows, total, err := s.services.List(ctx, repository.ServiceTypeFilter{Q: q, CategoryID: categoryID, IsActive: &active,
			OrderByName: true}, p)
		if err != nil {
			return dto.PublicServiceListResponse{}, false, err
		}
		items := make([]dto.PublicServiceSummary, len(rows))
		for i, row := range rows {
			items[i] = dto.NewPublicServiceSummary(row)
		}
		return dto.PublicServiceListResponse(pagination.NewList(items, p, total)), len(items) > 0, nil
	}
	key, cacheable := catalogListKey(categoryID, p)
	if q != "" || !cacheable {
		res, _, err := load(ctx)
		return res, false, err
	}
	return cache.Load(ctx, s.cache, key, catalogListTTL, load)
}

// Get trả dịch vụ đang nhận hồ sơ; không có, đã xóa hoặc đang tắt đều là 404 (không cache).
func (s *ServiceCatalogService) Get(ctx context.Context, id uint) (dto.PublicServiceDetail, bool, error) {
	return cache.Load(ctx, s.cache, catalogDetailKey(id), catalogDetailTTL,
		func(ctx context.Context) (dto.PublicServiceDetail, bool, error) {
			row, err := s.services.Find(ctx, id)
			if errors.Is(err, repository.ErrNotFound) || (err == nil && !row.IsActive) {
				return dto.PublicServiceDetail{}, false, apperr.NotFound(msgServiceNotFound)
			}
			if err != nil {
				return dto.PublicServiceDetail{}, false, err
			}
			detail, err := dto.NewPublicServiceDetail(*row)
			return detail, err == nil, err
		})
}
