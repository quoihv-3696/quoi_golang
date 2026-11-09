package services_test

import (
	"context"
	"strings"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
	"github.com/awesome-academy/quoi_golang/backend/internal/dto"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

// requestCtx giả request đã qua middleware của server: có IP client.
func requestCtx() context.Context {
	return auth.WithClientIP(context.Background(), testIP)
}

// wantLog so các trường chính của một dòng log; actorID 0 = không có người thực hiện, entityID 0 = không có đối tượng.
func wantLog(t *testing.T, l models.ActivityLog, action, entityType string, entityID, actorID uint) {
	t.Helper()
	if l.Action != action || l.EntityType == nil || *l.EntityType != entityType || l.IPAddress == nil || *l.IPAddress != testIP {
		t.Errorf("log = %+v; muốn action %s, entity_type %s, IP %s", l, action, entityType, testIP)
	}
	if gotEntity := l.EntityID; (entityID == 0) != (gotEntity == nil) || (gotEntity != nil && *gotEntity != entityID) {
		t.Errorf("%s: entity_id = %v; muốn %d", action, gotEntity, entityID)
	}
	if gotActor := l.ActorID; (actorID == 0) != (gotActor == nil) || (gotActor != nil && *gotActor != actorID) {
		t.Errorf("%s: actor_id = %v; muốn %d", action, gotActor, actorID)
	}
}

func TestCitizenLogin_WritesActivityLogs(t *testing.T) {
	f := newFixture(t)
	ctx := requestCtx()
	c, err := f.svc.Register(ctx, validRegister())
	if err != nil {
		t.Fatal(err)
	}
	clearActivityLogs(t, f.db) // dòng citizen.register có test riêng
	login := func(number, password string) error {
		_, err := f.svc.Login(ctx, dto.LoginCitizenRequest{CitizenIDNumber: number, Password: password}, testIP)
		return err
	}
	_ = login("001090000999", "mat-khau-manh") // không tồn tại
	_ = login("001090000123", "sai-mat-khau")
	if err := login("001090000123", "mat-khau-manh"); err != nil {
		t.Fatal(err)
	}
	_ = login("", "") // 422: chưa kiểm gì, không ghi
	f.db.Model(&models.Citizen{}).Where("id = ?", c.ID).Update("status", models.AccountLocked)
	_ = login("001090000123", "mat-khau-manh")

	logs := activityLogs(t, f.db)
	if len(logs) != 4 {
		t.Fatalf("có %d dòng log, muốn 4: %+v", len(logs), logs)
	}
	wantLog(t, logs[0], models.ActionAuthLoginFailed, models.EntityCitizen, 0, 0)
	wantLog(t, logs[1], models.ActionAuthLoginFailed, models.EntityCitizen, c.ID, 0)
	wantLog(t, logs[2], models.ActionAuthLogin, models.EntityCitizen, c.ID, c.ID)
	wantLog(t, logs[3], models.ActionAuthLoginFailed, models.EntityCitizen, c.ID, 0)
	if logs[2].ActorName == nil || *logs[2].ActorName != c.FullName || *logs[2].ActorType != models.ActorCitizen {
		t.Errorf("đăng nhập thành công: actor = %v %v", logs[2].ActorType, logs[2].ActorName)
	}
	for _, l := range logs {
		// Không ghi chuỗi tên đăng nhập người dùng gõ (CCCD đầy đủ, hay gõ nhầm mật khẩu vào ô này) và mật khẩu.
		for _, secret := range []string{"001090000", "mat-khau", "sai-mat-khau"} {
			if strings.Contains(l.Description, secret) {
				t.Errorf("mô tả %q chứa %q", l.Description, secret)
			}
		}
	}
	if !strings.Contains(logs[3].Description, "khóa") || !strings.Contains(logs[1].Description, "sai mật khẩu") {
		t.Errorf("mô tả phải nêu lý do: %q, %q", logs[1].Description, logs[3].Description)
	}
}

// Bị giới hạn (429) thì không kiểm mật khẩu nên không ghi thêm: 5 lần sai = 5 dòng, lần 6 không có dòng nào.
func TestLogin_ThrottledAttemptsAreNotLogged(t *testing.T) {
	f := newStaffFixture(t)
	ctx := requestCtx()
	s := createStaffAccount(t, f.db, "can.bo@dvc.local", nil)
	c, err := f.svc.Register(ctx, validRegister())
	if err != nil {
		t.Fatal(err)
	}
	clearActivityLogs(t, f.db)
	for range auth.LoginMaxFailures + 1 {
		_, _ = f.staffSvc.Login(ctx, dto.LoginStaffRequest{Email: "can.bo@dvc.local", Password: "sai-mat-khau"}, testIP)
		_, _ = f.svc.Login(ctx, dto.LoginCitizenRequest{CitizenIDNumber: "001090000123", Password: "sai-mat-khau"}, testIP)
	}
	for _, tc := range []struct {
		entityType string
		id         uint
	}{{models.EntityStaffAccount, s.ID}, {models.EntityCitizen, c.ID}} {
		var logs []models.ActivityLog
		f.db.Where("entity_type = ?", tc.entityType).Order("id").Find(&logs)
		if len(logs) != auth.LoginMaxFailures {
			t.Fatalf("%s: có %d dòng; muốn %d", tc.entityType, len(logs), auth.LoginMaxFailures)
		}
		wantLog(t, logs[0], models.ActionAuthLoginFailed, tc.entityType, tc.id, 0)
	}
}

// Đăng xuất ghi tên người thực hiện, kể cả khi tài khoản đã bị xóa mềm (vẫn được đăng xuất).
func TestLogout_WritesActivityLogWithNameEvenIfDeleted(t *testing.T) {
	f := newStaffFixture(t)
	ctx := requestCtx()
	s := createStaffAccount(t, f.db, "can.bo@dvc.local", nil)
	res, err := f.staffSvc.Login(ctx, dto.LoginStaffRequest{Email: "can.bo@dvc.local", Password: "mat-khau-manh"}, testIP)
	if err != nil {
		t.Fatal(err)
	}
	f.db.Delete(s)
	if err := f.staffSvc.Logout(ctx, res.Claims); err != nil {
		t.Fatal(err)
	}
	logs := activityLogs(t, f.db)
	last := logs[len(logs)-1]
	wantLog(t, last, models.ActionAuthLogout, models.EntityStaffAccount, s.ID, s.ID)
	if last.ActorName == nil || *last.ActorName != s.FullName || *last.ActorType != models.ActorStaff {
		t.Errorf("đăng xuất: actor = %v %v; muốn cán bộ %q", last.ActorType, last.ActorName, s.FullName)
	}
}

func TestChangePassword_WritesActivityLog(t *testing.T) {
	f := newStaffFixture(t)
	s := createStaffAccount(t, f.db, "can.bo@dvc.local", func(s *models.StaffAccount) { s.MustChangePassword = true })
	// Middleware requireStaff đặt actor vào ctx; service lấy người thực hiện từ đó.
	ctx := auth.WithActor(requestCtx(), auth.Actor{Type: models.ActorStaff, ID: s.ID, Name: s.FullName})

	_, _ = f.staffSvc.ChangePassword(ctx, s, dto.ChangePasswordRequest{CurrentPassword: "sai", NewPassword: "mat-khau-moi-manh"})
	if n := len(activityLogs(t, f.db)); n != 0 {
		t.Fatalf("đổi mật khẩu thất bại ghi %d dòng; muốn 0", n)
	}
	if _, err := f.staffSvc.ChangePassword(ctx, s, dto.ChangePasswordRequest{CurrentPassword: "mat-khau-manh",
		NewPassword: "mat-khau-moi-manh"}); err != nil {
		t.Fatal(err)
	}
	logs := activityLogs(t, f.db)
	if len(logs) != 1 {
		t.Fatalf("có %d dòng; muốn 1", len(logs))
	}
	wantLog(t, logs[0], models.ActionAuthPasswordChange, models.EntityStaffAccount, s.ID, s.ID)
	if !strings.Contains(logs[0].Description, "bắt buộc") {
		t.Errorf("mô tả %q phải nêu đây là lần đổi bắt buộc", logs[0].Description)
	}
}

func TestCitizenChangePassword_WritesActivityLogOnlyOnSuccess(t *testing.T) {
	f := newFixture(t)
	c, err := f.svc.Register(requestCtx(), validRegister())
	if err != nil {
		t.Fatal(err)
	}
	clearActivityLogs(t, f.db)
	ctx := auth.WithActor(requestCtx(), auth.Actor{Type: models.ActorCitizen, ID: c.ID, Name: c.FullName})

	_, _ = f.svc.ChangePassword(ctx, c, dto.ChangePasswordRequest{CurrentPassword: "sai", NewPassword: "mat-khau-moi-manh"})
	if n := len(activityLogs(t, f.db)); n != 0 {
		t.Fatalf("đổi mật khẩu thất bại ghi %d dòng; muốn 0", n)
	}
	if _, err := f.svc.ChangePassword(ctx, c, dto.ChangePasswordRequest{CurrentPassword: "mat-khau-manh",
		NewPassword: "mat-khau-moi-manh"}); err != nil {
		t.Fatal(err)
	}
	logs := activityLogs(t, f.db)
	if len(logs) != 1 {
		t.Fatalf("có %d dòng; muốn 1", len(logs))
	}
	wantLog(t, logs[0], models.ActionAuthPasswordChange, models.EntityCitizen, c.ID, c.ID)
	if logs[0].Description != "Tự đổi mật khẩu" {
		t.Errorf("mô tả %q; muốn lần tự đổi (công dân tự đăng ký không bị bắt đổi)", logs[0].Description)
	}
}
