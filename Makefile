GO_PKGS := ./cmd/... ./internal/...

.PHONY: up down run test vet

up:
	docker compose up -d --wait

down:
	docker compose down

run:
	go run ./cmd/api

test:
	go test -race -count=1 $(GO_PKGS)

vet:
	go vet $(GO_PKGS)
