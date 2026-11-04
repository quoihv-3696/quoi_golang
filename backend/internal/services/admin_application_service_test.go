package services_test

import (
	"context"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

func newAdminAppService(t *testing.T) (*services.AdminApplicationService, *testutil.AdminScope) {
	t.Helper()
	db := testutil.DB(t)
	f := testutil.NewAdminScope(t, db)
	svc := services.NewAdminApplicationService(repository.NewApplicationStore(db), nil,
		services.NewActivityLogService(repository.NewActivityLogRepository(db)))
	return svc, f
}

func wantInvalid(t *testing.T, err error, field string) {
	t.Helper()
	e, ok := err.(*apperr.Error)
	if !ok || e.StatusCode() != 422 {
		t.Errorf("err = %v, muốn 422 ở %s", err, field)
		return
	}
	if _, ok := e.Fields[field]; !ok {
		t.Errorf("422 nhưng thiếu ô %s: %v", field, e.Fields)
	}
}

func TestAdminApplicationService_ListValidation(t *testing.T) {
	svc, f := newAdminAppService(t)
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		who   *models.StaffAccount
		q     services.AdminApplicationQuery
		field string
	}{
		{"staff không có tab all", f.StaffA1, services.AdminApplicationQuery{Tab: "all"}, "tab"},
		{"tab lạ", f.MgrA, services.AdminApplicationQuery{Tab: "done"}, "tab"},
		{"status lạ", f.MgrA, services.AdminApplicationQuery{Status: "x"}, "status"},
		{"from sai dạng", f.MgrA, services.AdminApplicationQuery{From: "01/10/2026"}, "from"},
		{"to ngày không có", f.MgrA, services.AdminApplicationQuery{To: "2026-02-30"}, "to"},
		{"from sau to", f.MgrA, services.AdminApplicationQuery{From: "2026-10-05", To: "2026-10-04"}, "from"},
		{"citizen_q có NUL", f.MgrA, services.AdminApplicationQuery{CitizenQ: "a\x00b"}, "citizen_q"},
	} {
		if _, _, err := svc.List(ctx, tc.who, tc.q, pagination.Page{Page: 1, Size: 20}); err == nil {
			t.Errorf("%s: không lỗi", tc.name)
		} else {
			wantInvalid(t, err, tc.field)
		}
	}
}

func TestAdminApplicationService_DefaultTabAndDateRange(t *testing.T) {
	svc, f := newAdminAppService(t)
	ctx, page := context.Background(), pagination.Page{Page: 1, Size: 20}
	items, total, err := svc.List(ctx, f.Super, services.AdminApplicationQuery{}, page)
	if err != nil || total != 7 || len(items) != 7 { // super admin mặc định tab all
		t.Fatalf("super admin: %d dòng, err %v", total, err)
	}
	items, total, err = svc.List(ctx, f.StaffA1, services.AdminApplicationQuery{}, page) // staff mặc định holding
	if err != nil || total != 1 || items[0].ReceivedAt == nil || items[0].MyLastAction != nil {
		t.Fatalf("staff holding: %d dòng, %+v, err %v", total, items, err)
	}
	items, _, _ = svc.List(ctx, f.StaffA1, services.AdminApplicationQuery{Tab: "handled"}, page)
	if len(items) != 2 || items[0].ID != f.Returned.ID || items[0].MyLastAction == nil || items[0].MyLastAction.Action != "return_result" ||
		items[0].MyLastAction.Recipient != nil {
		t.Fatalf("handled: %+v", items)
	}
	if moved := items[1]; moved.MyLastAction == nil || moved.MyLastAction.Action != "forward" ||
		moved.MyLastAction.Recipient == nil || moved.MyLastAction.Recipient.ID != f.StaffB.ID || moved.ReceivedAt != nil {
		t.Errorf("handled: %+v", items)
	}

	// 01/10 theo giờ Việt Nam: to là hết ngày (inclusive), from..to cùng ngày hợp lệ.
	testutil.RequireOK(t, f.DB.Model(f.A1).Update("submitted_at", time.Date(2026, 10, 1, 16, 59, 59, 0, time.UTC)))
	testutil.RequireOK(t, f.DB.Model(f.A2).Update("submitted_at", time.Date(2026, 10, 1, 17, 0, 0, 0, time.UTC)))
	items, _, err = svc.List(ctx, f.Super, services.AdminApplicationQuery{From: "2026-10-01", To: "2026-10-01", ServiceTypeID: f.SvcA.ID}, page)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.ID == f.A2.ID {
			t.Error("A2 nộp 00:00 ngày 02 giờ VN lọt vào ngày 01")
		}
	}
	if len(items) == 0 || items[len(items)-1].ID != f.A1.ID && items[0].ID != f.A1.ID {
		t.Errorf("ngày 01 phải có A1: %+v", items)
	}
}

