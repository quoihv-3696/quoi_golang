BACKEND := backend
FRONTEND := frontend
NOTIFICATION := notification-service
# Các module Go trong go.work. go test / vet / lint với ./... không vượt ranh giới module nên lặp từng module, mỗi module
# một danh sách package (backend bỏ docs/ do swag sinh).
MODULES := $(BACKEND) events $(NOTIFICATION)
PKGS_$(BACKEND) := ./cmd/... ./internal/...
PKGS_events := ./...
PKGS_$(NOTIFICATION) := ./...
# per_module chạy lệnh $(1) trong từng module với danh sách package của module đó, dừng ở module lỗi đầu tiên.
per_module = set -e; $(foreach m,$(MODULES),echo "== $(m)"; (cd $(m) && $(1) $(PKGS_$(m)));)
# Thư mục migration theo SERVICE: mặc định backend (DB API), SERVICE=notification là DB notification_service.
MIGRATIONS_DIR := $(if $(filter notification,$(SERVICE)),$(NOTIFICATION)/migrations,$(BACKEND)/migrations)
# DATABASE_URL dạng postgres:// đổi sang scheme pgx5:// của golang-migrate (sed dùng "|": "#" trong biến Make là comment).
MIGRATE_DB = "$$(printf '%s' "$$DATABASE_URL" | sed 's|^postgres\(ql\)\{0,1\}://|pgx5://|')"
SWAG := go run github.com/swaggo/swag/cmd/swag@v1.16.6
GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
MIGRATE := go run -tags pgx5 github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1
# Hạn mỗi package test (mặc định go test 10m): test của internal/server (Postgres + Redis thật, -race) mất ~8 phút, máy
# chậm vượt 10 phút thì cả package fail vì timeout dù không test nào sai. Giữ bằng -timeout trong .github/workflows/ci.yml.
GO_TEST_TIMEOUT := 20m

.PHONY: up down db-create run run-notification test cover vet lint swag gen-api keygen migrate-new migrate-force \
	migrate-goto mock erd e2e rl-reset dlq-redrive

up:
	docker compose up -d --wait

# Tạo các DB phụ (public_service_test, notification_service, notification_service_test) cho volume Postgres đã có từ
# trước; chạy lại nhiều lần được. Volume mới thì Postgres tự chạy file này lúc khởi tạo.
db-create:
	docker compose exec -T postgres psql -q -U public_service -d public_service -v ON_ERROR_STOP=1 < docker/init-databases.sql

down:
	docker compose down

# Chạy trong backend/ nên .env và thư mục storage nằm ở backend/.
run:
	cd $(BACKEND) && go run ./cmd/api

# notification-service (cổng 8081) đọc notification-service/.env; cần `make up && make db-create`.
run-notification:
	cd $(NOTIFICATION) && go run ./cmd/notification

# Chuyển mọi email park trong psms.email.dlq về psms.email để gửi lại (chạy sau khi sửa nguyên nhân, vd. SMTP hồi phục);
# in số message đã chuyển. Đọc notification-service/.env.
dlq-redrive:
	cd $(NOTIFICATION) && go run ./cmd/dlq-redrive

# Test cả 3 module (cần Postgres + Redis + RabbitMQ của make up và DB của make db-create).
test:
	@$(call per_module,go test -race -count=1 -timeout $(GO_TEST_TIMEOUT))

# Coverage theo package. handlers chỉ được kiểm qua test của server nên số riêng của nó thấp.
cover:
	@$(call per_module,go test -race -count=1 -cover -timeout $(GO_TEST_TIMEOUT))

vet:
	@$(call per_module,go vet)

# gofmt + go vet + staticcheck... theo cấu hình .golangci.yml ở gốc repo (dùng chung cho mọi module)
lint:
	@$(call per_module,$(GOLANGCI_LINT) run --config "$(CURDIR)/.golangci.yml")

# Sinh lại Swagger (backend/docs/docs.go, swagger.json, swagger.yaml) từ annotation trên handler.
swag:
	cd $(BACKEND) && $(SWAG) init --dir ./ --generalInfo cmd/api/main.go --output docs --outputTypes go,json,yaml --quiet

# Sinh lại type TypeScript cho frontend từ Swagger (chạy sau make swag). CI báo lỗi nếu quên.
gen-api:
	cd $(FRONTEND) && pnpm gen:api

# Sinh cặp khóa Ed25519 ký access token, in JWT_PRIVATE_KEY= và JWT_PUBLIC_KEY= để dán vào backend/.env (chỉ API giữ khóa
# riêng; khóa công khai cho bên chỉ kiểm chữ ký). Không ghi file, không lưu ở đâu.
keygen:
	@cd $(BACKEND) && go run ./cmd/keygen

