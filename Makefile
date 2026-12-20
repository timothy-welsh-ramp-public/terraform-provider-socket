.PHONY: build test integration mock acceptance check fmt docs

# `make integration mock` and `make integration acceptance` are two-goal commands.
# Reject combining modes before running any recipes, including with make -j.
ifneq ($(words $(filter mock acceptance,$(MAKECMDGOALS))),0)
ifneq ($(words $(filter mock acceptance,$(MAKECMDGOALS))),1)
$(error Choose one mode: make integration mock OR make integration acceptance)
endif
endif

build:
	go build -o bin/terraform-provider-socket .

test:
	go test -race ./...
	python3 -m unittest discover -s scripts -p '*_test.py'

# Keep the original command as a credentials-free alias for the mock suite.
integration:
ifeq ($(filter mock acceptance,$(MAKECMDGOALS)),)
	$(MAKE) mock
else
	@:
endif

mock: build
	python3 scripts/integration.py

acceptance: build
	python3 scripts/acceptance.py

fmt:
	gofmt -w main.go internal
	terraform fmt -recursive examples

check:
	test -z "$$(gofmt -l main.go internal)"
	terraform fmt -check -recursive examples
	go vet ./...
	go test -race ./...
	python3 -m unittest discover -s scripts -p '*_test.py'

docs: build
	python3 scripts/generate_docs.py

# All release operations run locally. Build/sign, verify, and upload are separate.
# Pass optional overrides to the script, which owns the default public fingerprint.
export GPG_FINGERPRINT
.PHONY: release-snapshot release release-verify release-draft
release-snapshot:
	python3 scripts/release.py build --snapshot --version "$(VERSION)"

release:
	python3 scripts/release.py build --version "$(VERSION)"

release-verify:
	python3 scripts/release.py verify --version "$(VERSION)"

release-draft:
	python3 scripts/release.py draft --version "$(VERSION)" --notes-file "$(NOTES_FILE)"
