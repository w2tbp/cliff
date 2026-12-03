VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: build web test vet fmt run clean

build: web
	go build -ldflags "-X main.version=$(VERSION)" -o cliff .

web:
	cd web && npm run build

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

run: build
	./cliff serve

clean:
	rm -f cliff cliff.exe
