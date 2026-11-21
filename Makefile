.PHONY: setup build test run worker up down migrate admin transfer backup restore
setup:
	go run ./cmd/manage setup
build:
	go build ./...
	npm run build --prefix web
test:
	go test -count=1 ./...
run:
	go run ./cmd/server
worker:
	go run ./cmd/worker
up:
	docker compose up --build -d
down:
	docker compose down
migrate:
	go run ./cmd/manage migrate
admin:
	go run ./cmd/manage admin
transfer:
	go run ./cmd/manage transfer data/state.json
backup:
	go run ./cmd/manage backup
restore:
	go run ./cmd/manage restore $(FILE) --confirm
