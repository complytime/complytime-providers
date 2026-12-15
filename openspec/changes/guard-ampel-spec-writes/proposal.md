# Proposal

## Why

`scan.WriteSpecFiles` rewrites every embedded Ampel spec file on every Scan even when the on-disk bytes already match, producing avoidable write I/O and changing file mtimes for unchanged content. Issue #203 proposes guarding the rewrite; the provider's per-request workspace lifecycle makes the issue's favored package-level `sync.Once` unsafe.

## What Changes

- Compare each embedded spec file's bytes with the existing target before writing.
- Skip files whose on-disk content already matches; write when the target is missing, unreadable, or different.
- Keep the decision local to each call: no package-level `sync.Once`, no global cache, no signature change.
- Let a target read error fall through to the write so unreadable files' content is rewritten; propagate mkdir, embedded-read, and write errors so a failed Scan fails visibly and can be retried.
- Preserve the existing output layout; the `0600` (file) and `0750` (directory) modes apply when the provider newly creates files/directories, and existing files keep their permission bits on rewrite.

## Capabilities

### New Capabilities

- `ampel-spec-materialization`: behavior contract for materializing the Ampel provider's embedded policy specs into a workspace, including idempotent writes, drift repair, per-workspace independence, and error propagation.

### Modified Capabilities

None.

## Impact

- `cmd/ampel-provider/scan/scan.go` (`WriteSpecFiles`)
- `cmd/ampel-provider/scan/scan_test.go` (new coverage)
- `CHANGELOG.md` (Unreleased → Fixed)
- No API, CLI, dependency, or `cmd/ampel-provider/server/server.go` caller changes.
