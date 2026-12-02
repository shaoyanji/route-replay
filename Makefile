BINARY := bin/routereplay
PKG    := ./cmd/routereplay

.PHONY: all build test vet fmt install demo clean

all: vet test build

build:
	@mkdir -p bin
	go build -o $(BINARY) $(PKG)
	@echo "built $(BINARY)"

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

install:
	go install $(PKG)

demo: build
	./$(BINARY) demo

clean:
	rm -rf bin
