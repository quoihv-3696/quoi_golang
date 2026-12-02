package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/events"
)

// runDateLayout là dạng ngày của digest_runs.run_date và events.DigestCreated.RunDate.
const runDateLayout = "2006-01-02"

// vnRunDate là ngày theo giờ Việt Nam của thời điểm now (không phải ngày UTC).
func vnRunDate(now time.Time) string { return now.In(models.VietnamTime).Format(runDateLayout) }

// buildDigest dựng payload digest.created cho một manager từ các hồ sơ tồn đọng của họ. baseURL là APP_BASE_URL (không có
// "/" cuối): link dựng từ cấu hình, không từ dữ liệu request. DaysStale = số ngày tròn kể từ lần thao tác cuối.
func buildDigest(baseURL, runDate string, staleDays int, now time.Time, m repository.DigestManager,
	items []repository.StaleApplication, total int64) events.DigestCreated {
	out := make([]events.DigestItem, 0, len(items))
	for _, it := range items {
		out = append(out, events.DigestItem{
			ApplicationID: int64(it.ID), Code: it.Code, ServiceName: it.ServiceName, Status: string(it.Status),
			StatusName: it.StatusName, AssigneeName: it.AssigneeName, LastActivityAt: it.LastActivityAt,
			DaysStale: int(now.Sub(it.LastActivityAt) / (24 * time.Hour)),
			URL:       fmt.Sprintf("%s/admin/applications/%d", baseURL, it.ID),
		})
	}
	return events.DigestCreated{
		// Đếm và lấy dòng là hai câu truy vấn (READ COMMITTED): hồ sơ vừa vào phạm vi giữa hai câu có thể làm total < số
		// dòng, consumer sẽ coi là dữ liệu hỏng và đẩy vào DLQ. Chặn dưới bằng số dòng thật.
		RunDate: runDate, StaleDays: staleDays, Total: max(int(total), len(out)),
		Manager:        events.DigestManager{ID: int64(m.ID), Email: m.Email, FullName: m.FullName},
		DepartmentName: m.DepartmentName, ListURL: baseURL + "/admin/applications", Items: out,
		Recipients: []events.Recipient{{Kind: events.RecipientStaff, ID: int64(m.ID)}},
	}
}

// addDigestEvent ghi event digest.created của manager vào outbox (cùng transaction với dấu mốc lượt chạy).
func addDigestEvent(ctx context.Context, outbox *repository.OutboxRepository, p events.DigestCreated) error {
	raw, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("mã hóa payload %s: %w", events.TypeDigestCreated, err)
	}
	e := models.OutboxEvent{Aggregate: "digest", AggregateID: fmt.Sprintf("%s:%d", p.RunDate, p.Manager.ID),
		Type: events.TypeDigestCreated, Version: events.DigestCreatedVersion, Payload: raw}
	return outbox.Add(ctx, &e)
}
