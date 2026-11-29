package server_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
	"github.com/awesome-academy/quoi_golang/events"
)

func TestChatAPI_MessagesKeysetPaging(t *testing.T) {
	a := newAdminAppAPI(t)
	thread := a.openDirect(t, a.StaffA1, a.StaffB, http.StatusCreated)
	for i := range 5 {
		a.say(t, a.StaffA1, thread, jsonBody(fmt.Sprintf("tin %d", i)))
	}
	base := fmt.Sprintf("%s/threads/%d/messages", chatPath, thread)
	p1 := a.get(t, a.StaffB, base+"?limit=3")
	d1 := p1.JSON["data"].([]any)
	if len(d1) != 3 || p1.JSON["has_more"] != true || d1[0].(map[string]any)["body"] != "tin 4" {
		t.Fatalf("trang 1: %s", p1.Body)
	}
	oldest := d1[2].(map[string]any)["id"].(float64)
	p2 := a.get(t, a.StaffB, fmt.Sprintf("%s?limit=3&before_id=%d", base, int(oldest)))
	d2 := p2.JSON["data"].([]any)
	if len(d2) != 2 || p2.JSON["has_more"] != false || d2[1].(map[string]any)["body"] != "tin 0" {
		t.Errorf("trang 2: %s", p2.Body)
	}
}

func TestChatAPI_SendWritesOutboxWithRecipients(t *testing.T) {
	a := newAdminAppAPI(t)
	res := a.get(t, a.StaffA1, fmt.Sprintf("%s/%d/chat-thread", adminAppsPath, a.A1.ID))
	thread := uint(res.JSON["id"].(float64))
	sent := a.say(t, a.StaffA1, thread, jsonBody("báo quản lý"))
	if sent.Status != http.StatusCreated {
		t.Fatal(sent.Body)
	}
	var rows []models.OutboxEvent
	testutil.RequireOK(t, a.db.Where("type = ?", events.TypeChatMessageCreated).Find(&rows))
	if len(rows) != 1 {
		t.Fatalf("có %d event chat; muốn 1", len(rows))
	}
	var p events.ChatMessageCreated
	if err := json.Unmarshal(rows[0].Payload, &p); err != nil {
		t.Fatal(err)
	}
	got := map[int64]bool{}
	for _, r := range p.Recipients {
		got[r.ID] = r.Kind == events.RecipientStaff
	}
	if p.MessageID != int64(sent.JSON["id"].(float64)) || p.ThreadID != int64(thread) || len(got) != 2 ||
		!got[int64(a.StaffA1.ID)] || !got[int64(a.MgrA.ID)] {
		t.Errorf("payload = %+v; muốn người nhận là người gửi và manager phòng A", p)
	}
}
