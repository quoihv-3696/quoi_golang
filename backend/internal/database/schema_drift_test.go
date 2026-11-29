package database_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"testing"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// enumChecks nối mỗi kiểu enum trong models/enums.go với CHECK giữ danh sách giá trị của nó.
// StatusCode không có CHECK: giá trị hợp lệ là các dòng của bảng application_statuses (SeedStatuses).
var enumChecks = map[string][]string{
	"StaffRole":        {"chk_staff_accounts_role"},
	"AccountStatus":    {"chk_staff_accounts_status", "chk_citizens_status"},
	"Gender":           {"chk_citizens_gender"},
	"DocumentKind":     {"chk_application_documents_kind"},
	"HistoryAction":    {"chk_application_histories_action"},
	"NotificationType": {"chk_notifications_type"},
	"ActorType":        {"chk_activity_logs_actor_type", "chk_refresh_tokens_account_type"},
	"ChatThreadKind":   {"chk_chat_threads_kind"},
}

// enumConstants đọc thẳng models/enums.go: thêm hằng enum mới là test thấy ngay, không cần ai nhớ cập nhật danh sách.
func enumConstants(t *testing.T) map[string][]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "../models/enums.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs := spec.(*ast.ValueSpec)
			typ, ok := vs.Type.(*ast.Ident)
			if !ok {
				continue
			}
			for _, v := range vs.Values {
				if lit, ok := v.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					s, _ := strconv.Unquote(lit.Value)
					out[typ.Name] = append(out[typ.Name], s)
				}
			}
		}
	}
	return out
}

var quotedValue = regexp.MustCompile(`'([^']*)'`)

// Thêm giá trị enum ở Go mà quên viết migration sửa CHECK thì DB chặn insert: test này bắt lỗi đó.
func TestSchema_EnumChecksMatchGoConstants(t *testing.T) {
	db := testutil.DB(t)
	consts := enumConstants(t)
	for typ, values := range consts {
		if typ == "StatusCode" {
			var codes []string
			if err := db.Raw("SELECT code FROM application_statuses").Scan(&codes).Error; err != nil {
				t.Fatal(err)
			}
			assertSameSet(t, "application_statuses (SeedStatuses)", codes, values, "cập nhật SeedStatuses theo hằng StatusCode")
			continue
		}
		checks, ok := enumChecks[typ]
		if !ok {
			t.Errorf("kiểu enum %s chưa có CHECK tương ứng trong enumChecks", typ)
			continue
		}
		for _, name := range checks {
			var def string
			if err := db.Raw("SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = ?", name).Scan(&def).Error; err != nil {
				t.Fatal(err)
			}
			var inDB []string
			for _, m := range quotedValue.FindAllStringSubmatch(def, -1) {
				inDB = append(inDB, m[1])
			}
			assertSameSet(t, name, inDB, values, "viết migration mới cập nhật ràng buộc theo hằng Go")
		}
	}
}

func assertSameSet(t *testing.T, where string, got, want []string, fix string) {
	t.Helper()
	got, want = slices.Clone(got), slices.Clone(want)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(slices.Compact(got), slices.Compact(want)) {
		t.Errorf("%s có %v, muốn %v: %s", where, got, want, fix)
	}
}

// Struct GORM và bảng thật phải có cùng tập cột: thêm field mà quên migration (hoặc ngược lại) thì báo.
func TestSchema_ModelsMatchTables(t *testing.T) {
	db := testutil.DB(t)
	for _, model := range models.All() {
		stmt := &gorm.Statement{DB: db}
		if err := stmt.Parse(model); err != nil {
			t.Fatal(err)
		}
		var columns []string
		if err := db.Raw(`SELECT column_name FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = ?`, stmt.Schema.Table).Scan(&columns).Error; err != nil {
			t.Fatal(err)
		}
		assertSameSet(t, "bảng "+stmt.Schema.Table, columns, stmt.Schema.DBNames,
			"viết migration thêm / bỏ cột cho khớp field của "+stmt.Schema.Name)
	}
}

// schemaSnapshot liệt kê bảng, cột, ràng buộc và index của schema public để so trước / sau migration.
func schemaSnapshot(t *testing.T, db *gorm.DB) []string {
	t.Helper()
	var rows []string
	err := db.Raw(`
		SELECT 'column ' || table_name || '.' || column_name || ' ' || data_type || ' ' || is_nullable || ' ' || coalesce(column_default, '')
		FROM information_schema.columns WHERE table_schema = 'public' AND table_name <> 'schema_migrations'
		UNION ALL
		SELECT 'constraint ' || conrelid::regclass || ' ' || conname || ' ' || pg_get_constraintdef(oid)
		FROM pg_constraint WHERE connamespace = 'public'::regnamespace AND conrelid::regclass::text <> 'schema_migrations'
		UNION ALL
		SELECT 'index ' || indexdef FROM pg_indexes WHERE schemaname = 'public' AND tablename <> 'schema_migrations'
		ORDER BY 1`).Scan(&rows).Error
	if err != nil {
		t.Fatal(err)
	}
	return rows
}
