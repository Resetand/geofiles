GEOIP_URL ?= https://raw.githubusercontent.com/runetfreedom/russia-blocked-geoip/release/geoip.dat
GEOSITE_URL ?= https://raw.githubusercontent.com/runetfreedom/russia-blocked-geosite/release/geosite.dat

CURL := curl --fail --silent --show-error --location \
	--retry 5 --retry-all-errors --retry-delay 2

.PHONY: fetch test build

fetch:
	@mkdir -p inputs
	@set -eu; tmp=$$(mktemp -d inputs/.fetch.XXXXXXXX); \
	trap 'rm -rf "$$tmp"' EXIT; \
	$(CURL) "$(GEOSITE_URL)" -o "$$tmp/geosite.dat"; \
	$(CURL) "$(GEOIP_URL)" -o "$$tmp/geoip.dat"; \
	test -s "$$tmp/geosite.dat" && test -s "$$tmp/geoip.dat" || { echo "Empty DAT" >&2; exit 1; }; \
	mv "$$tmp/geosite.dat" "$$tmp/geoip.dat" inputs/

test:
	go test ./...

build:
	@test -f inputs/geosite.dat || { echo "inputs/geosite.dat missing; run 'make fetch'"; exit 1; }
	@test -f inputs/geoip.dat || { echo "inputs/geoip.dat missing; run 'make fetch'"; exit 1; }
	go run .
	@echo "built dist/"
