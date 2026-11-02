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
	cccdPattern = regexp.MustCompile(`^[0-9]{12}$`)
	// SĐT sau normalizePhone, 8–15 chữ số: số Việt Nam 0xxx (sau số 0 đầu không còn 0) hoặc số nước ngoài +<mã nước>.
	phonePattern = regexp.MustCompile(`^(0[1-9][0-9]{6,13}|\+[1-9][0-9]{7,14})$`)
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
	req.Phone = normalizePhone(req.Phone)
}

// normalizePhone đưa các cách viết của một số Việt Nam về một dạng để unique index nhận ra trùng:
// 0912 345 678, +84 912 345 678, +84 0912 345 678 và 0084 912 345 678 đều thành 0912345678;
// số nước ngoài giữ dạng +<mã nước> (00 đổi thành +), không xử lý số 0 đầu vùng của nước khác. Chuỗi chữ số không bắt đầu bằng 0 hay + (vd. 84912345678)
// không biết là số nào nên để nguyên cho validate từ chối.
func normalizePhone(s string) string {
	s = strings.NewReplacer(" ", "", ".", "", "-", "").Replace(s)
	if intl, ok := strings.CutPrefix(s, "00"); ok { // 00 là tiền tố gọi quốc tế, như +
		s = "+" + intl
	}
	if local, ok := strings.CutPrefix(s, "+84"); ok {
		s = "0" + strings.TrimPrefix(local, "0")
	}
	return s
}

// validateRegister trả lỗi theo từng trường (rỗng = hợp lệ) và ngày sinh đã parse.
func validateRegister(req dto.RegisterCitizenRequest, now time.Time) (map[string]string, time.Time) {
	fields, dob := validateCitizenProfile(req, now)
	if !cccdPattern.MatchString(req.CitizenIDNumber) {
		fields["citizen_id_number"] = "Số CCCD gồm đúng 12 chữ số"
	}
	if reason := auth.ValidatePassword(req.Password); reason != "" {
		fields["password"] = reason
	}
	return fields, dob
}

// validateCitizenProfile kiểm các trường thông tin cá nhân (mọi trường trừ CCCD và mật khẩu) của đăng ký hoặc sửa hộ.
func validateCitizenProfile(req dto.RegisterCitizenRequest, now time.Time) (map[string]string, time.Time) {
	fields := map[string]string{}
	requireText(fields, "full_name", req.FullName, 255, "Họ tên")
	requireText(fields, "permanent_address", req.PermanentAddress, 500, "Địa chỉ thường trú")
	if req.Address != nil {
		switch {
		case !validText(*req.Address):
			fields["address"] = "Địa chỉ chứa ký tự không hợp lệ"
		case utf8.RuneCountInString(*req.Address) > 500:
			fields["address"] = "Địa chỉ tối đa 500 ký tự"
		}
	}
	switch {
	case req.Phone == "":
		fields["phone"] = "Số điện thoại không được để trống"
	case !phonePattern.MatchString(req.Phone):
		fields["phone"] = "Số điện thoại không hợp lệ (bắt đầu bằng 0, hoặc + và mã quốc gia)"
	}
	if addr, err := mail.ParseAddress(req.Email); err != nil || addr.Address != req.Email || len(req.Email) > 255 || !validText(req.Email) {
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

// requireText kiểm trường chữ bắt buộc; ký tự NUL / UTF-8 hỏng bị từ chối ở đây (422) vì PostgreSQL không lưu được
// (lỗi 500 lúc INSERT / UPDATE).
func requireText(fields map[string]string, key, value string, maxRunes int, label string) {
	switch n := utf8.RuneCountInString(value); {
	case !validText(value):
		fields[key] = label + " chứa ký tự không hợp lệ"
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
