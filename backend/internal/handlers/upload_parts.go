package handlers

import (
	"fmt"
	"io"
	"mime/multipart"
	"slices"
	"strconv"
	"strings"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// uploadedParts là các ô tệp file_1..file_N của một form multipart (nộp hồ sơ, nộp bổ sung) đã mở sẵn để service lưu.
type uploadedParts struct {
	parts     []services.SubmitPart
	multipart *multipart.Form
	opened    []io.Closer
}

// close đóng các tệp đã mở và xóa tệp tạm của multipart.
func (u *uploadedParts) close() {
	for _, c := range u.opened {
		_ = c.Close()
	}
	_ = u.multipart.RemoveAll()
}

// fileFieldProblem kiểm tên các ô tệp: trả lý do lỗi (gom dưới khóa "files" kèm tên ô trong thông báo: tên ô do client đặt
// nên không dùng làm khóa, một ô tên "form_data" sẽ ghi đè lỗi của form_data), rỗng = hợp lệ.
func fileFieldProblem(f *multipart.Form) string {
	var badNames, multiNames []string
	for name, hs := range f.File {
		if _, valid := partNumber(name); !valid {
			badNames = append(badNames, strconv.Quote(name))
		} else if len(hs) > 1 {
			multiNames = append(multiNames, name)
		}
	}
	slices.Sort(badNames)
	slices.Sort(multiNames)
	switch {
	case len(badNames) > 0:
		return fmt.Sprintf("Ô tệp không hợp lệ: %s (chỉ nhận file_1 đến file_%d)", strings.Join(badNames, ", "), dto.MaxApplicationFiles)
	case len(multiNames) > 0:
		return "Mỗi ô tệp chỉ nhận một tệp, ô gửi nhiều tệp: " + strings.Join(multiNames, ", ")
	}
	return ""
}

// open mở các tệp theo thứ tự ô (file_1, file_2, ...); chỉ gọi sau khi fileFieldProblem trả rỗng. Gọi lỗi thì người gọi
// vẫn phải close.
func (u *uploadedParts) open(f *multipart.Form) error {
	names := make([]string, 0, len(f.File))
	for name := range f.File {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		na, _ := partNumber(a) // tên đều đã hợp lệ
		nb, _ := partNumber(b)
		return na - nb
	})
	for _, name := range names {
		header := f.File[name][0]
		file, err := header.Open()
		if err != nil {
			return fmt.Errorf("mở tệp ở ô %s: %w", name, err)
		}
		u.opened = append(u.opened, file)
		u.parts = append(u.parts, services.SubmitPart{Name: name, FileName: header.Filename, Content: file})
	}
	return nil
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