# Tạo cặp file migration mới (up/down): make migrate-new NAME=add_xxx (backend) hoặc thêm SERVICE=notification.
# Số version chốt lúc rebase trước merge: CI (scripts/check-migration-versions.sh) chặn trùng / lùi số so với master.
migrate-new:
	@test -n "$(NAME)" || { echo "cần NAME, vd: make migrate-new NAME=add_citizen_avatar"; exit 1; }
	$(MIGRATE) create -ext sql -dir $(MIGRATIONS_DIR) -seq $(NAME)

# Gỡ trạng thái dirty sau khi đã xử lý migration lỗi: make migrate-force V=<version cuối chạy thành công>
# (DATABASE_URL dạng URL lấy từ biến môi trường, vd. DATABASE_URL=postgres://... make migrate-force V=2; DB của
# notification-service thì thêm SERVICE=notification).
migrate-force:
	@test -n "$(V)" -a -n "$(DATABASE_URL)" || { echo "cần V và DATABASE_URL, vd: DATABASE_URL=postgres://... make migrate-force V=2"; exit 1; }
	$(MIGRATE) -path $(MIGRATIONS_DIR) -database $(MIGRATE_DB) force $(V)

# Rollback có chủ đích về version V (chạy các file .down.sql sau V): make migrate-goto V=<N-1>, cùng DATABASE_URL /
# SERVICE như migrate-force. Không dùng "down 1" mù: kiểm version hiện tại trong schema_migrations trước.
migrate-goto:
	@test -n "$(V)" -a -n "$(DATABASE_URL)" || { echo "cần V và DATABASE_URL, vd: DATABASE_URL=postgres://... make migrate-goto V=12"; exit 1; }
	$(MIGRATE) -path $(MIGRATIONS_DIR) -database $(MIGRATE_DB) goto $(V)

# Xóa mọi bucket rate limit (key rate:rl:*) trong Redis của docker-compose, vd. trước demo hoặc khi tự bị 429 lúc thử.
rl-reset:
	docker compose exec -T redis sh -c "redis-cli --scan --pattern 'rate:rl:*' | xargs -r redis-cli DEL"

# Mock API từ Swagger để dựng UI khi backend chưa xong (cần Node.js), chạy ở cổng 4010.
mock:
	npx -y @stoplight/prism-cli@5 mock $(BACKEND)/docs/swagger.json -p 4010

# Sinh lại ảnh ERD từ khối Mermaid trong docs/database-erd.md (cần Node.js).
erd:
	@src=$$(mktemp); \
	awk '/^```mermaid/{f=1;next} f&&/^```/{exit} f' docs/database-erd.md > $$src; \
	npx -y -p @mermaid-js/mermaid-cli mmdc -i $$src -o docs/images/database-erd.png -s 3 -b white; \
	status=$$?; rm -f $$src; exit $$status

# E2E luồng nộp - xử lý - trả kết quả - chat bằng Hurl. Cần API chạy với SEED_DEMO=true và RATE_LIMIT_PROFILE=relaxed,
# cùng notification-service đang chạy (hồ sơ tự trả kết quả khi nhận notification.emailed; không có thì bước 10 hết hạn
# chờ). Mỗi lần chạy tự sinh công dân mới (CCCD 12 số, email, SĐT 09 + 8 số) nên chạy lại được. Đổi API đích bằng E2E_BASE
# (mặc định http://localhost:8080; nên trỏ API cách ly vì unread chat của manager.congan phải sạch), mật khẩu tài khoản demo
# bằng E2E_PASSWORD (mặc định password123). Không nằm trong CI.
# cccd và phone bọc nháy kép để Hurl không hiểu là số rồi bỏ số 0 đầu.
e2e:
	@command -v hurl >/dev/null 2>&1 || { echo "Chưa cài hurl. Cài bằng: brew install hurl (hoặc xem https://hurl.dev/docs/installation.html)"; exit 1; }
	@set -e; \
	digits() { LC_ALL=C tr -dc '0-9' </dev/urandom | head -c "$$1"; }; \
	cccd="$$(digits 12)"; phone="09$$(digits 8)"; mail="e2e-$$(digits 10)@example.com"; \
	hurl --test \
		--variable "base=$${E2E_BASE:-http://localhost:8080}" \
		--variable "password=$${E2E_PASSWORD:-password123}" \
		--variable "cccd=\"$$cccd\"" \
		--variable "email=$$mail" \
		--variable "phone=\"$$phone\"" \
		tests/hurl/demo_flow.hurl
