.PHONY: build install test clean

BIN := demomaker
PREFIX ?= $(HOME)/.local/bin

build:
	go build -ldflags "-s -w" -o $(BIN) ./cmd/demomaker

install: build
	install -d $(PREFIX)
	install -m 755 $(BIN) $(PREFIX)/$(BIN)

test:
	go test ./...

clean:
	rm -f $(BIN)
