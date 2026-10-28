package services

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// activityLogFilter kiểm bộ lọc danh sách nhật ký và đổi sang filter của repository; mọi trường sai báo cùng lúc
// (422). Ngày from / to theo giờ Việt Nam, to tính cả ngày đó.
func activityLogFilter(q dto.ActivityLogListQuery) (repository.ActivityLogFilter, error) {
	f := repository.ActivityLogFilter{
		Action:     strings.TrimSpace(q.Action),
		ActorType:  models.ActorType(strings.TrimSpace(q.ActorType)),
		EntityType: strings.TrimSpace(q.EntityType),
		ActorName:  strings.TrimSpace(q.Q),
	}
	fields := map[string]string{}
	if len(f.Action) > maxActivityCodeLen || !validText(f.Action) {
		fields["action"] = "Mã hành động không hợp lệ"
	}
	if len(f.EntityType) > maxActivityCodeLen || !validText(f.EntityType) {
		fields["entity_type"] = "Loại đối tượng không hợp lệ"
	}
	if !validText(f.ActorName) {
		fields["q"] = "Tên người thực hiện chứa ký tự không hợp lệ"
	} else if utf8.RuneCountInString(f.ActorName) > maxActorNameLen {
		fields["q"] = "Tên người thực hiện tối đa 255 ký tự"
	}
	if f.ActorType != "" && f.ActorType != models.ActorCitizen && f.ActorType != models.ActorStaff {
		fields["actor_type"] = "Loại tài khoản phải là citizen hoặc staff"
	}
	if v := strings.TrimSpace(q.ActorID); v != "" {
		// bitSize 63: actor_id là bigint có dấu.
		if id, err := strconv.ParseUint(v, 10, 63); err != nil || id == 0 {
			fields["actor_id"] = "ID người thực hiện phải là số nguyên dương"
		} else if f.ActorType == "" {
			// ID công dân và cán bộ đánh số riêng: thiếu loại tài khoản thì công dân #5 lẫn với cán bộ #5.
			fields["actor_id"] = "Lọc theo ID người thực hiện phải kèm loại tài khoản (actor_type)"
		} else {
			f.ActorID = uint(id)
		}
	}
	if v := strings.TrimSpace(q.From); v != "" {
		if d, ok := parseVietnamDate(v); ok {
			f.From = d
		} else {
			fields["from"] = "Từ ngày phải có dạng YYYY-MM-DD"
		}
	}
	if v := strings.TrimSpace(q.To); v != "" {
		if d, ok := parseVietnamDate(v); ok {
			f.To = d.AddDate(0, 0, 1) // hết ngày to
		} else {
			fields["to"] = "Đến ngày phải có dạng YYYY-MM-DD"
		}
	}
	if !f.From.IsZero() && !f.To.IsZero() && !f.From.Before(f.To) {
		fields["to"] = "Đến ngày phải bằng hoặc sau từ ngày"
	}
	if len(fields) > 0 {
		return repository.ActivityLogFilter{}, apperr.Validation(fields)
	}
	return f, nil
}

// validText: Postgres không nhận chuỗi có byte NUL hoặc UTF-8 sai làm tham số (lỗi 22021 → 500), nên chặn trước bằng 422.
func validText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}
