package services_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/mailer"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/storage"
)

// gateMailer chặn Send tới khi mở cổng rồi gửi thật (FakeMailer), để test điều khiển thời điểm email "đến nơi".
type gateMailer struct {
	mailer.FakeMailer
	gate    chan struct{}
	started chan struct{}
	once    sync.Once
}

func newGateMailer() *gateMailer {
	return &gateMailer{gate: make(chan struct{}), started: make(chan struct{}, 16)}
}

func (g *gateMailer) Send(ctx context.Context, m mailer.Message) error {
	g.started <- struct{}{}
	select {
	case <-g.gate:
	case <-ctx.Done():
	}
	return g.FakeMailer.Send(ctx, m)
}

func (g *gateMailer) open() { g.once.Do(func() { close(g.gate) }) }

// withGate dựng workflow service dùng emailer chặn bằng cổng thay cho FakeMailer của fixture.
func (f *workflowFixture) withGate(t *testing.T) (*services.ApplicationWorkflowService, *services.NotificationEmailer, *gateMailer) {
	t.Helper()
	files, err := storage.NewLocal(f.dir, oneMiB)
	if err != nil {
		t.Fatal(err)
	}
	f.emails.Wait() // email "đã nhận" của lúc nộp hồ sơ đã xong
	g := newGateMailer()
	e := services.NewNotificationEmailer(services.NewEmailOutbox(g), testAppBaseURL, repository.NewApplicationStore(f.db), f.activity)
	t.Cleanup(func() {
		g.open()
		e.Close(context.Background())
	})
	return services.NewApplicationWorkflowService(repository.NewApplicationStore(f.db), files, f.activity, e), e, g
}

// Trả tay khi email còn kẹt ở SMTP: worker (sau khi mở cổng) thấy đã trả → chỉ ghi emailed_at, không history trùng.
func TestAutoReturn_ManualReturnBeforeDeliveryMakesWorkerNoOp(t *testing.T) {
	f := newWorkflowFixture(t)
	wf, e, g := f.withGate(t)
	f.holdBy(t, f.mgr)
	if _, err := wf.Approve(as(f.mgr), f.mgr, f.app.ID, ""); err != nil {
		t.Fatal(err)
	}
	<-g.started // worker đang kẹt trong Send
	if _, err := wf.ReturnResult(as(f.mgr), f.mgr, f.app.ID, "Trả tay"); err != nil {
		t.Fatal(err)
	}
	returnedAt := f.reload(t).ReturnedAt
	g.open()
	e.Wait()

	hs := f.returnHistories(t)
	ns := f.notifications(t)
	app := f.reload(t)
	if len(hs) != 1 || hs[0].Note == nil || *hs[0].Note != "Trả tay" || len(f.returnResultLogs(t)) != 1 {
		t.Errorf("history return_result = %+v, muốn đúng 1 dòng của trả tay", hs)
	}
	if app.ReturnedAt == nil || !app.ReturnedAt.Equal(*returnedAt) || ns[len(ns)-1].EmailedAt == nil {
		t.Errorf("returned_at %v (trước %v), notification %+v", app.ReturnedAt, returnedAt, ns[len(ns)-1])
	}
}

// Đua: mở cổng worker và trả tay cùng lúc (-race): luôn đúng một history return_result; lỗi duy nhất cho phép là 409.
// Mỗi lần lặp là một subtest vì testutil.DB giữ advisory lock tới hết (sub)test.
func TestAutoReturn_RaceWithManualReturnWritesOneHistory(t *testing.T) {
	for i := range 5 {
		t.Run(fmt.Sprintf("lan_%d", i), func(t *testing.T) {
			f := newWorkflowFixture(t)
			wf, e, g := f.withGate(t)
			f.holdBy(t, f.mgr)
			if _, err := wf.Approve(as(f.mgr), f.mgr, f.app.ID, ""); err != nil {
				t.Fatal(err)
			}
			<-g.started
			errc := make(chan error, 1)
			go func() {
				_, err := wf.ReturnResult(as(f.mgr), f.mgr, f.app.ID, "Trả tay")
				errc <- err
			}()
			g.open()
			if err := <-errc; err != nil {
				wantAppErr(t, err, 409)
			}
			e.Wait()
			if hs := f.returnHistories(t); len(hs) != 1 || f.reload(t).ReturnedAt == nil {
				t.Fatalf("%d history return_result, muốn 1", len(hs))
			}
			if ns := f.notifications(t); ns[len(ns)-1].EmailedAt == nil {
				t.Fatal("thiếu emailed_at")
			}
		})
	}
}
