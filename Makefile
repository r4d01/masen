all: test build

build:
	CGO_ENABLED=0 go build -trimpath ./cmd/masen

test:
	go test -count=1 ./...

install: build test
	CGO_ENABLED=0 go install -trimpath ./cmd/masen
