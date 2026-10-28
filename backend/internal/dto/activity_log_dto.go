package dto

import (
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
)

// ActivityLogListQuery là bộ lọc thô từ query string của GET /api/admin/activity-logs; service kiểm từng trường
// (sai định dạng thì 422 theo đúng tên tham số).
type ActivityLogListQuery struct {
	Action     string `query:"action"`
	ActorType  string `query:"actor_type"`
	ActorID    string `query:"actor_id"`
	EntityType string `query:"entity_type"`
	Q          string `query:"q"`
	From       string `query:"from"`
	To         string `query:"to"`
}

// ActivityLogResponse là một dòng nhật ký. actor_* là null khi không xác định được người thực hiện (vd. đăng nhập
// sai); entity_* là đối tượng bị tác động (vd. tài khoản bị đăng nhập sai).
type ActivityLogResponse struct {
	ID          uint      `json:"id" example:"1"`
	CreatedAt   time.Time `json:"created_at"`
	Action      string    `json:"action" example:"auth.login"`
	ActorType   *string   `json:"actor_type" enums:"citizen,staff" example:"staff"`
	ActorID     *uint     `json:"actor_id" example:"1"`
	ActorName   *string   `json:"actor_name" example:"Quản trị hệ thống"`
	EntityType  *string   `json:"entity_type" example:"staff_account"`
	EntityID    *uint     `json:"entity_id" example:"1"`
	Description string    `json:"description" example:"Cán bộ đăng nhập trang quản trị"`
	IPAddress   *string   `json:"ip_address" example:"203.0.113.10"`
}

// ActivityLogListResponse là trang nhật ký, cùng dạng pagination.List[ActivityLogResponse] (đổi kiểu trực tiếp được);
// khai báo riêng vì swag v1.16 không đọc được kiểu generic của package khác trong annotation.
type ActivityLogListResponse struct {
	Data []ActivityLogResponse `json:"data"`
	Meta pagination.Meta       `json:"meta"`
}

func NewActivityLogResponse(l models.ActivityLog) ActivityLogResponse {
	res := ActivityLogResponse{
		ID: l.ID, CreatedAt: l.CreatedAt, Action: l.Action, ActorID: l.ActorID, ActorName: l.ActorName,
		EntityType: l.EntityType, EntityID: l.EntityID, Description: l.Description, IPAddress: l.IPAddress,
	}
	if l.ActorType != nil {
		actorType := string(*l.ActorType)
		res.ActorType = &actorType
	}
	return res
}

// ActivityActionListResponse bọc danh mục trong "data" như mọi API danh sách (không phân trang nên không có meta).
type ActivityActionListResponse struct {
	Data []ActivityActionResponse `json:"data"`
}

// ActivityActionResponse là một mã hành động kèm nhãn tiếng Việt, dùng cho bộ lọc và cột "Hành động" trên UI.
type ActivityActionResponse struct {
	Code  string `json:"code" example:"auth.login"`
	Label string `json:"label" example:"Đăng nhập"`
}

type PurgeActivityLogsResponse struct {
	Deleted int64 `json:"deleted" example:"128"`
}
