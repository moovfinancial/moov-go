ifneq (,$(wildcard ./secrets.env))
    include secrets.env
    export
endif

.PHONY: build
build:
	go build ./...

.PHONY: pactlint
pactlint:
	@go run github.com/moovfinancial/go-agent-pact/linter/cmd/pactlint@latest -minimal ./...
	@echo "pactlint: no findings"

.PHONY: check
check: pactlint
ifeq ($(OS),Windows_NT)
	go test ./...
else
	@wget -O lint-project.sh https://raw.githubusercontent.com/moov-io/infra/master/go/lint-project.sh
	@chmod +x ./lint-project.sh
	COVER_THRESHOLD=30.0 GOTEST_PKGS=./... ./lint-project.sh
endif

.PHONY: clean
clean:
	@rm -rf ./bin/ ./tmp/ coverage.txt misspell* staticcheck lint-project.sh

.PHONY: cover-test cover-web
cover-test:
	go test -coverprofile=cover.out ./...

cover-web:
	go tool cover -html=cover.out

examples-e2ee:
	go test ./examples/e2ee/...