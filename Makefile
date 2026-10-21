.PHONY: all build test run clean install

BINARY_NAME=watcher

all: test build

build:
	go build -o bin/$(BINARY_NAME) ./cmd/watcher

test:
	go test -v ./...

run:
	go run ./cmd/watcher

clean:
	rm -rf bin/

install:
	go install ./cmd/watcher
