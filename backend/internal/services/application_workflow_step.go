package services

import (
	"context"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// noticeSpec là thông báo gửi công dân kèm thao tác; nội dung dựng bằng template phase 13 từ tên dịch vụ, mã hồ sơ và
// ghi chú của thao tác.
type noticeSpec struct {
	typ   models.NotificationType
	build func(serviceName, code, note string) (title, body string)
}

// stepResult là kết quả phần riêng của từng thao tác trong transaction: dòng history (perform điền hồ sơ và người thao
// tác), thông báo (nếu có) và dòng activity log ghi sau commit.
type stepResult struct {
	history models.ApplicationHistory
	notice  *noticeSpec
	log     ActivityEntry
	// citizen là công dân đã đọc trong transaction (nil nếu thao tác chưa đọc): perform dùng lại, không đọc lần hai.
	citizen *models.Citizen
	// autoReturn khác nil nghĩa là quyết định này trả kết quả ngay (công dân không nhận email): perform ghi history
	// trả kết quả tự động ngay sau history quyết định; cột returned_at đã gộp vào câu UPDATE của quyết định (D52).
	autoReturn *autoReturnKind
	// autoLog là activity log của lần trả tự động, ghi sau commit cùng log quyết định.
	autoLog *ActivityEntry
	// reachedCommit (tùy chọn) được đặt true khi callback của transaction chạy hết, ngay trước COMMIT: lỗi sau đó là
	// lỗi lúc COMMIT (không rõ kết quả) nên nơi gọi giữ tệp đã lưu thay vì xóa.
	reachedCommit *bool
}

// markReachedCommit đánh dấu callback của transaction đã chạy hết (xem stepResult.reachedCommit).
func (r *stepResult) markReachedCommit() {
	if r.reachedCommit != nil {
		*r.reachedCommit = true
	}
}

// step là phần riêng của một thao tác, chạy sau khi perform đã khóa dòng hồ sơ và hỏi lại workflow.
type step func(ctx context.Context, tx *repository.ApplicationStore, app *models.Application) (*stepResult, error)
