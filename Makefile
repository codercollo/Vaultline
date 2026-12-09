DB_URL ?= postgresql://vaultline:secret@localhost:5432/vaultline?sslmode=disable

.PHONY: postgres createdb dropdb migrateup migratedown sqlc proto mock db_schema db_docs server test lint docker

postgres:
	docker run --name vaultline-postgres -e POSTGRES_USER=vaultline -e POSTGRES_PASSWORD=secret -p 5432:5432 -d postgres:16-alpine

createdb:
	docker exec -it vaultline-postgres createdb --username=vaultline --owner=vaultline vaultline

dropdb:
	docker exec -it vaultline-postgres dropdb --username=vaultline vaultline

migrateup:
	migrate -path db/migration -database "$(DB_URL)" -verbose up

migratedown:
	migrate -path db/migration -database "$(DB_URL)" -verbose down 1

sqlc:
	sqlc generate

proto:
	@echo "proto target active in M2"

mock:
	@echo "mock target active in M2"

db_schema:
	dbml2sql --postgres -o doc/schema.sql doc/db.dbml

db_docs: db_schema
	dbdocs build doc/db.dbml

server:
	go run ./cmd/vaultline

test:
	go test -v -race -cover ./...

lint:
	golangci-lint run

docker:
	docker build -t vaultline:latest .