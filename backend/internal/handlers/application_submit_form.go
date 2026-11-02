package handlers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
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
	parts          []services.SubmitPart
	multipart      *multipart.Form
	opened         []io.Closer
}

func (f *submitForm) close() {
	for _, c := range f.opened {
		_ = c.Close()
	}
	_ = f.multipart.RemoveAll()
}

// parseSubmitForm đọc multipart của POST /applications: service_type_id, form_data và các ô tệp file_N. Body không phải
// multipart → 400; form_data quá maxFormDataBytes → 413; sai service_type_id / thiếu form_data / ô tệp lạ, nhiều tệp
// trong một ô, quá số tệp → 422 theo ô.
func parseSubmitForm(r *http.Request) (*submitForm, error) {
	if err := r.ParseMultipartForm(submitFormMemory); err != nil {
		return nil, multipartError(err)
	}
	form := &submitForm{multipart: r.MultipartForm}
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

	// Lỗi ô tệp gom dưới khóa "files" kèm tên ô trong thông báo: tên ô do client đặt nên không dùng làm khóa (một ô tên
	// "form_data" sẽ ghi đè lỗi của form_data).
	headers := map[string]*multipart.FileHeader{}
	var badNames, multiNames []string
	for name, hs := range r.MultipartForm.File {
		_, valid := partNumber(name)
		switch {
		case !valid:
			badNames = append(badNames, strconv.Quote(name))
		case len(hs) > 1:
			multiNames = append(multiNames, name)
		default:
			headers[name] = hs[0]
		}
	}
	slices.Sort(badNames)
	slices.Sort(multiNames)
	switch {
	case len(badNames) > 0:
		fields["files"] = fmt.Sprintf("Ô tệp không hợp lệ: %s (chỉ nhận file_1 đến file_%d)", strings.Join(badNames, ", "), dto.MaxApplicationFiles)
	case len(multiNames) > 0:
		fields["files"] = "Mỗi ô tệp chỉ nhận một tệp, ô gửi nhiều tệp: " + strings.Join(multiNames, ", ")
	}
	if len(fields) > 0 {
		form.close()
		return nil, apperr.Validation(fields)
	}

	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		na, _ := partNumber(a) // tên trong headers đều đã hợp lệ
		nb, _ := partNumber(b)
		return na - nb
	})
	for _, name := range names {
		file, err := headers[name].Open()
		if err != nil {
			form.close()
			return nil, fmt.Errorf("mở tệp ở ô %s: %w", name, err)
		}
		form.opened = append(form.opened, file)
		form.parts = append(form.parts, services.SubmitPart{Name: name, FileName: headers[name].Filename, Content: file})
	}
	return form, nil
}

func firstValue(f *multipart.Form, key string) string {
	if v := f.Value[key]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// partNumber đọc N của ô tệp "file_N" và kiểm 1 ≤ N ≤ dto.MaxApplicationFiles (cùng hằng với giới hạn body của route).
// Chỉ nhận số viết chuẩn: "file_01", "file_+1" là ô lạ, không phải file_1.
func partNumber(name string) (int, bool) {
	digits, ok := strings.CutPrefix(name, "file_")
	n, err := strconv.Atoi(digits)
	if !ok || err != nil || strconv.Itoa(n) != digits || n < 1 || n > dto.MaxApplicationFiles {
		return 0, false
	}
	return n, true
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
