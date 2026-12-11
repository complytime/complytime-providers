# Proposal

## Why

Fedora 43 reached end of life in December 2026. Packit still
requests builds, tests, and downstream updates for that release,
which can fail after infrastructure retires it.

## What Changes

- Remove Fedora 43 from every Packit job.
- Retain Fedora 44, 45, Rawhide, and CentOS Stream 9/10 wherever
  each job already supports them.
- Correct the release documentation's downstream branch list.

## Capabilities

### New Capabilities

None. This tooling-only change sets `skip_specs: true`.

### Modified Capabilities

None. Provider behavior and APIs remain unchanged.

## Impact

Only `.packit.yaml`, `docs/RELEASE_PROCESS.md`, and the CI
changelog entry change outside these planning artifacts.
CentOS Stream runtime tests remain excluded because their
required complyctl RPM is unavailable. Devcontainers, RPM
specifications, historical evidence, and other repositories
remain unchanged.
