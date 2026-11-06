package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
)

const (
	msgImportBusy    = "Hệ thống đang bận, import chưa hoàn tất. Không có dữ liệu nào được tạo, vui lòng thử lại sau"
	msgImportChanged = "Dữ liệu vừa thay đổi, kiểm lại file rồi import lại"
	msgImportRefGone = "Phòng ban hoặc nhóm dịch vụ được tham chiếu vừa bị xóa, kiểm lại file rồi import lại"
	// importTxTimeout giới hạn transaction ghi: tối đa 5000 dòng nên vài giây là đủ, quá hạn là DB đang nghẽn.
	importTxTimeout = 30 * time.Second
)

// ImportService nhập CSV công dân / cán bộ / phòng ban / dịch vụ: đọc file, kiểm từng dòng bằng validator của form tạo
// thủ công, kiểm tham chiếu và trùng (trong file lẫn trong DB), rồi ghi tất cả trong một transaction. Một dòng lỗi thì
// không ghi gì.
type ImportService struct {
	repo     *repository.ImportRepository
	activity ActivityRecorder
	// defaultPassword là mật khẩu của tài khoản import (hash một lần cho cả file).
	defaultPassword string
	txTimeout       time.Duration
	now             func() time.Time
}

func NewImportService(repo *repository.ImportRepository, activity ActivityRecorder, defaultPassword string) *ImportService {
	return &ImportService{repo: repo, activity: activity, defaultPassword: defaultPassword, txTimeout: importTxTimeout,
		now: time.Now}
}

// importPlan là file đã kiểm xong, sẵn sàng ghi: count bản ghi, id nhóm / phòng ban cần khóa, và hàm ghi trong
// transaction (hash là hash mật khẩu mặc định, rỗng với loại không có tài khoản).
type importPlan struct {
	count         int
	categoryIDs   []uint
	departmentIDs []uint
	write         func(ctx context.Context, tx *repository.ImportRepository, hash string) error
}

// importer mô tả một loại import: cột bắt buộc, có tạo tài khoản không, nhãn log và hàm kiểm file thành importPlan
// (ghi lỗi từng dòng vào errs; plan nil khi có lỗi).
type importer struct {
	columns    []string
	accounts   bool
	action     string
	entityType string // entity_type của activity log, như export cùng loại (lọc nhật ký theo đối tượng thấy cả hai)
	label      string
	prepare    func(ctx context.Context, rows []csvio.Row, errs *rowErrors) (*importPlan, error)
}

// importColumns là header của từng loại (file mẫu và cột bắt buộc của file import).
var importColumns = map[string][]string{
	dto.EntityCitizens:     dto.CitizenCSVColumns,
	dto.EntityStaff:        dto.StaffCSVColumns,
	dto.EntityDepartments:  dto.DepartmentCSVColumns,
	dto.EntityServiceTypes: dto.ServiceTypeCSVColumns,
}

// ImportColumns là header của file mẫu / file import của loại entity (nil nếu entity lạ).
func ImportColumns(entity string) []string {
	return slices.Clone(importColumns[entity])
}

func (s *ImportService) importerFor(entity string) (*importer, bool) {
	columns := importColumns[entity]
	switch entity {
	case dto.EntityCitizens:
		return &importer{columns: columns, accounts: true, action: models.ActionCitizenImport,
			entityType: models.EntityCitizen, label: "công dân", prepare: s.prepareCitizens}, true
	case dto.EntityStaff:
		return &importer{columns: columns, accounts: true, action: models.ActionStaffAccountImport,
			entityType: models.EntityStaffAccount, label: "cán bộ", prepare: s.prepareStaff}, true
	case dto.EntityDepartments:
		return &importer{columns: columns, action: models.ActionDepartmentImport, entityType: models.EntityDepartment,
			label: "phòng ban", prepare: s.prepareDepartments}, true
	case dto.EntityServiceTypes:
		return &importer{columns: columns, action: models.ActionServiceTypeImport, entityType: models.EntityServiceType,
			label: "dịch vụ", prepare: s.prepareServiceTypes}, true
	}
	return nil, false
}

