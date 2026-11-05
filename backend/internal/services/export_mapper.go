package services

import (
	"strconv"
	"strings"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

// Định dạng ô: ngày YYYY-MM-DD, mốc thời gian YYYY-MM-DD HH:MM theo giờ Việt Nam, bool true / false, enum giữ mã.
const exportDateTimeLayout = "2006-01-02 15:04"

func fmtExportTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.In(vietnamTime).Format(exportDateTimeLayout)
}

func fmtExportBool(b bool) string { return strconv.FormatBool(b) }

// isTextColumn: cột import mà Excel dễ đổi kiểu (CCCD, SĐT, mọi mã thành số; ngày sinh thành ngày theo định dạng của
// máy) nên bọc ="…" (csvio.ExcelText), để mở bằng Excel, sửa rồi lưu lại vẫn import được.
func isTextColumn(name string) bool {
	return name == "citizen_id_number" || name == "phone" || name == "date_of_birth" || name == "code" ||
		strings.HasSuffix(name, "_code")
}

// exportColumns là cột dùng chung với import trước (đúng thứ tự), rồi tới các cột chỉ đọc của export.
func exportColumns(shared []string, readOnly ...string) []csvio.Column {
	names := append(append([]string(nil), shared...), readOnly...)
	cols := make([]csvio.Column, len(names))
	for i, n := range names {
		cols[i] = csvio.Column{Name: n, Text: isTextColumn(n)}
	}
	return cols
}

var (
	citizenExportCols = exportColumns(dto.CitizenCSVColumns, "status", "submitted_count", "created_at")
	staffExportCols   = exportColumns(dto.StaffCSVColumns, "status", "department_name", "created_at")
	deptExportCols    = exportColumns(dto.DepartmentCSVColumns, "leader_email", "leader_name", "staff_count", "created_at")
	serviceExportCols = exportColumns(dto.ServiceTypeCSVColumns, "is_active", "created_at")
	appExportCols     = exportColumns([]string{"code", "service_type_code", "service_type_name", "department_code",
		"citizen_full_name", "citizen_id_number", "status", "submitted_at", "decided_at", "returned_at",
		"processing_days", "assignee_full_name"})
)

func citizenExportRow(r repository.CitizenExportRow) []string {
	return []string{r.CitizenIDNumber, r.FullName, r.DateOfBirth.Format(dto.DateLayout), r.Gender, r.Phone, r.Email,
		r.PermanentAddress, r.Address, r.Status, strconv.FormatInt(r.SubmittedCount, 10), fmtExportTime(r.CreatedAt)}
}

func staffExportRow(r repository.StaffExportRow) []string {
	return []string{r.Email, r.FullName, r.Phone, r.Address, r.Role, r.DepartmentCode, r.Status, r.DepartmentName,
		fmtExportTime(r.CreatedAt)}
}

func departmentExportRow(r repository.DepartmentExportRow) []string {
	return []string{r.Code, r.Name, r.Address, r.LeaderEmail, r.LeaderName, strconv.FormatInt(r.StaffCount, 10),
		fmtExportTime(r.CreatedAt)}
}

func serviceTypeExportRow(r repository.ServiceTypeExportRow) []string {
	return []string{r.Code, r.Name, r.CategoryCode, r.DepartmentCode, strconv.FormatInt(r.ProcessingTimeDays, 10),
		strconv.FormatInt(r.Fee, 10), r.Description, r.Requirements, fmtExportBool(r.IsActive), fmtExportTime(r.CreatedAt)}
}

func applicationExportRow(r repository.ApplicationExportRow) []string {
	submitted := r.SubmittedAt
	return []string{r.Code, r.ServiceTypeCode, r.ServiceTypeName, r.DepartmentCode, r.CitizenFullName, r.CitizenIDNumber,
		r.Status, fmtExportTime(&submitted), fmtExportTime(r.DecidedAt), fmtExportTime(r.ReturnedAt),
		processingDays(r.SubmittedAt, r.DecidedAt), r.AssigneeFullName}
}

// processingDays là số ngày lịch (giờ Việt Nam) từ ngày nộp đến ngày quyết định: nộp 23:30, quyết định 00:10 hôm sau
// là 1 ngày dù chỉ cách 40 phút. Chưa có quyết định thì để trống.
func processingDays(submitted time.Time, decided *time.Time) string {
	if decided == nil {
		return ""
	}
	return strconv.Itoa(int(vnDay(*decided).Sub(vnDay(submitted)).Hours() / 24))
}

// vnDay đưa về 00:00 UTC của ngày (theo giờ Việt Nam) chứa t, để trừ hai ngày ra bội số của 24 giờ.
func vnDay(t time.Time) time.Time {
	y, m, d := t.In(vietnamTime).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
