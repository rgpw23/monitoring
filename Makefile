.PHONY: help run build test fmt vet lint docker-up docker-down docker-logs clean

help:
	@echo "CS2 Market Pulse"
	@echo ""
	@echo "  make run          — запустить сервер локально (go run)"
	@echo "  make build        — собрать бинарник в bin/server"
	@echo "  make test         — запустить unit-тесты"
	@echo "  make fmt          — gofmt по проекту"
	@echo "  make vet          — go vet"
	@echo "  make docker-up    — поднять приложение и PostgreSQL в Docker"
	@echo "  make docker-down  — остановить контейнеры"
	@echo "  make docker-logs  — логи контейнеров"
	@echo "  make clean        — удалить артефакты сборки"

run:
	go run ./cmd/server

build:
	mkdir -p bin
	go build -trimpath -ldflags="-s -w" -o bin/server ./cmd/server

test:
	go test ./...

fmt:
	gofmt -w cmd internal web

vet:
	go vet ./...

docker-up:
	docker compose up --build -d

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f --tail=120

clean:
	rm -rf bin tmp
