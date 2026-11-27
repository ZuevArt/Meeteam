.DEFAULT_GOAL := up
COMPOSE ?= docker compose
SETUP_IMAGE ?= meeteam-setup:local
FILE ?=
SOURCE ?=

.PHONY: help docker-check setup build up down stop restart logs ps open migrate admin import seed backup restore test run worker transfer
help:
	@printf '%s\n' 'make up       — собрать и запустить БД, API и worker' 'make down     — остановить, сохранив базу' 'make restart  — перезапустить API и worker' 'make logs     — смотреть логи' 'make ps       — состояние контейнеров' 'make open     — открыть http://localhost:8080 (macOS)' 'make backup   — резервная копия в data/backups' 'make import   — запустить импорт (SOURCE=... для одного источника)'
docker-check:
	@docker compose version >/dev/null || { echo 'Нужен Docker Desktop с Docker Compose.'; exit 1; }
	@docker info >/dev/null 2>&1 || { echo 'Запустите Docker Desktop и повторите make up.'; exit 1; }
setup: docker-check
	@if [ -f .env ]; then \
		echo '.env уже существует; настройки сохранены.'; \
	else \
		docker build --target setup -t "$(SETUP_IMAGE)" . && \
		docker run --rm --user "$$(id -u):$$(id -g)" --mount 'type=bind,src=$(CURDIR),dst=/workspace' "$(SETUP_IMAGE)"; \
	fi
build: setup
	$(COMPOSE) build
up: setup
	$(COMPOSE) up --build -d --wait --wait-timeout 180
	@printf '\nMeeteam: http://localhost:8080\nАдминистратор: ADMIN_EMAIL / ADMIN_PASSWORD в локальном .env\n'
down: docker-check
	$(COMPOSE) down
stop: docker-check
	$(COMPOSE) stop
restart: docker-check
	$(COMPOSE) restart api worker
logs: docker-check
	$(COMPOSE) logs -f --tail=100 api worker init
ps: docker-check
	$(COMPOSE) ps -a
open:
	open http://localhost:8080
migrate: docker-check
	$(COMPOSE) exec -T api /app/manage migrate
admin: docker-check
	$(COMPOSE) exec -T api /app/manage admin
import: docker-check
	$(COMPOSE) exec -T api /app/manage import $(SOURCE)
seed: docker-check
	@test -n "$$DEMO_PASSWORD" || { echo 'Задайте DEMO_PASSWORD для демо-аккаунтов.'; exit 1; }
	$(COMPOSE) exec -T -e DEMO_PASSWORD api /app/manage seed
backup: docker-check
	$(COMPOSE) exec -T api /app/manage backup
restore: docker-check
	@test -n "$(FILE)" || { echo 'Укажите FILE=/app/data/backups/имя.dump (путь внутри контейнера).'; exit 1; }
	$(COMPOSE) up -d --wait db
	$(COMPOSE) stop api worker
	$(COMPOSE) run --rm --no-deps init /app/manage restore "$(FILE)" --confirm
	$(COMPOSE) up -d --wait --wait-timeout 180
# Development checks require Go; ordinary application startup needs only Docker and make.
test:
	go test -count=1 ./...
run: up
worker: up
transfer: docker-check
	@test -f data/state.json || { echo 'Нет data/state.json для переноса.'; exit 1; }
	$(COMPOSE) run --rm --no-deps -v "$(CURDIR)/data/state.json:/app/data/state.json:ro" init /app/manage transfer /app/data/state.json
