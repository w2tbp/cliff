VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS = -ldflags "-X main.version=$(VERSION)"

.PHONY: build web dist test vet fmt run clean

build: web
	go build $(LDFLAGS) -o cliff .

web:
	cd web && npm run build

dist: web
	@mkdir -p build
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build $(LDFLAGS) -o build/cliff-linux-amd64 .
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build $(LDFLAGS) -o build/cliff-linux-arm64 .
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build $(LDFLAGS) -o build/cliff-windows-amd64.exe .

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
	rm -rf build
