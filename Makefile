BACKEND := backend
GO_PKGS := ./cmd/... ./internal/...

.PHONY: up down run test vet erd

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

# Sinh lại ảnh ERD từ khối Mermaid trong docs/database-erd.md (cần Node.js).
erd:
	@src=$$(mktemp); \
	awk '/^```mermaid/{f=1;next} f&&/^```/{exit} f' docs/database-erd.md > $$src; \
	npx -y -p @mermaid-js/mermaid-cli mmdc -i $$src -o docs/images/database-erd.png -s 3 -b white; \
	status=$$?; rm -f $$src; exit $$status
