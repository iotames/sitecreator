.PHONY: tidy test vet build check submodules

submodules:
	git submodule update --init --recursive

tidy:
	go mod tidy
	cd lib/agent && go mod tidy
	cd lib/experience && go mod tidy

test:
	go test ./...
	cd lib/agent && go test ./...
	cd lib/experience && go test ./...

vet:
	go vet ./...
	cd lib/agent && go vet ./...
	cd lib/experience && go vet ./...

build:
	mkdir -p bin
	go build -o bin/sitecreator ./cmd/sitecreator

check: test vet build
