# gocheck

`gocheck` runs a go verification pipeline and outputs the least amount of information
an agent needs to act on the result of that pipeline. It aims at reducing context
load and preventing smaller models from performing operations that weren't requested
(double-checking, changing the pipeline).

With `gocheck`:

```console
$ gocheck
ok: tidy fmt lint test (9.2s, 827 tests, 1 skipped)
```

Without `gocheck`:

```console
$ go mod tidy && golangci-lint fmt && golangci-lint run --fix=false && go test ./...
0 issues.
ok   	github.com/liguyon/mu/cmd/mu	5.488s
ok   	github.com/liguyon/mu/internal/agent	0.337s
ok   	github.com/liguyon/mu/internal/config	(cached)
ok   	github.com/liguyon/mu/internal/core	0.010s
ok   	github.com/liguyon/mu/internal/ctxmgr	0.035s
ok   	github.com/liguyon/mu/internal/policy	0.214s
ok   	github.com/liguyon/mu/internal/server	1.639s
ok   	github.com/liguyon/mu/internal/session	0.012s
ok   	github.com/liguyon/mu/internal/skill	0.006s
ok   	github.com/liguyon/mu/internal/tool	0.131s
ok   	github.com/liguyon/mu/internal/ui	0.031s
```

`gocheck` with errors:

```console
$ gocheck
FAIL: lint  (golangci-lint run --fix=false --output.text.print-issued-lines=false)
internal/broken/broken.go:6:14: printf: fmt.Printf format %d has arg "not a number" of wrong type string (govet)
1 issues:
* govet: 1
full log: /tmp/example-4160227557/lint.log
```

## Usage

Requires go1.27 and `golangci-lint` v2.

Install:
```bash
git clone https://github.com/liguyon/gocheck && cd gocheck && go install .
```

Run Go checks from the module root:
```console
my-project$ gocheck
ok: tidy fmt lint test (9.2s, 827 tests, 1 skipped)
```

Options:\
`-mode`: Pipeline mode: `local` (default) or `ci`.\
`-max-lines`: Maximum diagnostic lines shown on failure. Default: 40; `0` prints stage and log paths only.\
`-log-dir`: Parent directory for run logs. Defaults to the system temporary directory.
