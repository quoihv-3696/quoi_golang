package services_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"gorm.io/gorm"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

type chatFixture struct {
	*testutil.AdminScope
	svc *services.ChatService
}

func newChatFixture(t *testing.T) chatFixture {
	t.Helper()
	f := testutil.NewAdminScope(t, testutil.DB(t))
	return chatFixture{AdminScope: f, svc: services.NewChatService(repository.NewApplicationStore(f.DB))}
}

func (f chatFixture) withDB(db *gorm.DB) *services.ChatService {
	return services.NewChatService(repository.NewApplicationStore(db))
}

// wantChatErr đòi lỗi apperr có status; field != "" thì đòi thêm lỗi ở trường đó.
func wantChatErr(t *testing.T, err error, status int, field string) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Status != status || (field != "" && ae.Fields[field] == "") {
		t.Fatalf("err = %v; muốn %d (trường %q)", err, status, field)
	}
}

func TestChatService_OpenDirect(t *testing.T) {
	f := newChatFixture(t)
	ctx := context.Background()
	first, err := f.svc.OpenDirect(ctx, f.StaffA1, f.StaffB.ID)
	if err != nil || !first.Created || first.Peer.ID != f.StaffB.ID || first.Thread.Kind != models.ChatThreadDirect {
		t.Fatalf("lần 1 = %+v, %v", first, err)
	}
	// Bên kia mở lại: cùng thread, không tạo mới.
	second, err := f.svc.OpenDirect(ctx, f.StaffB, f.StaffA1.ID)
	if err != nil || second.Created || second.Thread.ID != first.Thread.ID {
		t.Errorf("lần 2 = %+v, %v; muốn cùng thread %d", second, err, first.Thread.ID)
	}

	_, err = f.svc.OpenDirect(ctx, f.StaffA1, f.StaffA1.ID)
	wantChatErr(t, err, http.StatusUnprocessableEntity, "staff_account_id")

	testutil.RequireOK(t, f.DB.Model(f.StaffA2).Update("status", models.AccountLocked))
	gone := testutil.Staff(t, f.DB, "gone@dvc.local", models.RoleStaff, nil)
	testutil.RequireOK(t, f.DB.Delete(gone))
	for name, id := range map[string]uint{"bị khóa": f.StaffA2.ID, "đã xóa": gone.ID, "không có": 99999} {
		_, err := f.svc.OpenDirect(ctx, f.StaffA1, id)
		if err == nil {
			t.Errorf("cán bộ %s: muốn 404", name)
			continue
		}
		wantChatErr(t, err, http.StatusNotFound, "")
	}
}

func TestChatService_OpenApplicationThreadRequiresScope(t *testing.T) {
	f := newChatFixture(t)
	ctx := context.Background()
	res, err := f.svc.OpenApplicationThread(ctx, f.StaffA1, f.A1.ID)
	if err != nil || !res.Created || res.ApplicationCode != f.A1.Code {
		t.Fatalf("mở = %+v, %v", res, err)
	}
	// Super admin cùng thread (không tạo mới); staff phòng khác, hồ sơ xóa mềm: 404.
	again, err := f.svc.OpenApplicationThread(ctx, f.Super, f.A1.ID)
	if err != nil || again.Created || again.Thread.ID != res.Thread.ID {
		t.Errorf("super admin mở = %+v, %v", again, err)
	}
	_, err = f.svc.OpenApplicationThread(ctx, f.StaffA2, f.A1.ID)
	wantChatErr(t, err, http.StatusNotFound, "")
	_, err = f.svc.OpenApplicationThread(ctx, f.Super, f.Deleted.ID)
	wantChatErr(t, err, http.StatusNotFound, "")
	_, err = f.svc.OpenApplicationThread(ctx, f.Super, 99999)
	wantChatErr(t, err, http.StatusNotFound, "")
}

// Một hàm quyền cho mọi thao tác: người thứ ba với thread 1-1, staff ngoài phạm vi và hồ sơ xóa mềm đều 404 cho đọc, gửi,
// đánh dấu đọc.
func TestChatService_AccessIsNotFoundForEveryOperation(t *testing.T) {
	f := newChatFixture(t)
	ctx := context.Background()
	direct, _ := f.svc.OpenDirect(ctx, f.StaffA1, f.StaffB.ID)
	app, _ := f.svc.OpenApplicationThread(ctx, f.StaffA1, f.A1.ID)
	if _, err := f.svc.Send(ctx, f.StaffA1, app.Thread.ID, "xin chào"); err != nil {
		t.Fatal(err)
	}
	// Hồ sơ A2 có thread, rồi bị xóa mềm.
	a2, _ := f.svc.OpenApplicationThread(ctx, f.Super, f.A2.ID)
	testutil.RequireOK(t, f.DB.Delete(f.A2))

	cases := []struct {
		name   string
		who    *models.StaffAccount
		thread uint
	}{
		{"người thứ ba đọc direct", f.StaffA2, direct.Thread.ID},
		{"staff ngoài phạm vi đọc thread hồ sơ", f.StaffA2, app.Thread.ID},
		{"thread hồ sơ đã xóa mềm", f.Super, a2.Thread.ID},
		{"thread không tồn tại", f.Super, 99999},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := f.svc.ListMessages(ctx, tc.who, tc.thread, 0, 10)
			wantChatErr(t, err, http.StatusNotFound, "")
			_, err = f.svc.Send(ctx, tc.who, tc.thread, "lén")
			wantChatErr(t, err, http.StatusNotFound, "")
			wantChatErr(t, f.svc.MarkRead(ctx, tc.who, tc.thread, 1), http.StatusNotFound, "")
		})
	}
	var n int64
	testutil.RequireOK(t, f.DB.Model(&models.ChatMessage{}).Where("body = ?", "lén").Count(&n))
	if n != 0 {
		t.Errorf("có %d tin gửi lén được lưu", n)
	}
}
