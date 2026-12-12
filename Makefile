.PHONY: build install clean check ci

build:
	mkdir -p ./bin
	go build -o ./bin/gocheck .

install:
	go install .

clean:
	rm -f ./bin/gocheck

check:
	@if command -v gocheck >/dev/null 2>&1; then \
		gocheck; \
	else \
		go mod tidy && \
		golangci-lint fmt && \
		golangci-lint run --fix=false && \
		go test ./...; \
	fi

ci:
	@if command -v gocheck >/dev/null 2>&1; then \
		gocheck -mode=ci; \
	else \
		go mod tidy -diff && \
		golangci-lint fmt --diff && \
		golangci-lint run --fix=false && \
		go test -race -shuffle=on ./...; \
	fi
