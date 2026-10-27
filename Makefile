BACKEND := backend
GO_PKGS := ./cmd/... ./internal/...
MIGRATE := go run -tags pgx5 github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1

.PHONY: up down run test vet migrate-new migrate-force erd

up:
	docker compose up -d --wait

down:
	docker compose down

# Chạy trong backend/ nên .env và thư mục storage nằm ở backend/.
run:
	cd $(BACKEND) && go run ./cmd/api

test:
	cd $(BACKEND) && go test -race -count=1 $(GO_PKGS)

vet:
	cd $(BACKEND) && go vet $(GO_PKGS)

# Tạo cặp file migration mới (up/down) trong backend/migrations: make migrate-new NAME=add_xxx
migrate-new:
	@test -n "$(NAME)" || { echo "cần NAME, vd: make migrate-new NAME=add_citizen_avatar"; exit 1; }
	cd $(BACKEND) && $(MIGRATE) create -ext sql -dir migrations -seq $(NAME)

# Gỡ trạng thái dirty sau khi đã xử lý migration lỗi: make migrate-force V=<version cuối chạy thành công>
# (DATABASE_URL dạng URL lấy từ biến môi trường, vd. DATABASE_URL=postgres://... make migrate-force V=2).
migrate-force:
	@test -n "$(V)" -a -n "$(DATABASE_URL)" || { echo "cần V và DATABASE_URL, vd: DATABASE_URL=postgres://... make migrate-force V=2"; exit 1; }
	cd $(BACKEND) && $(MIGRATE) -path migrations -database "$$(printf '%s' "$$DATABASE_URL" | sed 's#^postgres\(ql\)\{0,1\}://#pgx5://#')" force $(V)

# Sinh lại ảnh ERD từ khối Mermaid trong docs/database-erd.md (cần Node.js).
erd:
	@src=$$(mktemp); \
	awk '/^```mermaid/{f=1;next} f&&/^```/{exit} f' docs/database-erd.md > $$src; \
	npx -y -p @mermaid-js/mermaid-cli mmdc -i $$src -o docs/images/database-erd.png -s 3 -b white; \
	status=$$?; rm -f $$src; exit $$status
