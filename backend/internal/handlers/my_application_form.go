package handlers

import (
	"net/http"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
)

// maxSupplementNoteBytes chặn ghi chú quá lớn trước khi service đếm ký tự: 2000 ký tự UTF-8 tối đa 8000 byte, chừa chỗ
// cho khoảng trắng đầu / cuối.
const maxSupplementNoteBytes = 16 << 10

// supplementForm là form nộp bổ sung đã đọc và kiểm ở mức biên: ghi chú và các ô tệp đã mở sẵn.
type supplementForm struct {
	note string
	uploadedParts
}

// parseSupplementForm đọc multipart của POST /me/applications/{code}/supplements: note (tùy chọn) và các ô tệp file_N.
// Body không phải multipart → 400; ô tệp lạ / nhiều tệp trong một ô / quá số tệp → 422 ở "files".
func parseSupplementForm(r *http.Request) (*supplementForm, error) {
	if err := r.ParseMultipartForm(submitFormMemory); err != nil {
		return nil, multipartError(err)
	}
	form := &supplementForm{note: firstValue(r.MultipartForm, "note"), uploadedParts: uploadedParts{multipart: r.MultipartForm}}
	fields := map[string]string{}
	if len(form.note) > maxSupplementNoteBytes {
		fields["note"] = "Ghi chú quá dài"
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
