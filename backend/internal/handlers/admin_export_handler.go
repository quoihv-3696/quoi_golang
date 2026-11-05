package handlers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/awesome-academy/quoi_golang/backend/internal/services"
)

// AdminExportHandler xuất CSV: hồ sơ theo phạm vi của cán bộ (manager / super admin), và bốn danh mục chỉ super admin.
// Mọi lỗi quyền / bộ lọc trả JSON 4xx trước khi ghi byte nào; chỉ sau đó mới stream tệp.
type AdminExportHandler struct {
	svc *services.ExportService
}

func NewAdminExportHandler(svc *services.ExportService) *AdminExportHandler {
	return &AdminExportHandler{svc: svc}
}

// stream đặt header tải về rồi ghi tệp. Response chỉ commit ở lần ghi đầu (sau khi lô đầu đã đọc xong), nên:
//   - lỗi trước khi commit: gỡ header tải về rồi trả lỗi cho apperr.Handler (JSON 500 / 499), không thành tệp tải về;
//   - lỗi sau khi commit: tệp đã mang mã 200 và không thể đổi nên cắt kết nối bằng http.ErrAbortHandler (Recover của
//     Echo chuyển tiếp giá trị này), client nhận lỗi mạng thay vì một tệp cụt trông như hợp lệ. Nguyên nhân và số dòng
//     đã được ExportJob ghi vào log server và activity log (defer chạy trước panic).
func (h *AdminExportHandler) stream(c *echo.Context, job *services.ExportJob, err error) error {
	if err != nil {
		return err
	}
	hdr := c.Response().Header()
	hdr.Set(echo.HeaderContentType, "text/csv; charset=utf-8")
	hdr.Set(echo.HeaderContentDisposition, attachmentDisposition(job.Filename))
	hdr.Set("Cache-Control", "no-store") // dữ liệu cá nhân: không để proxy / trình duyệt giữ lại
	err = job.Stream(c.Request().Context(), c.Response())
	if err == nil {
		return nil
	}
	if r, _ := echo.UnwrapResponse(c.Response()); r != nil && r.Committed {
		panic(http.ErrAbortHandler)
	}
	hdr.Del(echo.HeaderContentType)
	hdr.Del(echo.HeaderContentDisposition)
	return err
}

// Applications godoc
//
//	@Summary		Xuất CSV hồ sơ
//	@Description	Xuất hồ sơ trong phạm vi của cán bộ (manager: phòng mình; super admin: tất cả) theo đúng tab và bộ lọc của danh sách hồ sơ. Tab mặc định theo vai trò, giống danh sách hồ sơ (super admin: all; còn lại: holding); staff không gọi được. Trả tệp CSV UTF-8 có BOM, ô bắt đầu bằng = + - @ được thêm dấu ' chống CSV injection, CCCD / số điện thoại / mã dạng ="…" để Excel giữ số 0 đầu. Tên tệp applications-YYYYMMDD.csv (giờ Việt Nam). Lỗi bộ lọc là JSON 4xx, lỗi giữa chừng làm đứt luồng.
//	@Tags			Admin Import Export
//	@Produce		text/csv,json
//	@Security		BearerAuth
//	@Param			tab				query		string	false	"Tab"	Enums(holding, handled, all)
//	@Param			status			query		string	false	"Lọc theo trạng thái"	Enums(received, processing, supplement_required, approved, rejected)
//	@Param			service_type_id	query		int		false	"Lọc theo dịch vụ"
//	@Param			assignee_id		query		int		false	"Lọc theo người đang giữ"
//	@Param			citizen_q		query		string	false	"Họ tên (không dấu) / email / CCCD người nộp chứa chuỗi này"
//	@Param			from			query		string	false	"Nộp từ ngày (YYYY-MM-DD)"
//	@Param			to				query		string	false	"Nộp đến hết ngày (YYYY-MM-DD)"
//	@Success		200				{string}	string	"Tệp CSV"
//	@Failure		401				{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403				{object}	apperr.Response	"Không đủ quyền (staff), tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Failure		422				{object}	apperr.Response	"Tham số lọc / tab không hợp lệ"
//	@Router			/admin/export/applications.csv [get]
func (h *AdminExportHandler) Applications(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	serviceID, err := queryID(c, "service_type_id")
	if err != nil {
		return err
	}
	assigneeID, err := queryID(c, "assignee_id")
	if err != nil {
		return err
	}
	q := services.AdminApplicationQuery{Tab: c.QueryParam("tab"), Status: c.QueryParam("status"), CitizenQ: c.QueryParam("citizen_q"),
		From: c.QueryParam("from"), To: c.QueryParam("to"), ServiceTypeID: serviceID, AssigneeID: assigneeID}
	job, err := h.svc.Applications(staff, q)
	return h.stream(c, job, err)
}

