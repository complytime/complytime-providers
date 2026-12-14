# Tasks

## 1. Implement idempotent embedded-spec materialization

- [x] 1.1 In `cmd/ampel-provider/scan/scan.go`, add a per-file byte comparison inside `WriteSpecFiles`: read the existing target, `bytes.Equal` it against the embedded content, and skip `os.WriteFile` when equal; write when the target is missing, different, or unreadable. Keep `os.MkdirAll(..., 0750)` for directories and `os.WriteFile(..., 0600)` for files, and wrap mkdir, embedded-read, and write errors (a target read error falls through to the write). Verify: `go test ./cmd/ampel-provider/scan/... -run TestWriteSpecFiles` passes.
- [x] 1.2 Extend `cmd/ampel-provider/scan/scan_test.go` with cases for: matching content is not rewritten (content and mtime unchanged), a modified file is restored to embedded bytes, a deleted file is recreated, an unreadable file is rewritten with the embedded bytes, a size-mismatched file (grown or shrunk) is restored to embedded bytes, and file/directory permission modes are preserved. Verify: `go test -race -count=1 ./cmd/ampel-provider/scan/...` passes.
- [x] 1.3 Add a test that calls `WriteSpecFiles` against two distinct destination directories in one process and asserts both contain the correct specs, guarding against any process-global skip. Verify: same command, new test passes.
- [x] 1.4 Add an error/retry test where a write fails (for example, a directory occupies a spec file path or a regular file occupies a spec directory path), assert the error is returned, then fix the condition and assert the next call writes successfully. Verify: same command, new test passes.
- [x] 1.5 Add a `CHANGELOG.md` entry under `Unreleased` → `Fixed` describing the Ampel spec-write guard, and confirm `README.md` and the man page need no update because the change is not user-facing. Verify: entry present; `git diff --stat` shows only intended files.

## 2. Regression and quality checks

- [x] 2.1 Run `go test -race -count=1 ./cmd/ampel-provider/...` and confirm all packages pass.
- [x] 2.2 Run `gofmt -l` on the changed Go files (expect no output) and `make lint`; resolve any findings.
- [x] 2.3 Confirm `git diff` is limited to `cmd/ampel-provider/scan/scan.go`, `cmd/ampel-provider/scan/scan_test.go`, `CHANGELOG.md`, and this change's artifacts, with no signature or `server.go` changes.
