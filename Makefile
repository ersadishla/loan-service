.PHONY: test run server build fmt vet lint tidy docker-build docker-run up down

test:
	go test ./...

lint:
	golangci-lint run ./...

run:
	go run ./cmd/demo

server:
	go run ./cmd/server

build:
	go build -trimpath -o bin/server ./cmd/server

fmt:
	gofmt -w internal cmd

vet:
	go vet ./...

tidy:
	go mod tidy

docker-build:
	docker build -t amartha/loan-service .

docker-run: docker-build
	docker run --rm -p 8080:8080 amartha/loan-service

up:
	docker compose up --build

down:
	docker compose down
