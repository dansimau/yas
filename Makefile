MAKEFLAGS += -j4
COVERPKG ?= github.com/dansimau/yas/...
SRC = $(shell find cmd pkg \
				\( -type f -name '*.go' -o -type d \) \
				! -path '*_test.go' \
				! -path '*/.*' \
)

.PHONY: out
out: yas workyard lint test

yas: $(SRC)
	go build -o yas cmd/yas/main.go

workyard: $(SRC)
	go build -o workyard cmd/workyard/main.go

.PHONY: install
install: yas workyard
	sudo install -m 755 yas /usr/local/bin/yas
	sudo install -m 755 workyard /usr/local/bin/workyard

.PHONY: lint
lint:
ifeq ($(CI),true)
	@# In CI, report instead of fixing. The Go problem matcher registered by
	@# actions/setup-go turns the plain text output into annotations.
	go tool golangci-lint run --output.text.colors=false
else
	go tool golangci-lint fmt
	go tool golangci-lint run --fix
endif

.PHONY: test
test:
	mkdir -p coverage
	GOCMDTESTER_COVERPKG=$(COVERPKG) \
		time go test \
			./... \
			-count 1 \
			-json \
			-coverprofile=./coverage/main.cov \
			-covermode=atomic \
			-coverpkg=$(COVERPKG) | \
				tee test-results.json | \
				python3 bin/colourise-go-test-output.py >/dev/null

	go tool gocovmerge coverage/main.cov coverage/integration-tests.cov coverage/workyard-tests.cov > coverage/combined.out
	go tool cover -html=coverage/combined.out -o=coverage/cover.html
	go run github.com/vladopajic/go-test-coverage/v2@latest --config=./.testcoverage.yaml