// Citizens godoc
//
//	@Summary		Xuất CSV công dân
//	@Description	Chỉ super admin. Xuất toàn bộ công dân chưa xóa, không gồm mật khẩu. Trả tệp CSV UTF-8 có BOM, chống CSV injection và giữ số 0 đầu như xuất hồ sơ. Tên tệp citizens-YYYYMMDD.csv (giờ Việt Nam).
//	@Tags			Admin Import Export
//	@Produce		text/csv,json
//	@Security		BearerAuth
//	@Success		200	{string}	string	"Tệp CSV"
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Router			/admin/export/citizens.csv [get]
func (h *AdminExportHandler) Citizens(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	job, err := h.svc.Citizens(staff)
	return h.stream(c, job, err)
}

// Staff godoc
//
//	@Summary		Xuất CSV cán bộ (tài khoản staff / manager / super admin)
//	@Description	Chỉ super admin. Xuất toàn bộ cán bộ (tài khoản staff / manager / super admin) chưa xóa, không gồm mật khẩu. Trả tệp CSV UTF-8 có BOM, chống CSV injection và giữ số 0 đầu như xuất hồ sơ. Tên tệp staff-YYYYMMDD.csv (giờ Việt Nam).
//	@Tags			Admin Import Export
//	@Produce		text/csv,json
//	@Security		BearerAuth
//	@Success		200	{string}	string	"Tệp CSV"
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Router			/admin/export/staff.csv [get]
func (h *AdminExportHandler) Staff(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	job, err := h.svc.Staff(staff)
	return h.stream(c, job, err)
}

// Departments godoc
//
//	@Summary		Xuất CSV phòng ban
//	@Description	Chỉ super admin. Xuất toàn bộ phòng ban chưa xóa. Trả tệp CSV UTF-8 có BOM, chống CSV injection và giữ số 0 đầu như xuất hồ sơ. Tên tệp departments-YYYYMMDD.csv (giờ Việt Nam).
//	@Tags			Admin Import Export
//	@Produce		text/csv,json
//	@Security		BearerAuth
//	@Success		200	{string}	string	"Tệp CSV"
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Router			/admin/export/departments.csv [get]
func (h *AdminExportHandler) Departments(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	job, err := h.svc.Departments(staff)
	return h.stream(c, job, err)
}

// ServiceTypes godoc
//
//	@Summary		Xuất CSV dịch vụ
//	@Description	Chỉ super admin. Xuất toàn bộ dịch vụ chưa xóa. Trả tệp CSV UTF-8 có BOM, chống CSV injection và giữ số 0 đầu như xuất hồ sơ. Tên tệp service-types-YYYYMMDD.csv (giờ Việt Nam).
//	@Tags			Admin Import Export
//	@Produce		text/csv,json
//	@Security		BearerAuth
//	@Success		200	{string}	string	"Tệp CSV"
//	@Failure		401	{object}	apperr.Response	"Chưa đăng nhập hoặc token không còn hiệu lực"
//	@Failure		403	{object}	apperr.Response	"Không phải super admin, tài khoản bị khóa hoặc phải đổi mật khẩu"
//	@Router			/admin/export/service-types.csv [get]
func (h *AdminExportHandler) ServiceTypes(c *echo.Context) error {
	staff, err := currentStaff(c)
	if err != nil {
		return err
	}
	job, err := h.svc.ServiceTypes(staff)
	return h.stream(c, job, err)
}
