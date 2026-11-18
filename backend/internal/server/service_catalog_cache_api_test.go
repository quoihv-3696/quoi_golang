package server_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/awesome-academy/quoi_golang/backend/internal/cache"
	"github.com/awesome-academy/quoi_golang/backend/internal/models"
	"github.com/awesome-academy/quoi_golang/backend/internal/server"
	"github.com/awesome-academy/quoi_golang/backend/internal/services"
	"github.com/awesome-academy/quoi_golang/backend/internal/testutil"
)

// catalogCache là cache danh mục của một test (Redis thật, namespace riêng) để gắn vào server và quét key.
type catalogCache struct {
	c  *cache.VersionedCache
	ns string
}

func newCatalogCache(t *testing.T) catalogCache {
	c, ns := testutil.VersionedCache(t, testutil.Redis(t), services.CatalogNamespace)
	return catalogCache{c: c, ns: ns}
}

func (cc catalogCache) deps(d *server.Deps) { d.CatalogCache = cc.c }

// keys đếm key dữ liệu đã ghi (mọi version), không tính key version.
func (cc catalogCache) keys(t *testing.T) int {
	t.Helper()
	keys, err := testutil.Redis(t).Keys(context.Background(), cc.ns+":v[0-9]*").Result()
	if err != nil {
		t.Fatal(err)
	}
	return len(keys)
}

// getCatalog gọi GET và đòi status + X-Cache (cache "" = không kiểm header, vd. 404).
func getCatalog(t *testing.T, s authServer, path string, status int, xcache string) testutil.Response {
	t.Helper()
	res := testutil.Do(t, s.e, http.MethodGet, path)
	if res.Status != status || (xcache != "" && res.Header.Get("X-Cache") != xcache) {
		t.Fatalf("GET %s: %d X-Cache=%q %s; muốn %d %s", path, res.Status, res.Header.Get("X-Cache"), res.Body, status, xcache)
	}
	return res
}

// Lần 2 trúng cache và trả đúng từng byte như lần đọc DB, ở cả 3 endpoint.
func TestCatalogCacheAPI_HitIsByteEqual(t *testing.T) {
	cc := newCatalogCache(t)
	s := newAuthServer(t, nil, cc.deps)
	f := newCatalogFixture(t, s.db)
	for _, path := range []string{"/api/service-categories", "/api/services", fmt.Sprintf("/api/services?size=100&category_id=%d",
		f.justice.ID), fmt.Sprintf("/api/services/%d", f.active.ID)} {
		first := getCatalog(t, s, path, http.StatusOK, "MISS")
		if second := getCatalog(t, s, path, http.StatusOK, "HIT"); second.Body != first.Body {
			t.Errorf("GET %s: trúng cache %s khác lần đầu %s", path, second.Body, first.Body)
		}
	}
}

// Tìm kiếm, trang / size ngoài danh sách cho phép, nhóm không tồn tại (trang rỗng) và 404 không tạo key nào: số key
// không tăng theo tham số tùy ý của client.
func TestCatalogCacheAPI_UncacheableRequestsStoreNothing(t *testing.T) {
	cc := newCatalogCache(t)
	s := newAuthServer(t, nil, cc.deps)
	f := newCatalogFixture(t, s.db)
	for _, path := range []string{"/api/services?q=khai", "/api/services?page=11", "/api/services?size=37",
		"/api/services?category_id=999999"} {
		getCatalog(t, s, path, http.StatusOK, "MISS")
		getCatalog(t, s, path, http.StatusOK, "MISS")
	}
	for _, id := range []uint{f.inactive.ID, f.deleted.ID, 999999} {
		getCatalog(t, s, fmt.Sprintf("/api/services/%d", id), http.StatusNotFound, "")
	}
	if n := cc.keys(t); n != 0 {
		t.Errorf("có %d key cache; muốn 0", n)
	}
}

