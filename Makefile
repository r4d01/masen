all: test build

build:
	go build ./cmd/masen

test:
	go test -race -count=1 ./...

install: build test
	go install ./cmd/masen
