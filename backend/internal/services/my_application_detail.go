package services

import (
	"encoding/json"
	"fmt"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/formschema"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/workflow"
)

// newMyApplicationDetail dựng chi tiết hồ sơ cho công dân citizenID (người gọi API): form_fields là bản chụp lúc nộp,
// allowed_actions tính bằng workflow cho đúng người gọi, dòng thời gian đã bỏ nội dung nội bộ (citizenTimeline).
func newMyApplicationDetail(d *repository.ApplicationDetail, citizenID uint) (dto.MyApplicationDetailResponse, error) {
	fields, err := snapshotFields(d.FormFields)
	if err != nil {
		return dto.MyApplicationDetailResponse{}, fmt.Errorf("form_fields của hồ sơ %d: %w", d.ID, err)
	}
	data := map[string]any{}
	if len(d.FormData) > 0 {
		if err := json.Unmarshal(d.FormData, &data); err != nil {
			return dto.MyApplicationDetailResponse{}, fmt.Errorf("form_data của hồ sơ %d: %w", d.ID, err)
		}
	}
	docs := make([]dto.ApplicationDocumentResponse, len(d.Documents))
	for i, doc := range d.Documents {
		docs[i] = dto.ApplicationDocumentResponse{ID: doc.ID, Kind: string(doc.Kind), FieldKey: doc.FieldKey, FileName: doc.FileName,
			MimeType: doc.MimeType, SizeBytes: doc.SizeBytes, CreatedAt: doc.CreatedAt}
	}
	state := workflow.State{Status: d.Status, AssigneeID: d.AssigneeID, DepartmentID: d.DepartmentID, CitizenID: d.CitizenID,
		Returned: d.ReturnedAt != nil}
	allowed := []string{}
	for _, a := range workflow.AllowedActions(workflow.CitizenActor(citizenID), state) {
		allowed = append(allowed, string(a))
	}
	return dto.MyApplicationDetailResponse{ID: d.ID, Code: d.Code, Status: string(d.Status), StatusName: d.StatusName,
		Service: dto.MyApplicationService{ID: d.ServiceTypeID, Code: d.ServiceCode, Name: d.ServiceName,
			Department: dto.PublicDepartment{Name: d.DepartmentName, Address: d.DepartmentAddress}},
		FormFields: fields, FormData: data, Documents: docs, Timeline: citizenTimeline(d.Histories),
		ResultNote: d.ResultNote, RejectionReason: d.RejectionReason, SubmittedAt: d.SubmittedAt, DecidedAt: d.DecidedAt,
		ReturnedAt: d.ReturnedAt, AllowedActions: allowed}, nil
}

func snapshotFields(raw models.JSON) ([]dto.PublicFormField, error) {
	var fields []formschema.Field
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &fields); err != nil {
			return nil, err
		}
	}
	out := []dto.PublicFormField{}
	for _, f := range fields {
		if f.IsActive() {
			out = append(out, dto.NewPublicFormField(f))
		}
	}
	return out, nil
}

// citizenNoteActions là các mốc có ghi chú gửi cho công dân (yêu cầu bổ sung, từ chối, duyệt, trả kết quả, văn bản trả
// lời) hoặc do chính công dân viết (bổ sung). Danh sách cho phép, không phải danh sách cấm: thao tác thêm sau này mặc
// định không lộ ghi chú cho công dân.
var citizenNoteActions = map[models.HistoryAction]bool{
	models.ActionRequestSupplement: true, models.ActionSupplement: true, models.ActionReject: true,
	models.ActionApprove: true, models.ActionReturnResult: true, models.ActionUploadResponse: true,
}

// citizenTimeline là dòng thời gian công dân được xem (cũ trước). Không có tên / id cán bộ ở bất kỳ mốc nào. Ghi chú
// chỉ giữ ở mốc trong citizenNoteActions; chuyển xử lý nội bộ (forward) ghi chú là tin nhắn giữa cán bộ nên luôn null,
// mốc nộp cũng không có ghi chú.
func citizenTimeline(histories []models.ApplicationHistory) []dto.ApplicationEventResponse {
	events := make([]dto.ApplicationEventResponse, len(histories))
	for i, h := range histories {
		var note *string
		if citizenNoteActions[h.Action] {
			note = h.Note
		}
		events[i] = dto.ApplicationEventResponse{Action: string(h.Action), FromStatus: statusString(h.FromStatus),
			ToStatus: statusString(h.ToStatus), Note: note, CreatedAt: h.CreatedAt}
	}
	return events
}

func statusString(s *models.StatusCode) *string {
	if s == nil {
		return nil
	}
	v := string(*s)
	return &v
}
