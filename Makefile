.PHONY: test build check

test:
	go test ./...

build:
	go build -trimpath -o tblg ./cmd/tblg

check:
	gofmt -w $$(find . -name '*.go')
	go vet ./...
	go test ./...
	go build ./cmd/tblg
