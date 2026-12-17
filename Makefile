.PHONY: web build test run
web:
	cd web && npm ci && npm run build
build: web
	CGO_ENABLED=0 go build -trimpath -o bin/school-rewards ./cmd/school-rewards
test:
	go vet ./... && go test ./...
run: build
	SR_DATA_DIR=./data ./bin/school-rewards
