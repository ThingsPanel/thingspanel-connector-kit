# Keep downloads, compilation caches and temporary files inside this module.
export GOCACHE := $(CURDIR)/.cache/go-build
export GOMODCACHE := $(CURDIR)/.cache/mod
export GOPATH := $(CURDIR)/.cache/gopath
export GOTMPDIR := $(CURDIR)/.cache
export GOMAXPROCS := 2

.PHONY: prepare check build sample
prepare:
	@mkdir -p .cache bin
check: prepare
	go test -p 2 ./...
	go vet ./...
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null .
build: prepare
	CGO_ENABLED=0 go build -trimpath -o bin/dnp3-connector .
sample: prepare
	go run ./cmd/sample-outstation -listen 127.0.0.1:20000
