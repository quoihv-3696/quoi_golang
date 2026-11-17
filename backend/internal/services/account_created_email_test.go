package services_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/mailer"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

const (
	accountEmailBase = "http://app.test:3000"
	// Có ký tự cần escape HTML để kiểm bản HTML vẫn chứa đúng mật khẩu.
	tempPassword = "Zq81&tam-xk"
)

type accountEmailFixture struct {
	accountAdminFixture
	mail   *mailer.FakeMailer
	outbox *services.EmailOutbox
}

// newAccountEmailFixture dựng hai service admin gắn AccountEmailer thật + FakeMailer.
func newAccountEmailFixture(t *testing.T) accountEmailFixture {
	t.Helper()
	f := newAccountAdminFixture(t)
	mail := &mailer.FakeMailer{}
	outbox := services.NewEmailOutbox(mail)
	t.Cleanup(outbox.Wait)
	emails := services.NewAccountEmailer(outbox, accountEmailBase)
	activity := services.NewActivityLogService(repository.NewActivityLogRepository(f.db))
	f.citizens = services.NewCitizenAdminService(repository.NewCitizenStore(f.db), activity, emails, newTestRevoker(f.db))
	f.staff = services.NewStaffAccountAdminService(repository.NewDepartmentStore(f.db), activity, emails, newTestRevoker(f.db))
	return accountEmailFixture{accountAdminFixture: f, mail: mail, outbox: outbox}
}

// wantOneAccountEmail kiểm đúng một email multipart tới `to` có mọi chuỗi trong want (cả text lẫn HTML cho mật khẩu).
func wantOneAccountEmail(t *testing.T, f accountEmailFixture, to, subject string, want ...string) {
	t.Helper()
	f.outbox.Wait()
	sent := f.mail.Sent()
	if len(sent) != 1 {
		t.Fatalf("số email = %d, muốn 1", len(sent))
	}
	m := sent[0]
	if len(m.To) != 1 || m.To[0] != to || m.Subject != subject {
		t.Errorf("người nhận / tiêu đề sai: %v %q", m.To, m.Subject)
	}
	if m.HTML == "" || m.Body == "" {
		t.Fatal("thiếu phần HTML hoặc text")
	}
	for _, w := range want {
		if !strings.Contains(m.Body, w) {
			t.Errorf("text thiếu %q", w) // không in thân email: có mật khẩu
		}
		if !strings.Contains(m.HTML, w) {
			t.Errorf("HTML thiếu %q", w)
		}
	}
	if !strings.Contains(m.Body, tempPassword) {
		t.Error("text thiếu mật khẩu tạm")
	}
	if !strings.Contains(m.HTML, "Zq81&amp;tam-xk") {
		t.Error("HTML thiếu mật khẩu tạm đã escape")
	}
}

