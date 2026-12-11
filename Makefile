BIN := runbook

# Local Oracle Free for integration tests; port 1522 so it can run next to
# dbreader's container on 1521.
DEV_DB      := runbook-oracle
DEV_DSN     := oracle://runbook_ro:runbook_ro@127.0.0.1:1522/FREEPDB1
DEV_IMAGE   := gvenzl/oracle-free:23-slim-faststart

.PHONY: build test vet check serve dev-db-up dev-db-down dev-db-reset test-integration clean

build:
	go build -trimpath -o $(BIN) .

test:
	go test ./...

vet:
	go vet ./...

check:
	go run . check

## serve: run against the local dev database
serve:
	LINX_PROD_DSN=$(DEV_DSN) LINX_TEST_DSN=$(DEV_DSN) go run . serve

## dev-db-up: start (or create) the local Oracle; first start seeds it
dev-db-up:
	@docker start $(DEV_DB) 2>/dev/null || docker run -d --name $(DEV_DB) \
		-e ORACLE_PASSWORD=oracle -p 127.0.0.1:1522:1521 \
		-v "$(CURDIR)/dev/oracle:/container-entrypoint-initdb.d:ro" \
		$(DEV_IMAGE)
	@echo "waiting for the database..."
	@until docker logs $(DEV_DB) 2>&1 | grep -q "DATABASE IS READY TO USE"; do sleep 2; done
	@echo "ready: $(DEV_DSN)"

dev-db-down:
	docker stop $(DEV_DB)

## dev-db-reset: remove the container so the next dev-db-up seeds again
dev-db-reset:
	docker rm -f $(DEV_DB)

## test-integration: tests against the local dev database (make dev-db-up first)
test-integration:
	RUNBOOK_TEST_DSN=$(DEV_DSN) go test -tags integration -count=1 ./...

clean:
	rm -f $(BIN)
