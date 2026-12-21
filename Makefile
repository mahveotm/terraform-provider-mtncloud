BINARY=terraform-provider-mtncloud

.PHONY: build test testacc fmt vet lint tidy check install-local docs docs-check

build:
	go build -o $(BINARY) .

# Unit tests (fast, no live API).
test:
	go test -race ./...

# Acceptance tests (provisions real infrastructure; needs MTN_CLOUD_TOKEN).
testacc:
	TF_ACC=1 go test -race -count=1 -timeout 120m ./...

fmt:
	gofmt -w .

vet:
	go vet ./...

# Static analysis. Install once with:
#   brew install golangci-lint   (or see https://golangci-lint.run/welcome/install/)
lint:
	golangci-lint run ./...

tidy:
	go mod tidy

# Run local Go checks. CI also checks modules, vulnerabilities, docs, examples and release configuration.
check: build vet lint test
	@gofmt -l . | (! grep .) || (echo "Run 'make fmt'"; exit 1)

install-local: build
	mkdir -p ~/.terraform.d/plugins/registry.terraform.io/mahveotm/mtncloud/0.1.0/$$(go env GOOS)_$$(go env GOARCH)
	cp $(BINARY) ~/.terraform.d/plugins/registry.terraform.io/mahveotm/mtncloud/0.1.0/$$(go env GOOS)_$$(go env GOARCH)/

# Regenerate docs/ from schema descriptions + examples/ via tfplugindocs.
docs:
	go generate ./...

# Verify docs/ is current with the schema (use in CI so stale docs fail the build).
docs-check: docs
	@git diff --exit-code -- docs/ && test -z "$$(git ls-files --others --exclude-standard -- docs/)" || (echo "docs/ is stale — run 'make docs' and commit"; exit 1)

# Validate standalone modules against this checkout without installing a release.
# Nested resource and data source snippets can reference other examples.
.PHONY: examples
examples:
	terraform fmt -check -recursive -diff examples
	@set -eu; \
	work=$$(mktemp -d); \
	trap 'rm -rf "$$work"' EXIT; \
	go build -o "$$work/$(BINARY)" .; \
	export TF_CLI_CONFIG_FILE="$$work/dev.tfrc"; \
	printf 'provider_installation {\n  dev_overrides {\n    "mahveotm/mtncloud" = "%s"\n  }\n}\n' "$$work" > "$$TF_CLI_CONFIG_FILE"; \
	for module in examples/*/; do \
		set -- "$$module"*.tf; \
		[ -f "$$1" ] || continue; \
		echo "Validating $$module"; \
		terraform -chdir="$$module" validate -no-color; \
	done

# Compare against the latest stable release reachable from HEAD or v0.6.5,
# excluding the tag being built.
.PHONY: compatibility
compatibility: prior_release = $(shell git tag --list v0.6.5 --format='--merged=%(refname)')
compatibility: export BASELINE = $(shell git tag --merged HEAD $(prior_release) --sort=-version:refname | \
	awk '/^v[0-9]+\.[0-9]+\.[0-9]+$$/ && "refs/tags/" $$0 != ENVIRON["GITHUB_REF"] { print; exit }')
compatibility:
	@set -eu; \
	[ -n "$$BASELINE" ] || { echo "No stable baseline found. Fetch release tags and history."; exit 1; }; \
	echo "Checking compatibility with $$BASELINE"; \
	work=$$(mktemp -d); \
	trap 'rm -rf "$$work"' EXIT; \
	mkdir "$$work/src"; \
	git archive "refs/tags/$$BASELINE" | tar -x -C "$$work/src"; \
	(cd "$$work/src" && GOWORK=off go build -mod=readonly -o "$$work/baseline/$(BINARY)" .); \
	go build -mod=readonly -o "$$work/current/$(BINARY)" .; \
	COMPAT_DIR="$$work" go test -count=1 -v -run '^TestProviderCompatibility$$' ./internal/provider

.PHONY: catalog-check acceptance
catalog-check:
	TF_ACC= MTN_CHECK_CATALOG=1 go test -count=1 -timeout 3m -run '^TestLiveCatalogContracts$$' ./internal/client

acceptance:
	@python3 scripts/acceptance.py

# Only explicitly listed suites may run. No arbitrary test selectors.
LIVE_SUITES = monitoring security automation networking compute full
.PHONY: $(addprefix acceptance-,$(LIVE_SUITES))
$(addprefix acceptance-,$(LIVE_SUITES)): acceptance-%:
	@python3 scripts/acceptance.py $*
