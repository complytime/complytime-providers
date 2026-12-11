# Design

## Context

See `proposal.md` for motivation. The five Packit jobs explicitly
list Fedora versions. Copr builds additionally target CentOS
Stream 9/10 with EPEL repositories; runtime tests are Fedora-only.

## Goals / Non-Goals

**Goals:** Remove only retired Fedora 43 targets and align the
current release documentation.

**Non-Goals:** Change test commands, required checks, job triggers,
repositories, architecture coverage, or provider runtime behavior.

## Decisions

Keep explicit version lists instead of introducing Packit aliases:
this preserves the existing coverage policy and limits the diff.
Remove `fedora-43-x86_64` from build/test targets and `f43` from
all downstream job branch lists. Leave all other job values intact.

Update `docs/RELEASE_PROCESS.md` to Rawhide, f45, and f44, and
record the maintenance change in `CHANGELOG.md`. No README or
AGENTS update is needed: runtime usage and project structure stay
unchanged. Historical Fedora 43 references remain accurate.

## Risks / Trade-offs

- Explicit versions need future maintenance; automatic alias
  adoption would change policy and is outside this PR.
- Local configuration checks cannot certify remote builds.
  Require the retained Packit jobs to run on the PR.

## Validation

Run `yamllint .packit.yaml` and `packit validate --offline`.
Compare parsed YAML against `upstream/main`: deleting only Fedora
43 entries MUST produce the edited configuration exactly. Verify
the release branch documentation matches the retained branches.
Run `make build` and `make test` for local CI parity and the
required review council before PR submission.

## Migration Plan

Merge the PR to stop scheduling Fedora 43 jobs. No data migration
is needed; reverting this PR restores the former configuration.
