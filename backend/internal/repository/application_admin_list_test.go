package repository_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

var firstPage = pagination.Page{Page: 1, Size: 50}

func adminList(t *testing.T, f *testutil.AdminScope, who *models.StaffAccount, filter repository.AdminApplicationFilter) []repository.AdminApplicationRow {
	t.Helper()
	rows, total, err := repository.NewApplicationRepository(f.DB).AdminList(context.Background(), scopeActor(who), filter, firstPage)
	if err != nil {
		t.Fatal(err)
	}
	if int(total) != len(rows) {
		t.Errorf("total = %d, số dòng = %d", total, len(rows))
	}
	return rows
}

func listIDs(rows []repository.AdminApplicationRow) []uint {
	ids := make([]uint, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	return ids
}

func wantOrder(t *testing.T, what string, rows []repository.AdminApplicationRow, want ...*models.Application) {
	t.Helper()
	ids := make([]uint, len(want))
	for i, a := range want {
		ids[i] = a.ID
	}
	if got := listIDs(rows); !slices.Equal(got, ids) {
		t.Errorf("%s: thứ tự %v, muốn %v", what, got, ids)
	}
}

func TestAdminList_HoldingTabReceivedAtAndOrder(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	rows := adminList(t, f, f.StaffA1, repository.AdminApplicationFilter{Tab: repository.TabHolding})
	// Returned A1 vẫn giữ nhưng đã trả kết quả nên sang "Đã xử lý".
	wantOrder(t, "A1 holding", rows, f.A1)
	if rows[0].ReceivedAt == nil || !rows[0].ReceivedAt.Equal(f.A1.SubmittedAt) || !rows[0].IsNew {
		t.Errorf("received_at / is_new: %+v", rows)
	}
	if rows[0].LastAction != nil || rows[0].ServiceName != f.SvcA.Name || rows[0].DepartmentName != f.DeptA.Name ||
		rows[0].AssigneeName == nil || *rows[0].AssigneeName != f.StaffA1.FullName || rows[0].CitizenName != "Công dân mẫu" {
		t.Errorf("các cột tên: %+v", rows[0])
	}

	// Hòa received_at (Moved nhận do forward lúc base+5h, OtherB nộp lúc base+5h): id lớn trước.
	wantOrder(t, "B holding tie", adminList(t, f, f.StaffB, repository.AdminApplicationFilter{Tab: repository.TabHolding}), f.OtherB, f.Moved)
	moved := adminList(t, f, f.StaffB, repository.AdminApplicationFilter{Tab: repository.TabHolding})[1]
	if !moved.ReceivedAt.Equal(f.Moved.SubmittedAt.Add(time.Hour)) {
		t.Errorf("received_at của hồ sơ được chuyển tới = %v", moved.ReceivedAt)
	}

	// Không có dòng nhận nào thì lấy lúc nộp.
	testutil.RequireOK(t, f.DB.Model(f.Unassigned).Update("assignee_id", f.StaffA2.ID))
	rows = adminList(t, f, f.StaffA2, repository.AdminApplicationFilter{Tab: repository.TabHolding})
	wantOrder(t, "A2 holding", rows, f.Unassigned, f.A2)
	if !rows[0].ReceivedAt.Equal(f.Unassigned.SubmittedAt) {
		t.Errorf("fallback submitted_at: %v", rows[0].ReceivedAt)
	}
}

func TestAdminList_HandledTabLastActionAndOrder(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	later := f.Base.Add(10 * time.Hour)
	testutil.History(t, f.DB, f.A2, &f.StaffA1.ID, nil, models.ActionApprove, f.Base.Add(2*time.Hour))
	testutil.History(t, f.DB, f.A2, &f.StaffA1.ID, nil, models.ActionReject, later)
	testutil.History(t, f.DB, f.Unassigned, &f.StaffA1.ID, nil, models.ActionReject, later) // hòa giờ với A2
	rows := adminList(t, f, f.StaffA1, repository.AdminApplicationFilter{Tab: repository.TabHandled})
	// Returned: A1 vẫn giữ nhưng đã trả kết quả (thao tác cuối base+8h), nằm giữa A2 (base+10h) và Moved (base+5h).
	wantOrder(t, "A1 handled", rows, f.Unassigned, f.A2, f.Returned, f.Moved)
	if m := rows[1].LastAction; m == nil || *m != "reject" || !rows[1].LastActionAt.Equal(later) || rows[1].LastRecipientID != nil {
		t.Errorf("thao tác cuối phải là dòng mới nhất: %+v", rows[1])
	}
	if r := rows[2]; r.LastAction == nil || *r.LastAction != "return_result" || r.AssigneeID == nil || *r.AssigneeID != f.StaffA1.ID || r.IsNew {
		t.Errorf("hồ sơ đã trả tôi còn giữ: %+v", r)
	}
	moved := rows[3]
	if moved.LastAction == nil || *moved.LastAction != "forward" || moved.LastRecipientID == nil || *moved.LastRecipientID != f.StaffB.ID ||
		moved.LastRecipientName == nil || *moved.LastRecipientName != f.StaffB.FullName ||
		moved.AssigneeName == nil || *moved.AssigneeName != f.StaffB.FullName || moved.ReceivedAt != nil {
		t.Errorf("hồ sơ đã chuyển: %+v", moved)
	}
	// Hồ sơ tôi chỉ được nhận (không có thao tác nào của tôi) hoặc còn đang giữ thì không vào "Đã xử lý".
	wantOrder(t, "B handled", adminList(t, f, f.StaffB, repository.AdminApplicationFilter{Tab: repository.TabHandled}), f.MgrHeld)
	wantOrder(t, "mgr handled", adminList(t, f, f.MgrA, repository.AdminApplicationFilter{Tab: repository.TabHandled}))
}

func TestAdminList_AllTabOrderAndPaging(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	rows := adminList(t, f, f.MgrA, repository.AdminApplicationFilter{Tab: repository.TabAll})
	wantOrder(t, "mgr all", rows, f.Returned, f.MgrHeld, f.Unassigned, f.A2, f.A1)
	if rows[2].AssigneeID != nil || rows[2].ReceivedAt != nil {
		t.Errorf("hồ sơ chưa giao: %+v", rows[2])
	}
	// Hòa nộp lúc: id lớn trước.
	testutil.RequireOK(t, f.DB.Model(f.A1).Update("submitted_at", f.Returned.SubmittedAt))
	wantOrder(t, "tie", adminList(t, f, f.MgrA, repository.AdminApplicationFilter{Tab: repository.TabAll}),
		f.Returned, f.A1, f.MgrHeld, f.Unassigned, f.A2)
	page, total, err := repository.NewApplicationRepository(f.DB).AdminList(context.Background(), scopeActor(f.MgrA),
		repository.AdminApplicationFilter{Tab: repository.TabAll}, pagination.Page{Page: 2, Size: 2})
	if err != nil || total != 5 || len(page) != 2 || page[0].ID != f.MgrHeld.ID {
		t.Errorf("trang 2: total=%d rows=%v err=%v", total, listIDs(page), err)
	}
}