// Import đọc r và tạo mọi bản ghi của loại entity, trả số bản ghi đã tạo. Lỗi file → 422 fields.file; lỗi dòng → 422
// import_invalid; mật khẩu mặc định thiếu / yếu (loại có tài khoản) → 503; tranh chấp lúc ghi → 409.
func (s *ImportService) Import(ctx context.Context, entity string, r io.Reader) (int, error) {
	imp, ok := s.importerFor(entity)
	if !ok {
		return 0, apperr.NotFound("Không có loại dữ liệu này")
	}
	if imp.accounts {
		if reason := defaultPasswordProblem(s.defaultPassword); reason != "" {
			return 0, apperr.Unavailable("Chưa cấu hình mật khẩu mặc định đủ mạnh (DEFAULT_USER_PASSWORD): " + reason)
		}
	}
	rows, err := csvio.Read(r, imp.columns, dto.MaxImportRows)
	var fileErr *csvio.FileError
	if errors.As(err, &fileErr) {
		return 0, apperr.Invalid("file", fileErr.Message)
	}
	if err != nil {
		return 0, err
	}
	errs := newRowErrors()
	plan, err := imp.prepare(ctx, rows, errs)
	if err != nil {
		return 0, err
	}
	if err := errs.err(); err != nil {
		return 0, err
	}
	hash := ""
	if imp.accounts {
		// Hash trước khi mở transaction (bcrypt chậm) và chỉ một lần cho cả file.
		if hash, err = hashAdminPassword(s.defaultPassword); err != nil {
			return 0, err
		}
	}
	if err := s.commit(ctx, plan, hash); err != nil {
		return 0, err
	}
	s.activity.Log(ctx, ActivityEntry{Action: imp.action, EntityType: imp.entityType,
		Description: fmt.Sprintf("Nhập CSV %d %s", plan.count, imp.label)})
	return plan.count, nil
}

// commit ghi plan trong một transaction có hạn riêng (không hủy theo client: ngắt kết nối giữa lúc COMMIT không được
// để lại trạng thái lửng), quá hạn → 503. Khóa FOR SHARE nhóm rồi phòng ban theo id tăng dần (cùng thứ tự với
// lockServiceReferences, không có hai import khóa ngược nhau), rồi kiểm chúng còn: đã xóa trong lúc chờ → 409.
func (s *ImportService) commit(ctx context.Context, plan *importPlan, hash string) error {
	txCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.txTimeout)
	defer cancel()
	err := s.repo.Transaction(txCtx, func(tx *repository.ImportRepository) error {
		for _, id := range plan.categoryIDs {
			if _, err := tx.Categories.LockShared(txCtx, id); err != nil {
				return refGone(err)
			}
		}
		for _, id := range plan.departmentIDs {
			if _, err := tx.Departments.LockShared(txCtx, id); err != nil {
				return refGone(err)
			}
		}
		return plan.write(txCtx, tx, hash)
	})
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		slog.WarnContext(ctx, "transaction import quá hạn", slog.Int("rows", plan.count), slog.Any("error", err))
		return apperr.Unavailable(msgImportBusy)
	case errors.Is(err, repository.ErrDuplicate), isDeadlock(err):
		// Deadlock giữa hai import có khóa unique trùng nhưng thứ tự dòng ngược nhau: Postgres hủy một bên (transaction
		// đã rollback, không ghi gì), cùng nghĩa với vi phạm unique là dữ liệu vừa bị request khác thay đổi.
		return apperr.Conflict(msgImportChanged)
	}
	return err
}

func refGone(err error) error {
	if errors.Is(err, repository.ErrNotFound) {
		return apperr.Conflict(msgImportRefGone)
	}
	return err
}

// sortedUnique trả id không trùng, tăng dần: thứ tự khóa cố định giữa các import chạy song song.
func sortedUnique(ids []uint) []uint {
	out := slices.Clone(ids)
	slices.Sort(out)
	return slices.Compact(out)
}

// lowerCodes lấy giá trị chữ thường, không rỗng, không trùng của cột column trong các dòng.
func lowerCodes(rows []csvio.Row, column string) []string {
	seen := map[string]bool{}
	var out []string
	for _, row := range rows {
		if code := strings.ToLower(row.Cells[column]); code != "" && !seen[code] {
			seen[code] = true
			out = append(out, code)
		}
	}
	return out
}
