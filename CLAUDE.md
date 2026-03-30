# crostini-cd-rip

### evtctl — project task management

```
evtctl task <description>            # publish a task event
evtctl task --to <project> <desc>    # task for another project
evtctl inbox <app> <message>         # send inbox message
evtctl done <id>[,<id>...] [evidence] # publish a task-done event
evtctl open                          # list open tasks
evtctl audit                         # full task reconciliation
evtctl claim <id> <name>             # claim a task
evtctl claims                        # list active claims
```

Stream name automatically derived from project directory: `tasks.crostini-cd-rip`.

CD ripping and encoding tools for ChromeOS/Crostini.

## Development Environment

```bash
nix-shell  # Provides Go, libusb, lame
```

## Build & Test

```bash
go build ./...
go test ./...
go test -bench=. -benchmem ./internal/...  # Run on each build, update Benchmarks section
```

**Process expectation:** Run benchmarks before merging and update the "Latest" section below if results change significantly. Compare against Baseline to catch regressions.

## Go Development Practices

**Code Style:**
- Functional first: pure functions, immutability, composition
- Value semantics: pass/return by value, value receivers
- Imperative exception: when clearly more readable

**Testing (Two Phases):**
| Phase | Focus | Action |
|-------|-------|--------|
| TDD | Development | Write tests first |
| Pre-PR | Khorikov | Delete trivial, keep domain, replace controllers |

**Mocks:** Only at external boundaries. Internal mocks = design smell.

**Documentation First:** Write `docs/use-cases.md` and `docs/design.md` BEFORE implementation. Update after implementation to reflect actual results.

## Benchmarks

**Latest (2026-01-10):**
```
BenchmarkMatchDiscByTrackCount_SingleDisc-8   1000000000    0.42 ns/op     0 B/op    0 allocs/op
BenchmarkMatchDiscByTrackCount_MultiDisc-8      60202762   18.98 ns/op     8 B/op    1 allocs/op
BenchmarkSanitize-8                               44455   23668 ns/op   84714 B/op  179 allocs/op
BenchmarkSanitize_WorstCase-8                    136000    9381 ns/op   15605 B/op   40 allocs/op
BenchmarkParseJSON-8                             129580    9304 ns/op    1688 B/op   24 allocs/op
BenchmarkToRelease-8                            9319033     124 ns/op     336 B/op    2 allocs/op
BenchmarkValidate-8                           404547595    2.95 ns/op       0 B/op    0 allocs/op
```

**Baseline (2026-01-10):**
```
BenchmarkMatchDiscByTrackCount_SingleDisc-8   1000000000    0.42 ns/op     0 B/op    0 allocs/op
BenchmarkMatchDiscByTrackCount_MultiDisc-8      60202762   18.98 ns/op     8 B/op    1 allocs/op
BenchmarkSanitize-8                               44455   23668 ns/op   84714 B/op  179 allocs/op
BenchmarkSanitize_WorstCase-8                    136000    9381 ns/op   15605 B/op   40 allocs/op
BenchmarkParseJSON-8                             129580    9304 ns/op    1688 B/op   24 allocs/op
BenchmarkToRelease-8                            9319033     124 ns/op     336 B/op    2 allocs/op
BenchmarkValidate-8                           404547595    2.95 ns/op       0 B/op    0 allocs/op
```

**Notes:**
- `MatchDiscByTrackCount_MultiDisc` has 1 alloc for the `matches` slice. Acceptable for non-hot-path code.
- `Sanitize` allocations are from regex replacements. Could optimize if needed.

## CD Encoding Workflow

When MusicBrainz lookup fails:
1. User provides Discogs page (markdown or HTML download)
2. Extract metadata to JSON per docs/metadata-format.md
3. Save to /tmp/metadata.json
4. Run: `cd-encode --metadata /tmp/metadata.json /tmp/cd-rip`

See docs/metadata-format.md for JSON schema and extraction instructions.

## Multi-Disc Albums

The encoder auto-detects disc number by matching ripped track count against MusicBrainz per-disc info:
- Single-disc release → disc 1
- Multi-disc → match track count to specific disc
- Ambiguous → warning, use `--disc N` to override

Example: `cd-encode --disc 2 /tmp/cd-rip`
