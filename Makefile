.PHONY: build test integration check fmt docs

build:
	go build -o bin/terraform-provider-socket .

test:
	go test -race ./...

integration: build
	python3 scripts/integration.py

fmt:
	gofmt -w main.go internal
	terraform fmt -recursive examples

check:
	test -z "$$(gofmt -l main.go internal)"
	terraform fmt -check -recursive examples
	go vet ./...
	go test -race ./...

docs: build
	python3 scripts/generate_docs.py
