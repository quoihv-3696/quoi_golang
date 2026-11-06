package services_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/csvio"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/repository"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

type recordedLogs struct {
	mu      sync.Mutex
	entries []services.ActivityEntry
}

func (r *recordedLogs) Log(_ context.Context, e services.ActivityEntry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = append(r.entries, e)
}

func newExportService(t *testing.T, f *testutil.AdminScope, batch int) (*services.ExportService, *recordedLogs) {
	t.Helper()
	logs := &recordedLogs{}
	svc := services.NewExportService(repository.NewApplicationRepository(f.DB), repository.NewExportRepository(f.DB), logs).
		WithBatchSize(batch)
	return svc, logs
}

func TestExportService_StreamsAllBatchesAndLogsOnce(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	svc, logs := newExportService(t, f, 2)
	job, err := svc.Applications(f.Super, services.AdminApplicationQuery{Tab: "all", Status: "approved"})
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^applications-\d{8}\.csv$`).MatchString(job.Filename) {
		t.Errorf("tên tệp %q", job.Filename)
	}
	var buf bytes.Buffer
	if err := job.Stream(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(buf.String(), csvio.BOM+"code,service_type_code,") || strings.Count(buf.String(), "\n") != 2 {
		t.Errorf("tệp: %q", buf.String())
	}
	if len(logs.entries) != 1 {
		t.Fatalf("%d dòng log; muốn 1", len(logs.entries))
	}
	e := logs.entries[0]
	if e.Action != models.ActionApplicationExport || e.Description != "Xuất CSV hồ sơ (tab=all, status=approved): 1 dòng" {
		t.Errorf("log: %+v", e)
	}
	if strings.Contains(e.Description, f.Returned.Code) {
		t.Error("log không được kèm dữ liệu dòng")
	}
}

func TestExportService_AllRowsAcrossManyBatches(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	svc, logs := newExportService(t, f, 2)
	job, err := svc.Applications(f.Super, services.AdminApplicationQuery{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := job.Stream(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(buf.String(), "\n"); n != 8 { // header + 7 hồ sơ chưa xóa
		t.Errorf("%d dòng; muốn 8", n)
	}
	if got := logs.entries[0].Description; got != "Xuất CSV hồ sơ (tab=all): 7 dòng" {
		t.Errorf("log: %q", got)
	}
}

// brokenWriter chấp nhận ok lần Write rồi đứt: mỗi lô nhỏ flush đúng một lần Write (BOM + header đi cùng lô đầu).
type brokenWriter struct{ ok int }

var errBrokenPipe = errors.New("đứt kết nối")

func (b *brokenWriter) Write(p []byte) (int, error) {
	if b.ok <= 0 {
		return 0, errBrokenPipe
	}
	b.ok--
	return len(p), nil
}

func TestExportService_BrokenStreamLogsStoppedAfterRows(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	svc, logs := newExportService(t, f, 2)
	job, err := svc.Citizens(f.Super)
	if err != nil {
		t.Fatal(err)
	}
	// Lô đầu (BOM + header + 2 dòng) qua, lô thứ hai đứt.
	err = job.Stream(context.Background(), &brokenWriter{ok: 1})
	if !errors.Is(err, errBrokenPipe) {
		t.Fatalf("lỗi = %v", err)
	}
	if len(logs.entries) != 1 {
		t.Fatalf("%d dòng log; muốn 1", len(logs.entries))
	}
	// Đếm cận trên: 2 dòng lô đầu đã gửi + các dòng lô hai đã đưa vào writer trước khi flush đứt.
	var n int64
	testutil.RequireOK(t, f.DB.Model(&models.Citizen{}).Count(&n))
	want := fmt.Sprintf("Xuất CSV công dân: dừng giữa chừng, đã ghi tối đa %d dòng", min(n, 4))
	if d := logs.entries[0].Description; n <= 2 || d != want {
		t.Errorf("log: %q; muốn %q (fixture %d công dân)", d, want, n)
	}
}

func TestExportService_CanceledContextStopsAndLogs(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	svc, logs := newExportService(t, f, 2)
	job, err := svc.Departments(f.Super)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var buf bytes.Buffer
	if err := job.Stream(ctx, &buf); !errors.Is(err, context.Canceled) {
		t.Fatalf("lỗi = %v", err)
	}
	if len(logs.entries) != 1 || !strings.Contains(logs.entries[0].Description, "đã ghi tối đa 0 dòng") {
		t.Errorf("log: %+v", logs.entries)
	}
}

func TestExportService_PermissionsAndFilterBeforeAnyWrite(t *testing.T) {
	f := testutil.NewAdminScope(t, testutil.DB(t))
	svc, logs := newExportService(t, f, 2)
	forbidden := []func() error{
		func() error { _, err := svc.Applications(f.StaffA1, services.AdminApplicationQuery{}); return err },
		func() error { _, err := svc.Citizens(f.MgrA); return err },
		func() error { _, err := svc.Staff(f.MgrA); return err },
		func() error { _, err := svc.Departments(f.MgrA); return err },
		func() error { _, err := svc.ServiceTypes(f.MgrA); return err },
	}
	for i, call := range forbidden {
		var ae *apperr.Error
		if err := call(); !errors.As(err, &ae) || ae.Status != 403 {
			t.Errorf("#%d: lỗi = %v; muốn 403", i, err)
		}
	}
	for _, q := range []services.AdminApplicationQuery{{Status: "bay"}, {Tab: "khac"}, {From: "05/10/2026"}} {
		var ae *apperr.Error
		if _, err := svc.Applications(f.Super, q); !errors.As(err, &ae) || ae.Status != 422 {
			t.Errorf("%+v: lỗi = %v; muốn 422", q, err)
		}
	}
	if len(logs.entries) != 0 {
		t.Errorf("không được ghi log khi bị từ chối: %+v", logs.entries)
	}
}