// Đọc chi tiết (đã cache) → admin sửa dịch vụ → đọc lại: MISS, bản mới với updated_at mới; nộp hồ sơ bằng
// service_version mới được nhận (cache không giữ bản cũ gây 409 stale_update), bản cũ thì 409.
func TestCatalogCacheAPI_ServiceEditThenSubmit(t *testing.T) {
	cc := newCatalogCache(t)
	a := newSubmitAPI(t, 1<<20, cc.deps)
	path := fmt.Sprintf("/api/services/%d", a.service.ID)
	getCatalog(t, a.authServer, path, http.StatusOK, "MISS")
	old := getCatalog(t, a.authServer, path, http.StatusOK, "HIT").JSON["updated_at"].(string)

	createStaff(t, a.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	var svc models.ServiceType
	a.db.First(&svc, a.service.ID)
	body := fmt.Sprintf(`{"code":%q,"name":"Khai sinh (mới)","category_id":%d,"department_id":%d,"processing_time_days":3,
		"fee":0,"is_active":true,"form_fields":%s,"updated_at":%q}`, svc.Code, svc.CategoryID, svc.DepartmentID, svc.FormFields,
		svc.UpdatedAt.Format(time.RFC3339Nano))
	if res := testutil.Do(t, a.e, http.MethodPut, fmt.Sprintf("/api/admin/service-types/%d", svc.ID),
		testutil.WithBearer(a.staffToken(t, "admin@dvc.local")), testutil.WithJSON(body)); res.Status != http.StatusOK {
		t.Fatalf("admin sửa dịch vụ: %d %s", res.Status, res.Body)
	}

	fresh := getCatalog(t, a.authServer, path, http.StatusOK, "MISS")
	version := fresh.JSON["updated_at"].(string)
	if fresh.JSON["name"] != "Khai sinh (mới)" || version == old {
		t.Fatalf("sau khi sửa: name %v updated_at %s (cũ %s); muốn bản mới", fresh.JSON["name"], version, old)
	}
	submit := func(v string) testutil.Response {
		values := a.values(apiFormData)
		values["service_version"] = v
		return a.post(t, values, twoFiles()...)
	}
	if res := submit(old); res.Status != http.StatusConflict {
		t.Errorf("nộp với bản cũ: %d %s; muốn 409", res.Status, res.Body)
	}
	if res := submit(version); res.Status != http.StatusCreated {
		t.Errorf("nộp với service_version vừa đọc: %d %s; muốn 201", res.Status, res.Body)
	}
}

// Sửa nhóm và phòng ban qua API admin cũng làm mới danh mục ngay (route gắn cùng cache).
func TestCatalogCacheAPI_CategoryAndDepartmentEdits(t *testing.T) {
	cc := newCatalogCache(t)
	s := newAuthServer(t, nil, cc.deps)
	f := newCatalogFixture(t, s.db)
	createStaff(t, s.db, "admin@dvc.local", models.RoleSuperAdmin, nil)
	admin := testutil.WithBearer(s.staffToken(t, "admin@dvc.local"))
	detail := fmt.Sprintf("/api/services/%d", f.active.ID)
	for _, p := range []string{"/api/service-categories", detail} {
		getCatalog(t, s, p, http.StatusOK, "MISS")
		getCatalog(t, s, p, http.StatusOK, "HIT")
	}

	var category models.ServiceCategory
	s.db.First(&category, f.justice.ID)
	put := func(path, body string) {
		t.Helper()
		if res := testutil.Do(t, s.e, http.MethodPut, path, admin, testutil.WithJSON(body)); res.Status != http.StatusOK {
			t.Fatalf("PUT %s: %d %s", path, res.Status, res.Body)
		}
	}
	put(fmt.Sprintf("/api/admin/service-categories/%d", category.ID), fmt.Sprintf(`{"code":"TP","name":"Tư pháp mới",
		"sort_order":1,"updated_at":%q}`, category.UpdatedAt.Format(time.RFC3339Nano)))
	if res := getCatalog(t, s, "/api/service-categories", http.StatusOK, "MISS"); !strings.Contains(res.Body, "Tư pháp mới") {
		t.Errorf("nhóm sau khi sửa: %s; muốn tên mới", res.Body)
	}

	var department models.Department
	s.db.First(&department, f.active.DepartmentID)
	put(fmt.Sprintf("/api/admin/departments/%d", department.ID), fmt.Sprintf(`{"code":%q,"name":"Phòng Tư pháp mới",
		"address":"Tầng 2","leader_id":null,"updated_at":%q}`, department.Code, department.UpdatedAt.Format(time.RFC3339Nano)))
	if res := getCatalog(t, s, detail, http.StatusOK, "MISS"); !strings.Contains(res.Body, "Phòng Tư pháp mới") {
		t.Errorf("chi tiết sau khi sửa phòng ban: %s; muốn tên phòng mới", res.Body)
	}
}

// Mỗi lần dựng server (khởi động API sau seed / migrate) bỏ cache danh mục cũ.
func TestCatalogCacheAPI_BootInvalidates(t *testing.T) {
	cc := newCatalogCache(t)
	var deps server.Deps
	s := newAuthServer(t, nil, cc.deps, func(d *server.Deps) { deps = *d })
	f := newCatalogFixture(t, s.db)
	path := fmt.Sprintf("/api/services/%d", f.active.ID)
	getCatalog(t, s, path, http.StatusOK, "MISS")
	getCatalog(t, s, path, http.StatusOK, "HIT")
	restarted := authServer{e: server.New(deps), db: s.db, jwt: s.jwt}
	getCatalog(t, restarted, path, http.StatusOK, "MISS")
}

// Redis không dùng được: cả 3 endpoint vẫn 200 (đọc DB, MISS).
func TestCatalogCacheAPI_RedisDownStillServes(t *testing.T) {
	rdb := testutil.Redis(t)
	down := cache.NewVersionedCache(rdb, services.CatalogNamespace)
	_ = rdb.Close()
	s := newAuthServer(t, nil, func(d *server.Deps) { d.CatalogCache = down })
	f := newCatalogFixture(t, s.db)
	for _, path := range []string{"/api/service-categories", "/api/services", fmt.Sprintf("/api/services/%d", f.active.ID)} {
		getCatalog(t, s, path, http.StatusOK, "MISS")
	}
}
