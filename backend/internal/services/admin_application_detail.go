package services

import (
	"encoding/json"
	"fmt"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/workflow"
)

func person(id *uint, name *string) *dto.PersonRef {
	if id == nil {
		return nil
	}
	ref := &dto.PersonRef{ID: *id}
	if name != nil {
		ref.FullName = *name
	}
	return ref
}

func newAdminListItem(r repository.AdminApplicationRow, tab string) dto.AdminApplicationListItem {
	item := dto.AdminApplicationListItem{ID: r.ID, Code: r.Code, Service: dto.NamedRef{ID: r.ServiceTypeID, Name: r.ServiceName},
		Citizen: dto.PersonRef{ID: r.CitizenID, FullName: r.CitizenName}, Department: r.DepartmentName, Status: string(r.Status),
		StatusName: r.StatusName, SubmittedAt: r.SubmittedAt, ReturnedAt: r.ReturnedAt, Assignee: person(r.AssigneeID, r.AssigneeName),
		IsNew: r.IsNew}
	switch tab {
	case repository.TabHolding:
		item.ReceivedAt = r.ReceivedAt
	case repository.TabHandled:
		if r.LastAction != nil && r.LastActionAt != nil {
			item.MyLastAction = &dto.MyLastAction{Action: *r.LastAction, Recipient: person(r.LastRecipientID, r.LastRecipientName),
				At: *r.LastActionAt}
		}
	}
	return item
}

// newAdminApplicationDetail dựng chi tiết hồ sơ cho cán bộ staff (người gọi API): allowed_actions tính bằng workflow
// cho đúng người gọi (hồ sơ chỉ xem → rỗng), dòng thời gian đầy đủ kể cả ghi chú chuyển nội bộ.
func newAdminApplicationDetail(d *repository.AdminApplicationDetail, staff *models.StaffAccount) (dto.AdminApplicationDetailResponse, error) {
	fields, err := snapshotFields(d.FormFields)
	if err != nil {
		return dto.AdminApplicationDetailResponse{}, fmt.Errorf("form_fields của hồ sơ %d: %w", d.ID, err)
	}
	data := map[string]any{}
	if len(d.FormData) > 0 {
		if err := json.Unmarshal(d.FormData, &data); err != nil {
			return dto.AdminApplicationDetailResponse{}, fmt.Errorf("form_data của hồ sơ %d: %w", d.ID, err)
		}
	}
	docs := make([]dto.ApplicationDocumentResponse, len(d.Documents))
	for i, doc := range d.Documents {
		docs[i] = dto.ApplicationDocumentResponse{ID: doc.ID, Kind: string(doc.Kind), FieldKey: doc.FieldKey, FileName: doc.FileName,
			MimeType: doc.MimeType, SizeBytes: doc.SizeBytes, CreatedAt: doc.CreatedAt}
	}
	state := workflow.State{Status: d.Status, AssigneeID: d.AssigneeID, AssigneeDepartmentID: d.AssigneeDepartmentID,
		DepartmentID: d.DepartmentID, CitizenID: d.CitizenID, Returned: d.ReturnedAt != nil}
	allowed := []string{}
	for _, a := range workflow.AllowedActions(workflow.StaffActor(staff.ID, staff.Role, staff.DepartmentID), state) {
		allowed = append(allowed, string(a))
	}
	return dto.AdminApplicationDetailResponse{ID: d.ID, Code: d.Code, Status: string(d.Status), StatusName: d.StatusName,
		Service: dto.MyApplicationService{ID: d.ServiceTypeID, Code: d.ServiceCode, Name: d.ServiceName,
			Department: dto.PublicDepartment{Name: d.DepartmentName, Address: d.DepartmentAddress}},
		Citizen: dto.AdminApplicationCitizen{ID: d.CitizenID, FullName: d.CitizenName, CitizenIDNumber: d.CitizenIDNumber,
			Phone: d.CitizenPhone, Email: d.CitizenEmail},
		Assignee: person(d.AssigneeID, d.AssigneeName), FormFields: fields, FormData: data, Documents: docs,
		Timeline: adminTimeline(d.Histories, d.StaffNames), ResultNote: d.ResultNote, RejectionReason: d.RejectionReason,
		SubmittedAt: d.SubmittedAt, DecidedAt: d.DecidedAt, ReturnedAt: d.ReturnedAt,
		IsNew:          d.AssigneeID != nil && *d.AssigneeID == staff.ID && d.AssigneeSeenAt == nil && d.ReturnedAt == nil,
		AllowedActions: allowed}, nil
}

// adminTimeline là dòng thời gian cán bộ được xem (cũ trước): có người thao tác, người nhận và mọi ghi chú.
func adminTimeline(histories []models.ApplicationHistory, names map[uint]string) []dto.AdminApplicationEvent {
	ref := func(id *uint) *dto.PersonRef {
		if id == nil {
			return nil
		}
		name := names[*id]
		return person(id, &name)
	}
	events := make([]dto.AdminApplicationEvent, len(histories))
	for i, h := range histories {
		events[i] = dto.AdminApplicationEvent{Action: string(h.Action), Actor: ref(h.StaffAccountID), Recipient: ref(h.RecipientID),
			FromStatus: statusString(h.FromStatus), ToStatus: statusString(h.ToStatus), Note: h.Note, CreatedAt: h.CreatedAt}
	}
	return events
}
