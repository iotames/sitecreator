.PHONY: test vet build check submodules

submodules:
	git submodule update --init --recursive

test:
	go test ./...

vet:
	go vet ./...

build:
	mkdir -p bin
	go build -o bin/sitecreator ./cmd/sitecreator

check: test vet build
