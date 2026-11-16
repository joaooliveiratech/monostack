BINARY := monostack
CMD := ./cmd/monostack
LOCAL_BIN ?= $(HOME)/bin
GO ?= go

GOFLAGS ?= -buildvcs=false

.PHONY: build install-local clean test test-cover lint

build:
	$(GO) build $(GOFLAGS) -o $(BINARY) $(CMD)

install-local:
	mkdir -p $(LOCAL_BIN)
	rm -f $(LOCAL_BIN)/$(BINARY)
	$(GO) build $(GOFLAGS) -o $(LOCAL_BIN)/$(BINARY) $(CMD)

clean:
	rm -f $(BINARY)

test:
	$(GO) test ./...

test-cover:
	$(GO) test -coverprofile=coverage.out ./...
	$(GO) tool cover -html=coverage.out -o coverage.html

lint:
	golangci-lint run ./...
