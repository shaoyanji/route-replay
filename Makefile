BINARY := bin/routereplay
PKG    := ./cmd/routereplay

.PHONY: all build test race cover bench vet fmt install demo clean diff-demo

all: vet test build

build:
	@mkdir -p bin
	go build -o $(BINARY) $(PKG)
	@echo "built $(BINARY)"

test:
	go test ./...

race:
	go test -race ./...

cover:
	go test -cover ./...

bench:
	go test -run '^$$' -bench . -benchmem ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

install:
	go install $(PKG)

demo: build
	./$(BINARY) demo

# Score the sample dataset twice and diff the two scorecards. Proves the
# regression path works end to end without needing a changed router.
diff-demo: build
	@mkdir -p bin
	./$(BINARY) run --dataset testdata/intents.json --json bin/base.json >/dev/null
	./$(BINARY) run --dataset testdata/intents.json --json bin/head.json >/dev/null
	./$(BINARY) diff --base bin/base.json --head bin/head.json

clean:
	rm -rf bin
