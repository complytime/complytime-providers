# Design

## Context

See `proposal.md` — Why. `WriteSpecFiles` (`cmd/ampel-provider/scan/scan.go:96-132`) walks the embedded `specs` filesystem and calls `os.WriteFile` for every file without inspecting the destination. It is invoked unconditionally at `cmd/ampel-provider/server/server.go:201` for the workspace resolved per Scan request (`server.go:174`, `:194`). `internal/evidence/workspace.go:63-79` enforces a single workspace only within one request, so consecutive Scans in one process may target different roots. The embedded payload is three YAML files totaling 1,616 bytes. Spec references resolve from the workspace root (`server.go:206`, `retention.go:50`), not from the generated specs directory.

## Goals / Non-Goals

**Goals:**

- Avoid rewriting embedded spec files whose on-disk bytes already match.
- Still repair missing, unreadable, or modified files.
- Remain correct when one process scans multiple workspaces.
- Preserve output layout, permissions, and the `WriteSpecFiles` signature.

**Non-Goals:**

- Changing spec path resolution or the caller in `server.go`.
- Removing the writer or redefining `<workspace>/.complytime/ampel/specs` as a contract.
- Adding process-global caching or a benchmark/measurement gate.
- Redesigning write atomicity for concurrent Scans.

## Decisions

- **Per-file byte comparison over `sync.Once`.** A package-level `sync.Once` would write only the first-seen workspace and then skip later workspaces; it also violates the Go convention pack's ban on mutable package state (CS-007). Per-file `os.ReadFile` + `bytes.Equal` is stateless and repairs drift.
- **Per-file comparison over directory-level guards.** "Directory exists and is non-empty" and version markers cannot detect partial writes, corruption, or stale content after an embedded update.
- **Read-then-write, with errors propagated.** Read the existing target; skip when bytes are equal; write the embedded content when the target is missing, different, or unreadable. Any mkdir, read, or write error is returned wrapped, so the Scan fails visibly and can be retried.
- **No signature change and no injected filesystem or clock.** Tests use real temporary directories; existing on-disk bytes are sufficient to exercise drift and repair. An injected FS is scope the issue does not require.
- **No atomic-rename change.** The existing `os.WriteFile` behavior and its concurrency characteristics are pre-existing; `-race` does not prove file atomicity, and no provider reader of the generated directory was found.

## Risks / Trade-offs

- **Comparison cost.** Reading three small files may cost as much as rewriting them, and the net benefit is unmeasured. → Treat any benchmark as advisory for prioritization, not a gate.
- **Concurrent Scans.** Two Scans against the same workspace can still interleave writes. → Pre-existing behavior; out of scope, and no atomicity claim is made.
- **Directory vs resolution base.** Written specs land in `<workspace>/.complytime/ampel/specs` while relative references resolve from the workspace root; explicit `.complytime/ampel/specs/...` references can still consume the output. → Keep the writer and its location; do not remove or redirect it without contract evidence.

## Migration Plan

None. The change is internal and keeps the existing on-disk contract.

## Open Questions

- Is repeated in-process Scan against one provider actually exercised, and does any external workflow rely on `.complytime/ampel/specs`? This affects prioritization and documentation only, not the approach or task breakdown.
