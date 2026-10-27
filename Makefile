BACKEND := backend
GO_PKGS := ./cmd/... ./internal/...
MIGRATE := go run github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1

.PHONY: up down run test vet migrate-new erd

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

# Sinh lại ảnh ERD từ khối Mermaid trong docs/database-erd.md (cần Node.js).
erd:
	@src=$$(mktemp); \
	awk '/^```mermaid/{f=1;next} f&&/^```/{exit} f' docs/database-erd.md > $$src; \
	npx -y -p @mermaid-js/mermaid-cli mmdc -i $$src -o docs/images/database-erd.png -s 3 -b white; \
	status=$$?; rm -f $$src; exit $$status
