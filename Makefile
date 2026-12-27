.PHONY: build test race lint run run-intel fixture-synth vhs clean release snapshot

APP      := silicon-top
GO       ?= go
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS  := -s -w -X main.version=$(VERSION)
FIXTURE  := fixtures/mactop-m4.ndjson
SYNTH    := fixtures/synth-m4.ndjson

build:
	$(GO) build -ldflags '$(LDFLAGS)' -o $(APP) ./cmd/$(APP)

test:
	$(GO) test ./...

race:
	$(GO) test -race ./...

lint:
	$(GO) vet ./...
	@test -z "$$(gofmt -l . | grep -v '^vendor/')" || { gofmt -l .; echo 'gofmt: files need formatting'; exit 1; }

# Replay the real fixture so the TUI runs anywhere (Linux included).
run: build
	./$(APP) --replay $(FIXTURE) --loop

run-intel: build
	./$(APP) --replay fixtures/intel-degraded.ndjson --loop

# 300 lines of jittered history from the 4-line real capture, for demos.
fixture-synth:
	$(GO) run ./tools/synthfixture -in $(FIXTURE) -n 300 > $(SYNTH)

# Render every tape in tapes/ to docs/img/. Needs vhs, ttyd and ffmpeg.
vhs: build fixture-synth
	@mkdir -p docs/img
	@for t in tapes/*.tape; do echo "vhs $$t"; vhs $$t; done

snapshot:
	goreleaser release --snapshot --clean

release:
	goreleaser release --clean

clean:
	rm -f $(APP) $(SYNTH)
	rm -rf dist
