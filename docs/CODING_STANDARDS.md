# Muse — Coding Standards (Go & TypeScript)

## 1. General Practices

### Readability
- Prefer early returns (guard clauses) over nested `if`/`else`.
- Keep functions focused on one responsibility (~40–60 lines max unless a linear switch/pipeline).
- Prefer explicit, boring code over clever one-liners.
- Comments explain **unclear code** (non-obvious invariants, edge cases, tradeoffs). Never over-explain clear, self-documenting code.
- **Pre-commit linting:** Linting and auto-fixes run automatically via pre-commit hooks before every commit (`make setup-hooks`).

### Variable Naming (Scope-Proportional)
- **Narrow scope** (loop index, receiver, 3–10 line block): short (`i`, `r`, `w`, `tx`, `ev`, `ctx`, `err`).
- **Function scope:** clear, concise noun (`track`, `sessionKey`, `cooldown`).
- **Wide/exported scope or complex concepts:** descriptive and unambiguous (`ActiveStreamModelID`, `MaxUploadBytes`, `PlaybackTelemetryEvent`).
- Avoid package stuttering (`streamcount.Engine`, not `streamcount.StreamCountEngine`).

### Public vs. Private (Encapsulation)
- Default everything to **private/unexported**. Export only what external callers actually need.
- Expose behavior via narrow interfaces or methods; do not expose mutable internal state or raw DB pools across layers.

---

## 2. Testing & Coverage

- **Table-driven tests** are the default for unit tests:
  - Go: `tests := []struct{ name string; ... }{...}` with `t.Run(tc.name, ...)`.
  - TypeScript: Vitest `it.each([...])`.
- **Coverage target:** ≥ 80% on core domain logic (`streamcount`, `auth`, `mixtape`, upload validation, workers). Do not write trivial tests just to inflate coverage.
- **SQL & repos:** Test against real PostgreSQL (container/test DB), not mocked SQL drivers.
- **Bug fixes:** Every bug fix requires a regression test.
- **Test isolation:** No shared mutable state between tests; tests must pass with `go test -race ./...`.

---

## 3. Go Standards

### Declarations (`const`, `var`, `:=`)
- `const`: compile-time literals, typed enums, and limits (`const maxTrackBytes = 100 << 20`).
- `:=`: default for initialized local variables inside functions.
- `var`: zero-value declarations (`var errs []error`), explicit type clarity, or rare package-level singletons. Avoid mutable package globals.

### Preferred Concurrency Model
- **Structured concurrency first:** Use `golang.org/x/sync/errgroup` with `context.Context` for parallel work instead of raw `go func()`.
- **Channels vs. Mutexes:**
  - Use **channels** for ownership transfer, pipelines, and lifecycle signals (shutdown, cancellation).
  - Use **`sync.Mutex` / `sync.RWMutex`** to guard shared in-memory state.
- Pass `context.Context` as the first parameter for all I/O and cancellable work.
- Every goroutine must have a clear exit path (no fire-and-forget leaks).
- Bound worker concurrency and set explicit HTTP/DB timeouts.

### Visibility & Interfaces
- Place all non-reusable app code under `internal/`.
- **Accept small interfaces, return concrete structs.** Define interfaces at the consumer, not the producer.

### Error Handling
- Never ignore errors. Wrap with context: `fmt.Errorf("load mixtape %s: %w", id, err)`.
- Use sentinel errors (`ErrNotFound`, `ErrForbidden`) checked via `errors.Is` / `errors.As`.

### Tooling
- Required clean checks: `gofmt`, `go vet ./...`, `go test -race ./...`, `golangci-lint`.

---

## 4. TypeScript Standards

### Declarations (`const`, `let`, `var`)
- `const`: default for all bindings.
- `let`: only when reassignment is required.
- `var`: **banned**.

### Preferred Concurrency / Async Model
- Use `async`/`await` (no nested `.then()` chains).
- Use `Promise.all` / `Promise.allSettled` for independent concurrent calls.
- Pass `AbortSignal` to cancellable `fetch` calls and clean up in React effect teardowns.
- No unhandled/floating promises.

### Types & Visibility
- `strict: true`; `any` is **banned** (use `unknown` + type narrowing).
- Keep helper functions, types, and sub-components file-private; export only the module's public surface.
- Prefer `interface` for object/component props and `type` for unions/aliases.
- API DTOs are generated from Go's OpenAPI spec—never hand-duplicate backend types.

### React Structure
- Keep components small; colocate state as low as possible and lift only truly shared state (e.g., `PlayerContext`, auth).
- Isolate side effects in custom hooks with explicit cleanup.

### Tooling
- Required clean checks: `tsc --noEmit`, ESLint, Prettier, Vitest.
