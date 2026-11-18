package services

import (
	"context"
	"fmt"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
)

// CatalogNamespace là namespace Redis của cache danh mục công khai (key cache:catalog:v<n>:…, version cache:catalog:ver).
const CatalogNamespace = "cache:catalog"

const (
	// catalogListTTL cho nhóm dịch vụ và trang danh sách; catalogDetailTTL ngắn hơn vì chi tiết mang updated_at làm
	// service_version khi nộp hồ sơ: lỡ invalidate hỏng (Redis treo / mất kết nối lúc INCR) thì bản cũ chỉ sống tối đa
	// chừng ấy.
	catalogListTTL   = 5 * time.Minute
	catalogDetailTTL = time.Minute
	// catalogMaxCachedPage: chỉ cache 10 trang đầu, với size mặc định hoặc tối đa (trang chủ frontend đọc mọi trang với
	// size tối đa). Tham số khác đọc thẳng DB: page tới 100000 × size 1..100 × category_id tùy ý mà cache hết thì số key
	// không có trần, trong khi Redis chạy noeviction chung với blacklist đăng xuất.
	catalogMaxCachedPage = 10
)

// CatalogInvalidator đánh dấu cache danh mục công khai đã cũ (cache.VersionedCache). Gọi SAU khi thay đổi đã commit;
// không trả lỗi vì thay đổi đã xong. nil = không có cache.
type CatalogInvalidator interface {
	Invalidate(ctx context.Context)
}

// invalidateCatalog gọi sau mọi thay đổi nhóm / dịch vụ / phòng ban hiển thị trên danh mục công khai.
func invalidateCatalog(ctx context.Context, inv CatalogInvalidator) {
	if inv != nil {
		inv.Invalidate(ctx)
	}
}

const catalogCategoriesKey = "categories"

// catalogListKey trả key của trang danh sách; false = không cache tổ hợp này (xem catalogMaxCachedPage).
func catalogListKey(categoryID uint, p pagination.Page) (string, bool) {
	if p.Page > catalogMaxCachedPage || (p.Size != pagination.DefaultSize && p.Size != pagination.MaxSize) {
		return "", false
	}
	return fmt.Sprintf("services:c%d:p%d:s%d", categoryID, p.Page, p.Size), true
}

func catalogDetailKey(id uint) string { return fmt.Sprintf("service:%d", id) }
