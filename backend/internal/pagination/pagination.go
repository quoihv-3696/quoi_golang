package pagination

import (
	"strconv"

	"github.com/labstack/echo/v5"
	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
)

const (
	DefaultSize = 20
	MaxSize     = 100
	// MaxPage chặn số trang quá lớn làm (page-1)*size tràn số và trả sai dữ liệu.
	MaxPage = 100_000
)

// Page là trang được yêu cầu qua query ?page=&size=.
type Page struct {
	Page int
	Size int
}

// Parse đọc page (mặc định 1) và size (mặc định 20, tối đa 100) từ query string.
func Parse(c *echo.Context) (Page, error) {
	p := Page{Page: 1, Size: DefaultSize}
	fields := map[string]string{}
	if v := c.QueryParam("page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxPage {
			fields["page"] = "phải là số nguyên từ 1 đến " + strconv.Itoa(MaxPage)
		}
		p.Page = n
	}
	if v := c.QueryParam("size"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxSize {
			fields["size"] = "phải là số nguyên từ 1 đến " + strconv.Itoa(MaxSize)
		}
		p.Size = n
	}
	if len(fields) > 0 {
		return Page{}, apperr.Validation(fields)
	}
	return p, nil
}

func (p Page) Offset() int {
	return (p.Page - 1) * p.Size
}

// Apply thêm LIMIT / OFFSET của trang vào câu truy vấn.
func Apply(db *gorm.DB, p Page) *gorm.DB {
	return db.Offset(p.Offset()).Limit(p.Size)
}

type Meta struct {
	Page  int   `json:"page" example:"1"`
	Size  int   `json:"size" example:"20"`
	Total int64 `json:"total" example:"57"`
}

// List là định dạng chung của mọi API danh sách: {"data": [...], "meta": {...}}.
type List[T any] struct {
	Data []T  `json:"data"`
	Meta Meta `json:"meta"`
}

// NewList bảo đảm data luôn là mảng (không phải null) khi trang rỗng.
func NewList[T any](items []T, p Page, total int64) List[T] {
	if items == nil {
		items = []T{}
	}
	return List[T]{Data: items, Meta: Meta{Page: p.Page, Size: p.Size, Total: total}}
}
