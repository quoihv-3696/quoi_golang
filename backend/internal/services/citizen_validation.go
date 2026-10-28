package services

import (
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

var (
	// CCCD 12 chữ số (BR1); không nhận CMND 9 số đã hết hiệu lực từ 01/01/2025.
	cccdPattern  = regexp.MustCompile(`^[0-9]{12}$`)
	phonePattern = regexp.MustCompile(`^\+?[0-9]{8,15}$`)
	earliestDOB  = time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
)

// normalizeRegister bỏ khoảng trắng thừa; email lưu chữ thường, SĐT lưu một dạng để so trùng / gửi thư nhất quán.
func normalizeRegister(req *dto.RegisterCitizenRequest) {
	req.CitizenIDNumber = strings.TrimSpace(req.CitizenIDNumber)
	req.FullName = strings.TrimSpace(req.FullName)
	req.DateOfBirth = strings.TrimSpace(req.DateOfBirth)
	req.Gender = strings.TrimSpace(req.Gender)
	req.PermanentAddress = strings.TrimSpace(req.PermanentAddress)
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Address = trimOptional(req.Address)
	req.Phone = strings.NewReplacer(" ", "", ".", "", "-", "").Replace(req.Phone)
	// +84 912 345 678, +84 0912 345 678 và 0912 345 678 là một số: lưu một dạng để unique index nhận ra trùng.
	if local, ok := strings.CutPrefix(req.Phone, "+84"); ok {
		req.Phone = "0" + strings.TrimPrefix(local, "0")
	}
}

// validateRegister trả lỗi theo từng trường (rỗng = hợp lệ) và ngày sinh đã parse.
func validateRegister(req dto.RegisterCitizenRequest, now time.Time) (map[string]string, time.Time) {
	fields := map[string]string{}
	if !cccdPattern.MatchString(req.CitizenIDNumber) {
		fields["citizen_id_number"] = "Số CCCD gồm đúng 12 chữ số"
	}
	if reason := auth.ValidatePassword(req.Password); reason != "" {
		fields["password"] = reason
	}
	requireText(fields, "full_name", req.FullName, 255, "Họ tên")
	requireText(fields, "permanent_address", req.PermanentAddress, 500, "Địa chỉ thường trú")
	if req.Address != nil && utf8.RuneCountInString(*req.Address) > 500 {
		fields["address"] = "Địa chỉ tối đa 500 ký tự"
	}
	switch {
	case req.Phone == "":
		fields["phone"] = "Số điện thoại không được để trống"
	case !phonePattern.MatchString(req.Phone):
		fields["phone"] = "Số điện thoại không hợp lệ"
	}
	if addr, err := mail.ParseAddress(req.Email); err != nil || addr.Address != req.Email || len(req.Email) > 255 {
		fields["email"] = "Email không hợp lệ"
	}
	switch models.Gender(req.Gender) {
	case models.GenderMale, models.GenderFemale, models.GenderOther:
	default:
		fields["gender"] = "Giới tính phải là male, female hoặc other"
	}
	// So theo ngày: ngày sinh parse ra 0h UTC, còn now theo giờ máy (UTC+7) nên so thẳng sẽ từ chối người sinh hôm nay.
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	dob, err := time.Parse(dto.DateLayout, req.DateOfBirth)
	if err != nil || dob.Before(earliestDOB) || dob.After(today) {
		fields["date_of_birth"] = "Ngày sinh không hợp lệ (YYYY-MM-DD, không ở tương lai)"
	}
	return fields, dob
}

func requireText(fields map[string]string, key, value string, maxRunes int, label string) {
	switch n := utf8.RuneCountInString(value); {
	case n == 0:
		fields[key] = label + " không được để trống"
	case n > maxRunes:
		fields[key] = label + " quá dài"
	}
}

func trimOptional(s *string) *string {
	if s == nil {
		return nil
	}
	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}
	return &v
}
