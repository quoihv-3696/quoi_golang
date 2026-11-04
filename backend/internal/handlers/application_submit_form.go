package handlers

import (
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
)

const (
	// submitFormMemory là phần multipart giữ trong RAM; tệp lớn hơn được ghi ra thư mục tạm (xóa bằng submitForm.close).
	submitFormMemory = 8 << 20
	// maxFormDataBytes giới hạn form_data: form có tối đa formschema.MaxFields trường, chuỗi dài nhất 5000 ký tự, nên
	// dữ liệu thật chỉ vài trăm KB. mime/multipart vẫn nhận phần chữ tới submitFormMemory + 10MB, và đọc JSON cỡ đó
	// (nhồi nhiều key) tốn cả GB bộ nhớ, nên chặn trước khi đọc.
	maxFormDataBytes = 1 << 20
)

// submitForm là form nộp hồ sơ đã đọc và kiểm ở mức biên: mọi tệp đã mở sẵn để service lưu.
type submitForm struct {
	serviceID uint
	formData  string
	// serviceVersion là updated_at của dịch vụ lúc tải form (tùy chọn), service kiểm và báo 409 nếu đã cũ.
	serviceVersion string
	uploadedParts
}

// parseSubmitForm đọc multipart của POST /applications: service_type_id, form_data và các ô tệp file_N. Body không phải
// multipart → 400; form_data quá maxFormDataBytes → 413; sai service_type_id / thiếu form_data / ô tệp lạ, nhiều tệp
// trong một ô, quá số tệp → 422 theo ô.
func parseSubmitForm(r *http.Request) (*submitForm, error) {
	if err := r.ParseMultipartForm(submitFormMemory); err != nil {
		return nil, multipartError(err)
	}
	form := &submitForm{uploadedParts: uploadedParts{multipart: r.MultipartForm}}
	fields := map[string]string{}

	id, err := strconv.ParseUint(strings.TrimSpace(firstValue(r.MultipartForm, "service_type_id")), 10, 63) // bigint có dấu
	if err != nil || id == 0 {
		fields["service_type_id"] = "service_type_id phải là số nguyên dương"
	}
	form.serviceID = uint(id)
	form.serviceVersion = firstValue(r.MultipartForm, "service_version")
	form.formData = firstValue(r.MultipartForm, "form_data")
	if len(form.formData) > maxFormDataBytes {
		form.close()
		return nil, apperr.TooLarge(fmt.Sprintf("form_data tối đa %dMB", maxFormDataBytes>>20))
	}
	if strings.TrimSpace(form.formData) == "" {
		fields["form_data"] = "form_data không được để trống"
	}

	if problem := fileFieldProblem(r.MultipartForm); problem != "" {
		fields["files"] = problem
	}
	if len(fields) > 0 {
		form.close()
		return nil, apperr.Validation(fields)
	}
	if err := form.open(r.MultipartForm); err != nil {
		form.close()
		return nil, err
	}
	return form, nil
}

func firstValue(f *multipart.Form, key string) string {
	if v := f.Value[key]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// multipartError: body quá lớn, quá hạn đọc hoặc client hủy giữ nguyên để apperr.Handler trả 413 / 408 / 499; còn lại
// (không phải multipart, thiếu boundary, nội dung hỏng) là 400.
func multipartError(err error) error {
	if errors.Is(err, multipart.ErrMessageTooLarge) {
		return apperr.TooLarge("Dữ liệu gửi lên quá lớn")
	}
	if errors.Is(err, echo.ErrStatusRequestEntityTooLarge) || errors.Is(err, apperr.ErrBodyReadTimeout) ||
		errors.Is(err, context.Canceled) {
		return err
	}
	return apperr.BadRequest("Body phải là multipart/form-data hợp lệ")
}
