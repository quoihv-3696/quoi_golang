package services_test

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/awesome-academy/quoi_golang/backend/internal/apperr"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
)

const (
	keyA = "6f1c1c0e-5b7e-4f6e-9d55-0b1b2a3c4d5e"
	keyB = "7a2d2d1f-6c8f-4a7f-8e66-1c2c3b4d5e6f"
)

func (f *submitFixture) submitKey(key string) (res string, replayed bool, err error) {
	r, err := f.svc.Submit(asCitizen(f.citizen), f.citizen, f.service.ID, validFormData, "", key, validParts())
	if err != nil {
		return "", false, err
	}
	return r.Code, r.Replayed, nil
}

// Cùng key gửi tuần tự: một hồ sơ; lần hai trả hồ sơ đó (Replayed), tệp của lần hai bị xóa; Replay tìm được trước khi
// đọc body.
func TestSubmit_SameKeySequentialReplays(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	if res, err := f.svc.Replay(asCitizen(f.citizen), f.citizen.ID, keyA); err != nil || res != nil {
		t.Fatalf("Replay khi chưa có: %v %v; muốn nil, nil", res, err)
	}
	code1, replayed1, err := f.submitKey(keyA)
	must(t, err)
	code2, replayed2, err := f.submitKey(keyA)
	must(t, err)
	if replayed1 || !replayed2 || code1 != code2 {
		t.Errorf("lần 1 %s replay=%v, lần 2 %s replay=%v", code1, replayed1, code2, replayed2)
	}
	f.emails.Wait()
	if n := f.count(t, &models.Application{}); n != 1 {
		t.Errorf("có %d hồ sơ; muốn 1", n)
	}
	if n := len(f.storedFiles(t)); n != 3 {
		t.Errorf("có %d tệp; muốn 3 (tệp lần hai bị xóa)", n)
	}
	res, err := f.svc.Replay(asCitizen(f.citizen), f.citizen.ID, keyA)
	if err != nil || res == nil || !res.Replayed || res.Code != code1 || res.StatusName == "" {
		t.Errorf("Replay = %+v, %v", res, err)
	}
}

func TestSubmit_DifferentKeysAndNoKeyCreateSeparateApplications(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	for _, key := range []string{keyA, keyB, "", ""} {
		_, replayed, err := f.submitKey(key)
		must(t, err)
		if replayed {
			t.Errorf("key %q bị coi là replay", key)
		}
	}
	f.emails.Wait()
	if n := f.count(t, &models.Application{}); n != 4 {
		t.Errorf("có %d hồ sơ; muốn 4", n)
	}
}

// Đua hai request cùng key: luôn đúng một hồ sơ, không tệp mồ côi, không deadlock / lỗi 5xx. Hai transaction cùng key
// chờ nhau ở dòng unique index (xem chú thích application_submit_tx.go: các khóa trước đó đều FOR SHARE nên không vòng chờ).
func TestSubmit_SameKeyRaceCreatesOneApplication(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	const rounds = 25
	for i := range rounds {
		key := "00000000-0000-4000-8000-" + padHex(i)
		var wg sync.WaitGroup
		codes := make([]string, 2)
		errs := make([]error, 2)
		start := make(chan struct{})
		for j := range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				codes[j], _, errs[j] = f.submitKey(key)
			}()
		}
		close(start)
		wg.Wait()
		for _, err := range errs {
			must(t, err)
		}
		if codes[0] != codes[1] {
			t.Fatalf("vòng %d: hai mã khác nhau %v", i, codes)
		}
	}
	f.emails.Wait()
	if n := f.count(t, &models.Application{}); n != rounds {
		t.Errorf("có %d hồ sơ; muốn %d (một hồ sơ mỗi key)", n, rounds)
	}
	if n := len(f.storedFiles(t)); n != 3*rounds {
		t.Errorf("có %d tệp; muốn %d (không tệp mồ côi)", n, 3*rounds)
	}
	if n := f.count(t, &models.ApplicationDocument{}); n != 3*rounds {
		t.Errorf("có %d tài liệu; muốn %d", n, 3*rounds)
	}
}

func padHex(i int) string {
	const digits = "0123456789abcdef"
	b := []byte("000000000000")
	b[10], b[11] = digits[(i>>4)&15], digits[i&15]
	return string(b)
}

// Hồ sơ cùng key đã bị xóa mềm: cả precheck (Replay) lẫn nhánh replay sau 23505 (Submit) đều 409, không tạo hồ sơ mới.
func TestSubmit_SameKeyOfSoftDeletedApplicationIsConflict(t *testing.T) {
	f := newSubmitFixture(t, oneMiB)
	_, _, err := f.submitKey(keyA)
	must(t, err)
	f.emails.Wait()
	var app models.Application
	must(t, f.db.First(&app).Error)
	must(t, f.db.Delete(&app).Error)
	files := len(f.storedFiles(t))

	_, err = f.svc.Replay(asCitizen(f.citizen), f.citizen.ID, keyA)
	assertSoftDeletedConflict(t, "Replay", err)
	_, _, err = f.submitKey(keyA)
	assertSoftDeletedConflict(t, "Submit sau 23505", err)

	f.emails.Wait()
	if n := f.db.Unscoped().Model(&models.Application{}).Where("idempotency_key = ?", keyA).Find(&[]models.Application{}).RowsAffected; n != 1 {
		t.Errorf("có %d hồ sơ cùng key; muốn 1", n)
	}
	if n := len(f.storedFiles(t)); n != files {
		t.Errorf("có %d tệp; muốn %d (tệp lần gửi lại bị xóa)", n, files)
	}
}

func assertSoftDeletedConflict(t *testing.T, where string, err error) {
	t.Helper()
	e, ok := err.(*apperr.Error)
	if !ok || e.Status != http.StatusConflict || e.Code != apperr.CodeConflict || !strings.Contains(e.Message, "đã bị xóa") {
		t.Errorf("%s: err = %v; muốn 409 conflict về hồ sơ đã xóa", where, err)
	}
}