func TestAdminApplicationService_GetScopeAndAllowedActions(t *testing.T) {
	svc, f := newAdminAppService(t)
	ctx := context.Background()
	for _, id := range []uint{f.OtherB.ID, f.Deleted.ID, 999999} {
		if _, err := svc.Get(ctx, f.StaffA1, id); !isStatus(err, 404) {
			t.Errorf("hồ sơ %d ngoài phạm vi: %v, muốn 404", id, err)
		}
	}
	held, err := svc.Get(ctx, f.StaffA1, f.A1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !held.IsNew || len(held.AllowedActions) == 0 || held.Assignee == nil || held.Citizen.Email == "" || len(held.Timeline) != 1 ||
		held.Timeline[0].Action != "submit" || held.Timeline[0].Recipient == nil || held.Timeline[0].Recipient.FullName != f.StaffA1.FullName {
		t.Errorf("người giữ: %+v", held)
	}
	viewer, err := svc.Get(ctx, f.StaffA1, f.Moved.ID) // đã chuyển đi: chỉ xem
	if err != nil || viewer.IsNew || len(viewer.AllowedActions) != 0 || len(viewer.Timeline) != 2 {
		t.Errorf("người chỉ xem: %+v, err %v", viewer, err)
	}
	closed, err := svc.Get(ctx, f.StaffA1, f.Returned.ID)
	if err != nil || closed.IsNew || len(closed.AllowedActions) != 0 {
		t.Errorf("hồ sơ đã trả: %+v, err %v", closed, err)
	}
}

func isStatus(err error, code int) bool {
	e, ok := err.(*apperr.Error)
	return ok && e.StatusCode() == code
}

func TestAdminApplicationService_SeenAndUnseenCount(t *testing.T) {
	svc, f := newAdminAppService(t)
	ctx := context.Background()
	if n, _ := svc.UnseenCount(ctx, f.StaffA1); n != 1 {
		t.Errorf("unseen = %d, muốn 1", n)
	}
	if err := svc.MarkSeen(ctx, f.StaffA1, f.OtherB.ID); !isStatus(err, 404) {
		t.Errorf("seen ngoài phạm vi: %v", err)
	}
	if err := svc.MarkSeen(ctx, f.MgrA, f.A1.ID); err != nil { // trong phạm vi, không phải người giữ
		t.Fatal(err)
	}
	seenAt := func() *time.Time { // struct mới mỗi lần đọc
		var a models.Application
		if err := f.DB.First(&a, f.A1.ID).Error; err != nil {
			t.Fatal(err)
		}
		return a.AssigneeSeenAt
	}
	if seenAt() != nil {
		t.Error("người không giữ làm đổi seen_at")
	}
	if err := svc.MarkSeen(ctx, f.StaffA1, f.A1.ID); err != nil {
		t.Fatal(err)
	}
	if seenAt() == nil {
		t.Error("người giữ chưa ghi seen_at")
	}
	if d, _ := svc.Get(ctx, f.StaffA1, f.A1.ID); d.IsNew {
		t.Error("đã xem mà is_new vẫn true")
	}
	if n, _ := svc.UnseenCount(ctx, f.StaffA1); n != 0 {
		t.Errorf("unseen sau khi xem = %d", n)
	}
}

func TestAdminApplicationService_DocumentWithoutStorage(t *testing.T) {
	svc, f := newAdminAppService(t)
	doc := &models.ApplicationDocument{ApplicationID: f.A1.ID, Kind: models.DocumentSubmission, FileName: "a.pdf", StoragePath: "x",
		MimeType: "application/pdf", SizeBytes: 1}
	testutil.RequireOK(t, f.DB.Create(doc))
	if _, err := svc.Document(context.Background(), f.StaffB, f.A1.ID, doc.ID); !isStatus(err, 404) {
		t.Errorf("ngoài phạm vi: %v, muốn 404 (trước 503)", err)
	}
	if _, err := svc.Document(context.Background(), f.StaffA1, f.A1.ID, doc.ID); !isStatus(err, 503) {
		t.Errorf("chưa có kho: %v, muốn 503", err)
	}
}
