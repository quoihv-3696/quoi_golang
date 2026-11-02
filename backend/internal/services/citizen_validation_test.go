package services

import (
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
)

// Ngày sinh so theo ngày ở giờ Việt Nam: 01:00 sáng 28/10 (UTC+7) vẫn là 27/10 theo UTC,
// so thẳng với giờ sẽ coi người sinh hôm nay là "ở tương lai".
func TestValidateRegister_DateOfBirthComparesByLocalDate(t *testing.T) {
	now := time.Date(2026, 10, 28, 1, 0, 0, 0, time.FixedZone("ICT", 7*3600))
	cases := []struct {
		dob     string
		invalid bool
	}{
		{"2026-10-28", false},
		{"2026-10-29", true},
		{"1899-12-31", true},
		{"1900-01-01", false},
	}
	for _, tc := range cases {
		req := dto.RegisterCitizenRequest{DateOfBirth: tc.dob}
		fields, _ := validateRegister(req, now)
		if _, got := fields["date_of_birth"]; got != tc.invalid {
			t.Errorf("ngày sinh %s: báo lỗi = %v, muốn %v", tc.dob, got, tc.invalid)
		}
	}
}

// Ký tự NUL / UTF-8 hỏng ở trường chữ phải là 422 theo ô: PostgreSQL không lưu được NUL nên lọt qua sẽ thành 500.
func TestValidateCitizenProfile_RejectsNULAndInvalidUTF8(t *testing.T) {
	now := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	bad := "Nguyễn\x00Văn"
	cases := map[string]func(*dto.RegisterCitizenRequest){
		"full_name":         func(r *dto.RegisterCitizenRequest) { r.FullName = bad },
		"permanent_address": func(r *dto.RegisterCitizenRequest) { r.PermanentAddress = "Hà Nội\xff" },
		"address":           func(r *dto.RegisterCitizenRequest) { r.Address = &bad },
		"email":             func(r *dto.RegisterCitizenRequest) { r.Email = "an\x00@example.com" },
	}
	for field, edit := range cases {
		req := dto.RegisterCitizenRequest{FullName: "Nguyễn Văn An", DateOfBirth: "1990-05-20", Gender: "male",
			PermanentAddress: "Hà Nội", Phone: "0912345678", Email: "an@example.com"}
		edit(&req)
		fields, _ := validateCitizenProfile(req, now)
		if len(fields) != 1 || fields[field] == "" {
			t.Errorf("%s chứa ký tự hỏng: lỗi = %v; muốn đúng ô %s", field, fields, field)
		}
	}
}

// Một số chỉ có một dạng lưu: viết kiểu nào cũng ra cùng chuỗi, nếu không unique index không nhận ra trùng
// và một số điện thoại đăng ký được nhiều tài khoản.
func TestNormalizePhone(t *testing.T) {
	cases := []struct {
		in, want string
		valid    bool
	}{
		{"0912 345 678", "0912345678", true},
		{"+84 912.345.678", "0912345678", true},
		{"+84 0912-345-678", "0912345678", true},
		{"0084 912 345 678", "0912345678", true},
		{"+1 202 555 0123", "+12025550123", true},
		{"001 202 555 0123", "+12025550123", true},
		{"84912345678", "84912345678", false}, // không có 0 hay +: không biết là số nào
		{"+0912345678", "+0912345678", false},
		{"+84", "0", false},
		{"+84 00912345678", "00912345678", false}, // thừa hai số 0: không phải số thật
		{"0912", "0912", false},
	}
	for _, tc := range cases {
		got := normalizePhone(tc.in)
		if got != tc.want || phonePattern.MatchString(got) != tc.valid {
			t.Errorf("normalizePhone(%q) = %q (hợp lệ: %v), muốn %q (hợp lệ: %v)",
				tc.in, got, phonePattern.MatchString(got), tc.want, tc.valid)
		}
	}
}
