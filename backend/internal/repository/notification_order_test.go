package repository_test

import (
	"context"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/pagination"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// Nhiều thông báo tạo cùng lúc (vd. cùng một lần xử lý): thứ tự phụ theo id mới trước giữ các trang không trùng, không
// sót. Thiếu "id DESC", PostgreSQL trả các dòng hòa theo vị trí lưu (id tăng dần) và lệch khỏi thứ tự mong đợi.
func TestNotificationList_TiesOrderedByNewestIDAcrossPages(t *testing.T) {
	db := testutil.DB(t)
	repo := repository.NewNotificationRepository(db)
	an := seedCitizen(t, db, "001090000123", "An", "an@example.com", "0911000001")
	ids := make([]uint, 5)
	for i := range ids {
		ids[i] = seedNotification(t, db, an.ID, nil, "cùng lúc", 1, false).ID
	}

	var got []uint
	for page := 1; page <= 3; page++ {
		rows, total, err := repo.List(context.Background(), an.ID, false, pagination.Page{Page: page, Size: 2})
		if err != nil || total != 5 {
			t.Fatalf("trang %d: total %d, err %v", page, total, err)
		}
		for _, r := range rows {
			got = append(got, r.ID)
		}
	}
	want := []uint{ids[4], ids[3], ids[2], ids[1], ids[0]}
	if len(got) != len(want) {
		t.Fatalf("ba trang có %v; muốn %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ba trang có %v; muốn %v (id mới trước khi cùng thời điểm)", got, want)
		}
	}
}
