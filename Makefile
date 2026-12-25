BIN := runbook

# Local Oracle Free for integration tests; port 1522 so it can run next to
# dbreader's container on 1521.
DEV_DB      := runbook-oracle
DEV_DSN     := oracle://runbook_ro:runbook_ro@127.0.0.1:1522/FREEPDB1
DEV_IMAGE   := gvenzl/oracle-free:23-slim-faststart

.PHONY: ui ui-dev ui-test app run-app build test vet check serve dev-db-up dev-db-down dev-db-refresh dev-db-reset test-integration clean

build: ui
	go build -trimpath -o $(BIN) .

test: ui-test
	go test ./...

## ui: build the frontend into web/dist, which the binary embeds; does
## nothing when no source changed
ui: web/dist/index.html

web/dist/index.html: web/node_modules/.package-lock.json $(shell find web/src) web/index.html web/vite.config.ts web/tsconfig.json
	cd web && npm run build
	@touch $@

web/node_modules/.package-lock.json: web/package.json web/package-lock.json
	cd web && npm ci
	@touch $@

## ui-dev: the frontend with hot reload on :5173; needs "make serve"
ui-dev: web/node_modules/.package-lock.json
	cd web && npm run dev

ui-test: web/node_modules/.package-lock.json
	cd web && npm run check && npm test

vet:
	go vet ./...

check:
	go run . check

## app: build runbook.app (macOS); copy it to /Applications to install
app: build
	rm -rf runbook.app
	mkdir -p runbook.app/Contents/MacOS runbook.app/Contents/Resources
	cp $(BIN) runbook.app/Contents/MacOS/runbook
	cp packaging/Info.plist runbook.app/Contents/
	cp packaging/AppIcon.icns runbook.app/Contents/Resources/
	codesign --force --sign - runbook.app

## run-app: the desktop app on this folder and the local dev database
run-app: ui
	SHOP_PROD_DSN=$(DEV_DSN) SHOP_TEST_DSN=$(DEV_DSN) go run . app -folder "$(CURDIR)"

## serve: run against the local dev database
serve: ui
	SHOP_PROD_DSN=$(DEV_DSN) SHOP_TEST_DSN=$(DEV_DSN) go run . serve -edit

## dev-db-up: start (or create) the local Oracle; first start seeds it
dev-db-up:
	@docker start $(DEV_DB) 2>/dev/null || docker run -d --name $(DEV_DB) \
		-e ORACLE_PASSWORD=oracle -p 127.0.0.1:1522:1521 \
		-v "$(CURDIR)/dev/oracle:/container-entrypoint-initdb.d:ro" \
		$(DEV_IMAGE)
	@echo "waiting for the database..."
	@until docker logs $(DEV_DB) 2>&1 | grep -q "DATABASE IS READY TO USE"; do sleep 2; done
	@$(MAKE) --no-print-directory dev-db-refresh
	@echo "ready: $(DEV_DSN)"

## dev-db-refresh: move the demo data forward to now (it is seeded relative
## to the day the container was created)
dev-db-refresh:
	@docker exec -i $(DEV_DB) sqlplus -s / as sysdba < dev/refresh-demo-data.sql

dev-db-down:
	docker stop $(DEV_DB)

## dev-db-reset: remove the container so the next dev-db-up seeds again
dev-db-reset:
	docker rm -f $(DEV_DB)

## test-integration: tests against the local dev database (make dev-db-up first)
test-integration: dev-db-refresh
	RUNBOOK_TEST_DSN=$(DEV_DSN) go test -tags integration -count=1 ./...

clean:
	rm -rf $(BIN) runbook.app
