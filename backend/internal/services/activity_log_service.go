package services

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// ActivityLogRetentionDays: chỉ được xóa nhật ký cũ hơn số ngày này (tính theo ngày giờ Việt Nam).
const ActivityLogRetentionDays = 30

// activityLogWriteTimeout giới hạn thời gian ghi một dòng log để DB chậm không giữ request quá lâu.
const activityLogWriteTimeout = 3 * time.Second

// Độ dài tối đa theo cột của activity_logs.
const (
	maxActivityCodeLen = 50 // action, entity_type
	maxActorNameLen    = 255
	maxIPAddressLen    = 45
)

// ActivityRecorder ghi một dòng activity log. Service nghiệp vụ phụ thuộc interface này, không phụ thuộc DB log.
type ActivityRecorder interface {
	Log(ctx context.Context, e ActivityEntry)
}

// ActivityActor là người thực hiện ghi tường minh khi request context chưa có (đăng nhập, đăng xuất).
type ActivityActor struct {
	Type models.ActorType
	ID   uint
	Name string
}

// ActivityEntry là một thao tác cần ghi. Actor nil thì lấy tài khoản đang đăng nhập trong ctx (không có thì để
// trống, vd. đăng nhập sai). EntityType / EntityID là đối tượng bị tác động, rỗng / 0 = không có.
type ActivityEntry struct {
	Action      string
	EntityType  string
	EntityID    uint
	Description string
	Actor       *ActivityActor
}

type ActivityLogService struct {
	logs *repository.ActivityLogRepository
	now  func() time.Time
}

var _ ActivityRecorder = (*ActivityLogService)(nil)

func NewActivityLogService(logs *repository.ActivityLogRepository) *ActivityLogService {
	return &ActivityLogService{logs: logs, now: time.Now}
}

// Log ghi best-effort, gọi SAU khi thao tác đã thành công: lỗi chỉ vào ERROR log, không trả về để không làm hỏng
// thao tác đã xong. Ghi bằng context tách khỏi request (client ngắt kết nối vẫn ghi), có hạn activityLogWriteTimeout.
// Không gọi trong transaction của nghiệp vụ: log ghi qua kết nối riêng nên vẫn còn nếu transaction rollback.
func (s *ActivityLogService) Log(ctx context.Context, e ActivityEntry) {
	record := s.newRecord(ctx, e)
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), activityLogWriteTimeout)
	defer cancel()
	if err := s.logs.Create(writeCtx, record); err != nil {
		slog.ErrorContext(ctx, "không ghi được activity log", slog.String("action", e.Action), slog.Any("error", err))
	}
}

// List trả một trang nhật ký theo bộ lọc (sai định dạng → 422).
func (s *ActivityLogService) List(ctx context.Context, q dto.ActivityLogListQuery, p pagination.Page) ([]models.ActivityLog, int64, error) {
	f, err := activityLogFilter(q)
	if err != nil {
		return nil, 0, err
	}
	return s.logs.List(ctx, f, p)
}

// Purge xóa nhật ký tạo trước 00:00 (giờ Việt Nam) ngày before và trả số dòng đã xóa. Chỉ nhận ngày cách hôm nay ít
// nhất ActivityLogRetentionDays ngày. Dòng activity_log.purge được ghi cùng transaction với lần xóa (không best-effort).
func (s *ActivityLogService) Purge(ctx context.Context, before string) (int64, error) {
	cutoff, ok := parseVietnamDate(strings.TrimSpace(before))
	if !ok {
		return 0, apperr.Invalid("before", "Chọn ngày theo dạng YYYY-MM-DD")
	}
	latest := vietnamToday(s.now()).AddDate(0, 0, -ActivityLogRetentionDays)
	if cutoff.After(latest) {
		return 0, apperr.Invalid("before", fmt.Sprintf("Chỉ được xóa nhật ký cũ hơn %d ngày: chọn ngày %s trở về trước",
			ActivityLogRetentionDays, latest.Format(displayDateLayout)))
	}
	return s.logs.PurgeBefore(ctx, cutoff, func(deleted int64) *models.ActivityLog {
		return s.newRecord(ctx, ActivityEntry{Action: models.ActionActivityLogPurge,
			Description: fmt.Sprintf("Xóa %d dòng nhật ký trước ngày %s", deleted, cutoff.Format(displayDateLayout))})
	})
}

// newRecord dựng dòng log: người thực hiện lấy từ entry hoặc ctx, IP lấy từ ctx; cắt chuỗi theo độ dài cột để một
// tên quá dài không làm mất cả dòng log.
func (s *ActivityLogService) newRecord(ctx context.Context, e ActivityEntry) *models.ActivityLog {
	record := &models.ActivityLog{
		Action:      e.Action,
		EntityType:  nonEmpty(e.EntityType),
		Description: e.Description,
		IPAddress:   nonEmpty(truncateRunes(auth.ClientIP(ctx), maxIPAddressLen)),
		CreatedAt:   s.now(),
	}
	if e.EntityID != 0 {
		id := e.EntityID
		record.EntityID = &id
	}
	actor := e.Actor
	if actor == nil {
		if a, ok := auth.ActorFromContext(ctx); ok {
			actor = &ActivityActor{Type: a.Type, ID: a.ID, Name: a.Name}
		}
	}
	if actor != nil {
		typ, id := actor.Type, actor.ID
		record.ActorType, record.ActorID = &typ, &id
		record.ActorName = nonEmpty(truncateRunes(actor.Name, maxActorNameLen))
	}
	return record
}

// nonEmpty trả nil cho chuỗi rỗng để cột nullable lưu NULL thay vì "".
func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// truncateRunes cắt s còn tối đa n ký tự (varchar của Postgres đếm theo ký tự, không theo byte).
func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
