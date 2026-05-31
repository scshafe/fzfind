GOTMPDIR ?= $(CURDIR)/.gotmp
BIN ?= bin/fzfind

.PHONY: build test lint vet clean

$(GOTMPDIR):
	mkdir -p $(GOTMPDIR)

build: $(GOTMPDIR)
	mkdir -p $(dir $(BIN))
	GOTMPDIR=$(GOTMPDIR) go build -o $(BIN) ./cmd/fzfind

test: $(GOTMPDIR)
	GOTMPDIR=$(GOTMPDIR) go test ./...

lint: vet

vet: $(GOTMPDIR)
	GOTMPDIR=$(GOTMPDIR) go vet ./...

clean:
	rm -rf bin $(GOTMPDIR)
