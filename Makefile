BIN := bin/umatch

.PHONY: build test test-short lint fmt recon clean

build:
	go build -o $(BIN) ./cmd/umatch

test:
	go test ./...

test-short:
	go test -short ./...

lint:
	golangci-lint run ./...

fmt:
	gofmt -w .

recon: build
	./$(BIN) recon

clean:
	rm -rf bin
