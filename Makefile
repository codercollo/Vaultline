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
	rm -rf pb/* gateway/swagger/*
	mkdir -p pb gateway/swagger
	protoc --proto_path=proto \
		--go_out=pb --go_opt=paths=source_relative \
		--go-grpc_out=pb --go-grpc_opt=paths=source_relative \
		--grpc-gateway_out=pb --grpc-gateway_opt=paths=source_relative \
		--openapiv2_out=gateway/swagger --openapiv2_opt=allow_merge=true,merge_file_name=vaultline \
		proto/*.proto

mock:
	mkdir -p db/mock
	mockgen -package=mockdb -destination=db/mock/store.go github.com/codercollo/vaultline/db Store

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