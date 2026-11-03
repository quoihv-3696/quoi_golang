package services_test

import (
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// Ghi chú chỉ giữ ở mốc gửi công dân (D46) hoặc do công dân viết; nộp, chuyển xử lý nội bộ và thao tác chưa biết
// (thêm sau này) đều không có ghi chú, để thêm thao tác mới không tự lộ tin nhắn nội bộ.
func TestCitizenTimeline_KeepsNotesOnlyForCitizenFacingActions(t *testing.T) {
	keep := map[models.HistoryAction]bool{
		models.ActionSubmit: false, models.ActionForward: false, models.ActionRequestSupplement: true,
		models.ActionSupplement: true, models.ActionApprove: true, models.ActionReject: true,
		models.ActionReturnResult: true, models.ActionUploadResponse: true, models.HistoryAction("reassign"): false,
	}
	note := "nội dung"
	var histories []models.ApplicationHistory
	var actions []models.HistoryAction
	for a := range keep {
		histories = append(histories, models.ApplicationHistory{Action: a, Note: &note})
		actions = append(actions, a)
	}
	events := services.CitizenTimeline(histories)
	for i, e := range events {
		if got := e.Note != nil; got != keep[actions[i]] {
			t.Errorf("%s: có ghi chú = %v; muốn %v", actions[i], got, keep[actions[i]])
		}
	}
}

// Người nộp bổ sung là người gọi API, không lấy từ chủ ghi trên hồ sơ: người khác luôn 404 (kể cả khi hồ sơ sai trạng
// thái, để không dò được trạng thái), chủ hồ sơ sai trạng thái 409, đúng trạng thái thì qua.
func TestSupplementAllowed_ChecksCallerAgainstOwner(t *testing.T) {
	app := &models.Application{CitizenID: 7, Status: models.StatusSupplementRequired}
	if err := services.SupplementAllowed(app, 7); err != nil {
		t.Fatalf("chủ hồ sơ ở supplement_required: %v", err)
	}
	wantAppErr(t, services.SupplementAllowed(app, 8), 404)
	app.Status = models.StatusProcessing
	wantAppErr(t, services.SupplementAllowed(app, 7), 409)
	wantAppErr(t, services.SupplementAllowed(app, 8), 404)
}
