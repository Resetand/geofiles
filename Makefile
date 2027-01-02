GEOIP_URL ?= https://raw.githubusercontent.com/runetfreedom/russia-blocked-geoip/release/geoip.dat
GEOSITE_URL ?= https://raw.githubusercontent.com/runetfreedom/russia-blocked-geosite/release/geosite.dat

CURL := curl --fail --silent --show-error --location \
	--retry 5 --retry-all-errors --retry-delay 2

.PHONY: fetch test build

fetch:
	@mkdir -p inputs
	$(CURL) "$(GEOSITE_URL)" -o inputs/geosite.dat.part
	mv -f inputs/geosite.dat.part inputs/geosite.dat
	$(CURL) "$(GEOIP_URL)" -o inputs/geoip.dat.part
	mv -f inputs/geoip.dat.part inputs/geoip.dat
	@echo "fetched inputs/geosite.dat inputs/geoip.dat"

test:
	go test ./...

build:
	@test -f inputs/geosite.dat || { echo "inputs/geosite.dat missing; run 'make fetch'"; exit 1; }
	@test -f inputs/geoip.dat || { echo "inputs/geoip.dat missing; run 'make fetch'"; exit 1; }
	go run .
	@echo "built dist/"
