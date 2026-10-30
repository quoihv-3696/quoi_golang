package services

import (
	"fmt"
	"unicode/utf8"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
)

// Kiểm chuỗi người nhập dùng chung cho nhóm dịch vụ và dịch vụ: trả lý do lỗi tiếng Việt, rỗng = hợp lệ.

// checkCode kiểm mã do người nhập (phòng ban / nhóm / dịch vụ): bắt buộc, theo codePattern.
func checkCode(code, name string) string {
	switch {
	case code == "":
		return name + " không được để trống"
	case !codePattern.MatchString(code):
		return name + " tối đa 50 ký tự, chỉ gồm chữ không dấu, số, \"-\" và \"_\""
	}
	return ""
}

func checkRequiredText(s, name string, max int) string {
	switch {
	case !validText(s):
		return name + " chứa ký tự không hợp lệ"
	case s == "":
		return name + " không được để trống"
	case utf8.RuneCountInString(s) > max:
		return fmt.Sprintf("%s tối đa %d ký tự", name, max)
	}
	return ""
}

func checkOptionalText(s *string, name string, max int) string {
	if s == nil {
		return ""
	}
	switch {
	case !validText(*s):
		return name + " chứa ký tự không hợp lệ"
	case utf8.RuneCountInString(*s) > max:
		return fmt.Sprintf("%s tối đa %d ký tự", name, max)
	}
	return ""
}

// maxKeywordLen giới hạn từ khóa tìm kiếm (bằng độ dài tối đa của tên dịch vụ).
const maxKeywordLen = 255

// validateKeyword kiểm từ khóa tìm kiếm q: ký tự hợp lệ và không quá maxKeywordLen ký tự (422 ở ô q).
func validateKeyword(q string) error {
	switch {
	case !validText(q):
		return apperr.Invalid("q", "Từ khóa chứa ký tự không hợp lệ")
	case utf8.RuneCountInString(q) > maxKeywordLen:
		return apperr.Invalid("q", fmt.Sprintf("Từ khóa tối đa %d ký tự", maxKeywordLen))
	}
	return nil
}
