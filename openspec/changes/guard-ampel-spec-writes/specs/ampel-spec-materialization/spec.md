# Spec Delta

## Purpose

Defines how the Ampel provider materializes its embedded policy spec files into a workspace, so repeated scans avoid rewriting unchanged content while still repairing missing or drifted files.

## ADDED Requirements

### Requirement: Idempotent embedded-spec materialization

On every Scan, the provider SHALL ensure each embedded spec file exists under the destination spec directory with content identical to the embedded bytes. The provider SHALL NOT rewrite a file whose on-disk bytes already equal the embedded content.

#### Scenario: Matching content is not rewritten

- **WHEN** `WriteSpecFiles` runs against a destination whose files already match the embedded bytes
- **THEN** the provider leaves those files untouched, preserving their content and modification time

#### Scenario: Fresh workspace is initialized

- **WHEN** `WriteSpecFiles` runs against a destination that does not contain the spec files
- **THEN** the provider creates the directory structure and writes every embedded spec file

### Requirement: Drift and deletion repair

When a target spec file is missing, unreadable, or contains bytes different from the embedded content, the provider SHALL write the embedded content so the on-disk file matches the embedded bytes.

#### Scenario: Missing file is recreated

- **WHEN** a previously materialized spec file has been deleted
- **THEN** the next `WriteSpecFiles` call recreates it with the embedded content

#### Scenario: Modified file is restored

- **WHEN** a previously materialized spec file has been modified on disk
- **THEN** the next `WriteSpecFiles` call overwrites it with the embedded content

#### Scenario: Unreadable file is rewritten

- **WHEN** a previously materialized spec file exists but the provider cannot read its current content
- **THEN** the next `WriteSpecFiles` call rewrites the file with the embedded content

### Requirement: Per-workspace independence

The decision to skip or write SHALL be evaluated against the destination directory supplied to the current call. The provider MUST NOT use process-global state that could cause a later workspace to skip materialization.

#### Scenario: Two workspaces in one process

- **WHEN** `WriteSpecFiles` is called with a second, different destination directory after a first call
- **THEN** the provider materializes the correct specs into the second destination independently

### Requirement: Error propagation and retry

The provider SHALL return an error when it cannot create a directory or write a spec file. A failed call MUST NOT latch a success state; a subsequent call SHALL retry the operation.

#### Scenario: Write failure surfaces and retry succeeds

- **WHEN** a spec file write or spec directory creation fails (for example, a directory occupies a spec file path, or a regular file occupies a spec directory path)
- **THEN** the call returns an error, and after the blocker is removed the next call writes the spec successfully

### Requirement: Output contract preservation

The provider SHALL preserve the existing output contract: the embedded `specs/` tree is mirrored under the destination directory, directories are created using the provider's existing `0750` mode, and files are created using the provider's existing `0600` mode. The `0750` and `0600` modes apply only when the provider newly creates a directory or file; a rewritten file that already existed keeps its existing permission bits rather than being reset to `0600`.

#### Scenario: Layout and modes preserved

- **WHEN** `WriteSpecFiles` materializes the specs into a fresh destination
- **THEN** the mirrored paths exist with embedded content, and the files and directories use the provider's existing permission modes

#### Scenario: Drift rewrite retains the existing file mode

- **WHEN** `WriteSpecFiles` rewrites an existing spec file whose permission mode is not `0600` (for example `0640`) because its on-disk bytes differ from the embedded content
- **THEN** the file's content is replaced with the embedded bytes, and its existing permission bits are retained rather than reset to `0600`