func TestCitizenAdminCreate_EmailsLoginDetails(t *testing.T) {
	f := newAccountEmailFixture(t)
	req := validCitizen(func(r *dto.RegisterCitizenRequest) { r.Password = tempPassword })
	c, err := f.citizens.Create(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	wantOneAccountEmail(t, f, c.Email, "Tài khoản Cổng dịch vụ công của bạn đã được tạo",
		"001090000123", accountEmailBase+"/login")
}

func TestStaffAdminCreate_EmailsLoginDetails(t *testing.T) {
	f := newAccountEmailFixture(t)
	row, err := f.staff.Create(context.Background(), f.validStaff(func(r *dto.CreateStaffAccountRequest) { r.Password = tempPassword }))
	if err != nil {
		t.Fatal(err)
	}
	wantOneAccountEmail(t, f, row.Email, "Tài khoản cán bộ Cổng dịch vụ công đã được tạo",
		"nam@dvc.local", accountEmailBase+"/admin/login")
	if strings.Contains(f.mail.Sent()[0].Body, accountEmailBase+"/login") {
		t.Error("email cán bộ không được trỏ tới trang đăng nhập công dân")
	}
}

func TestAccountAdmin_ResetPasswordSendsNothing(t *testing.T) {
	f := newAccountEmailFixture(t)
	ctx := context.Background()
	c := testutil.Staff(t, f.db, "other@dvc.local", models.RoleStaff, &f.dept.ID)
	citizen, err := f.citizens.Create(ctx, validCitizen(nil))
	if err != nil {
		t.Fatal(err)
	}
	f.outbox.Wait()
	before := len(f.mail.Sent())
	if err := f.citizens.ResetPassword(ctx, citizen.ID, dto.ResetPasswordRequest{Password: "mat-khau-moi-1"}); err != nil {
		t.Fatal(err)
	}
	if err := f.staff.ResetPassword(ctx, f.admin.ID, c.ID, dto.ResetPasswordRequest{Password: "mat-khau-moi-1"}); err != nil {
		t.Fatal(err)
	}
	f.outbox.Wait()
	if got := len(f.mail.Sent()); got != before {
		t.Errorf("cấp lại mật khẩu gửi thêm %d email", got-before)
	}
}

func TestAccountEmailer_SkipsEmptyEmailAndNil(t *testing.T) {
	mail := &mailer.FakeMailer{}
	outbox := services.NewEmailOutbox(mail)
	emails := services.NewAccountEmailer(outbox, accountEmailBase)
	emails.SendCitizenCreated(&models.Citizen{CitizenIDNumber: "001090000123", FullName: "A"}, tempPassword)
	emails.SendStaffCreated(&models.StaffAccount{FullName: "B"}, tempPassword)
	outbox.Wait()
	if n := len(mail.Sent()); n != 0 {
		t.Errorf("email rỗng vẫn gửi %d email", n)
	}
	// Nil-safe: không có emailer / không có outbox thì không panic.
	var none *services.AccountEmailer
	none.SendCitizenCreated(&models.Citizen{Email: "a@example.com"}, tempPassword)
	services.NewAccountEmailer(nil, accountEmailBase).SendStaffCreated(&models.StaffAccount{Email: "a@example.com"}, tempPassword)
}

func TestAccountAdminCreate_MailerFailureStillCreates(t *testing.T) {
	f := newAccountEmailFixture(t)
	f.mail.Err = errors.New("smtp down")
	logs := captureLogs(t)
	ctx := context.Background()
	c, err := f.citizens.Create(ctx, validCitizen(func(r *dto.RegisterCitizenRequest) { r.Password = tempPassword }))
	if err != nil {
		t.Fatalf("citizen Create: %v", err)
	}
	row, err := f.staff.Create(ctx, f.validStaff(func(r *dto.CreateStaffAccountRequest) { r.Password = tempPassword }))
	if err != nil {
		t.Fatalf("staff Create: %v", err)
	}
	f.outbox.Wait()
	var n int64
	f.db.Model(&models.Citizen{}).Where("id = ?", c.ID).Count(&n)
	var m int64
	f.db.Model(&models.StaffAccount{}).Where("id = ?", row.ID).Count(&m)
	if n != 1 || m != 1 {
		t.Errorf("tài khoản không có trong DB: citizen=%d staff=%d", n, m)
	}
	if !strings.Contains(logs.String(), "không gửi được email") {
		t.Error("lỗi gửi phải được ghi log")
	}
	if strings.Contains(logs.String(), tempPassword) {
		t.Error("log chứa mật khẩu tạm")
	}
}

func TestAccountAdminCreate_ClosedOutboxStillCreates(t *testing.T) {
	f := newAccountEmailFixture(t)
	f.outbox.Close(context.Background())
	if _, err := f.citizens.Create(context.Background(), validCitizen(nil)); err != nil {
		t.Fatalf("citizen Create: %v", err)
	}
	if _, err := f.staff.Create(context.Background(), f.validStaff(nil)); err != nil {
		t.Fatalf("staff Create: %v", err)
	}
	if n := len(f.mail.Sent()); n != 0 {
		t.Errorf("outbox đã đóng vẫn gửi %d email", n)
	}
}

func TestAccountAdminCreate_PasswordNeverInLogsOrActivityLog(t *testing.T) {
	f := newAccountEmailFixture(t)
	logs := captureLogs(t)
	ctx := context.Background()
	if _, err := f.citizens.Create(ctx, validCitizen(func(r *dto.RegisterCitizenRequest) { r.Password = tempPassword })); err != nil {
		t.Fatal(err)
	}
	if _, err := f.staff.Create(ctx, f.validStaff(func(r *dto.CreateStaffAccountRequest) { r.Password = tempPassword })); err != nil {
		t.Fatal(err)
	}
	f.outbox.Wait()
	if strings.Contains(logs.String(), tempPassword) {
		t.Error("slog chứa mật khẩu tạm")
	}
	var activity []models.ActivityLog
	if err := f.db.Find(&activity).Error; err != nil {
		t.Fatal(err)
	}
	for _, a := range activity {
		if strings.Contains(a.Description, tempPassword) {
			t.Errorf("activity log %q chứa mật khẩu tạm", a.Action)
		}
	}
}
