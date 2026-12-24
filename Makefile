.PHONY: setup dev build server web test test-helper lint migrate admin backup restore verify-backup scan
setup:
	cd backend && go mod download
	cd frontend && npm ci
server:
	cd backend && go build -o ../bin/penggit ./cmd/penggit
web:
	cd frontend && npm run build
build: web server
dev: build
	./bin/penggit
test: server
	cd backend && go test ./...
	cd frontend && npm test
	python3 tests/integration.py
	python3 tests/accounts.py
	python3 tests/backup.py -v
	python3 tests/recovery.py
test-helper: server
	python3 tests/helper.py
lint:
	cd backend && go vet ./... && test -z "$$(gofmt -l cmd)"
	cd frontend && npm run lint
scan:
	cd backend && govulncheck ./...
	cd frontend && npm audit
migrate: server
	./bin/penggit migrate
admin: server
	@test -n "$$ADMIN_USER" || (echo "Set ADMIN_USER to an existing verified username"; exit 1)
	./bin/penggit admin "$$ADMIN_USER"
backup:
	python3 scripts/backup.py backup
verify-backup:
	python3 scripts/backup.py verify
restore:
	python3 scripts/backup.py restore
