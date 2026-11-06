package services

import (
	"context"
	"strings"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

type citizenImportRow struct {
	line int
	req  dto.RegisterCitizenRequest
	dob  time.Time
}

// prepareCitizens kiểm file công dân bằng normalizeRegister + validateRegister (luật của form tạo hộ, mật khẩu là
// mật khẩu mặc định), rồi kiểm trùng CCCD / email / SĐT trong file và trong DB.
func (s *ImportService) prepareCitizens(ctx context.Context, rows []csvio.Row, errs *rowErrors) (*importPlan, error) {
	cols := dto.CitizenCSVColumns
	parsed := make([]citizenImportRow, 0, len(rows))
	seenID, seenEmail, seenPhone := map[string]int{}, map[string]int{}, map[string]int{}
	now := s.now()
	for _, row := range rows {
		c := row.Cells
		address := c["address"]
		req := dto.RegisterCitizenRequest{CitizenIDNumber: c["citizen_id_number"], Password: s.defaultPassword,
			FullName: c["full_name"], DateOfBirth: c["date_of_birth"], Gender: strings.ToLower(c["gender"]),
			PermanentAddress: c["permanent_address"], Address: &address, Phone: c["phone"], Email: c["email"]}
		normalizeRegister(&req)
		fields, dob := validateRegister(req, now)
		errs.addFields(row.Line, fields, cols)
		errs.duplicate(seenID, row.Line, "citizen_id_number", req.CitizenIDNumber, "Số CCCD")
		errs.duplicate(seenEmail, row.Line, "email", req.Email, "Email")
		errs.duplicate(seenPhone, row.Line, "phone", req.Phone, "Số điện thoại")
		parsed = append(parsed, citizenImportRow{line: row.Line, req: req, dob: dob})
	}
	if err := s.rejectTakenCitizens(ctx, parsed, errs); err != nil {
		return nil, err
	}
	if errs.count() > 0 {
		return nil, nil
	}
	citizens := make([]models.Citizen, len(parsed))
	for i, p := range parsed {
		citizens[i] = models.Citizen{CitizenIDNumber: p.req.CitizenIDNumber, MustChangePassword: true,
			FullName: p.req.FullName, DateOfBirth: p.dob, Gender: models.Gender(p.req.Gender),
			PermanentAddress: p.req.PermanentAddress, Address: p.req.Address, Phone: p.req.Phone, Email: p.req.Email,
			EmailNotifications: true, Status: models.AccountActive}
	}
	return &importPlan{count: len(citizens), write: func(ctx context.Context, tx *repository.ImportRepository, hash string) error {
		for i := range citizens {
			citizens[i].PasswordHash = hash
		}
		return tx.CreateBatch(ctx, citizens)
	}}, nil
}

// rejectTakenCitizens báo CCCD / email / SĐT đã thuộc tài khoản chưa xóa, cùng câu chữ với form tạo hộ
// (takenContactsError). Mỗi khóa một truy vấn IN; ô đã có lỗi khác thì không tra.
func (s *ImportService) rejectTakenCitizens(ctx context.Context, rows []citizenImportRow, errs *rowErrors) error {
	var ids, emails, phones []string
	for _, r := range rows {
		if !errs.has(r.line, "citizen_id_number") {
			ids = append(ids, r.req.CitizenIDNumber)
		}
		if !errs.has(r.line, "email") {
			emails = append(emails, r.req.Email)
		}
		if !errs.has(r.line, "phone") {
			phones = append(phones, r.req.Phone)
		}
	}
	keys, err := s.repo.TakenCitizenKeys(ctx, ids, emails, phones)
	if err != nil {
		return err
	}
	msgs := fieldsOf(takenContactsError(repository.TakenContacts{CitizenIDNumber: true, Email: true, Phone: true}))
	for _, r := range rows {
		errs.taken(keys.IDNumbers, r.line, "citizen_id_number", r.req.CitizenIDNumber, msgs["citizen_id_number"])
		errs.taken(keys.Emails, r.line, "email", r.req.Email, msgs["email"])
		errs.taken(keys.Phones, r.line, "phone", r.req.Phone, msgs["phone"])
	}
	return nil
}
