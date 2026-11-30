package server_test

import (
	"fmt"
	"net/http"
	"testing"
)

// Bucket chat_send thật (30 tin, burst 30; chu kỳ kéo dài ở withRateLimiter): tin thứ 31 của cùng cán bộ là 429, cán bộ
// khác có bucket riêng. Gửi tin bị 422 cũng tốn lượt (giới hạn đứng trước handler).
func TestChatRateLimitAPI_SendBucketPerStaff(t *testing.T) {
	a := newAdminAppAPIWith(t, withRateLimiter(t))
	thread := a.openDirect(t, a.StaffA1, a.StaffB, http.StatusCreated)
	for i := 1; i <= 30; i++ {
		if res := a.say(t, a.StaffA1, thread, jsonBody(fmt.Sprintf("tin %d", i))); res.Status != http.StatusCreated {
			t.Fatalf("tin %d: %d %s; muốn 201", i, res.Status, res.Body)
		}
	}
	wantRateLimited(t, a.say(t, a.StaffA1, thread, jsonBody("tin 31")), "30", 3600)
	if res := a.say(t, a.StaffB, thread, jsonBody("tôi trả lời")); res.Status != http.StatusCreated {
		t.Errorf("cán bộ khác sau khi A1 bị chặn: %d %s; muốn 201", res.Status, res.Body)
	}
	var n int64
	if err := a.db.Table("chat_messages").Count(&n).Error; err != nil || n != 31 {
		t.Errorf("có %d tin (%v); muốn 31, tin bị chặn không được lưu", n, err)
	}
}

// Bucket chat_contacts (60/phút theo cán bộ): lần thứ 61 là 429.
func TestChatRateLimitAPI_ContactsBucketPerStaff(t *testing.T) {
	a := newAdminAppAPIWith(t, withRateLimiter(t))
	for i := 1; i <= 60; i++ {
		if res := a.get(t, a.StaffA1, chatPath+"/contacts?q=a"); res.Status != http.StatusOK {
			t.Fatalf("lần %d: %d %s; muốn 200", i, res.Status, res.Body)
		}
	}
	wantRateLimited(t, a.get(t, a.StaffA1, chatPath+"/contacts?q=a"), "60", 3600)
	if res := a.get(t, a.StaffB, chatPath+"/contacts"); res.Status != http.StatusOK {
		t.Errorf("cán bộ khác: %d %s; muốn 200", res.Status, res.Body)
	}
}
