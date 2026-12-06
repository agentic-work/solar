.PHONY: all fmt vet lint test coverage mutation fuzz vulncheck accuracy build examples

all: lint coverage build

fmt:
	gofmt -w .

vet:
	go vet ./...
	GOOS=darwin go vet ./...
	GOOS=windows go vet ./...

lint: vet
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)
	go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
	node scripts/ci/check-line-length.mjs

test:
	go test -count=1 ./...

coverage:
	bash scripts/check-coverage.sh

mutation:
	bash scripts/check-mutation.sh

fuzz:
	go test -run='^$$' -fuzz='^FuzzDayEvents$$' -fuzztime=30s .

vulncheck:
	go mod verify
	go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...

accuracy:
	go run ./internal/accuracy

build:
	go build -trimpath -o bin/ ./cmd/sun

examples:
	for d in examples/*/; do go run ./$$d > /dev/null || exit 1; done
