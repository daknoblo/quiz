.PHONY: build run generate fmt test check
build:
	CGO_ENABLED=0 go build -trimpath -o bin/quiz ./cmd/quiz
	go build -trimpath -o bin/quizctl ./cmd/quizctl
run:
	go run ./cmd/quiz
generate:
	go run github.com/a-h/templ/cmd/templ@v0.3.1100 generate
fmt:
	gofmt -w cmd internal
test:
	go test -race ./...
check:
	test -z "$$(gofmt -l cmd internal)"
	go vet ./...
	golangci-lint run
	go test -race ./...
	go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...
