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
