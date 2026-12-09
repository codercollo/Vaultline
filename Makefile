# Vaultline development targets
.PHONY: postgres createdb migrateup migratedown sqlc proto mock db_docs server test lint docker

postgres:
\tdocker compose up -d postgres

createdb:
\t@echo "Create the application database here"

migrateup:
\t@echo "Run database migrations up here"

migratedown:
\t@echo "Run database migrations down here"

sqlc:
\tsqlc generate

proto:
\tbuf generate

mock:
\tmockgen -source=db/store.go -destination=db/mock/store.go -package=mock

db_docs:
\t@echo "Generate database documentation here"

server:
\tgo run ./cmd/vaultline

test:
\tgo test -race ./...

lint:
\tgolangci-lint run

docker:
\tdocker compose build
