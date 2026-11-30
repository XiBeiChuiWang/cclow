.PHONY: test test-integration vet build run

test:
	go test ./...

test-integration:
	@test -n "$$CCLOW_TEST_MYSQL_DSN" || (echo 'CCLOW_TEST_MYSQL_DSN is required'; exit 1)
	go test -race -count=1 ./...

vet:
	go vet ./...

build:
	mkdir -p bin
	go build -o bin/cclow ./cmd/cclow
	go build -o bin/cclow-web ./cmd/cclow-web
	go build -o bin/cclow-inspect ./cmd/cclow-inspect

run:
	go run ./cmd/cclow -config config.local.json
