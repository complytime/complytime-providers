# Tasks

## 1. Retire Fedora 43

- [ ] 1.1 Remove Fedora 43 from all five Packit jobs; verify
  parsed YAML equals the baseline minus those entries and run
  `yamllint .packit.yaml` and `packit validate --offline`.
- [ ] 1.2 Update the release branch list and CI changelog entry;
  verify current branches match `.packit.yaml`, and assess README
  and AGENTS impact without changing historical references.

## 2. Integration Validation

- [ ] 2.1 Run `make build` and `make test` as required by local CI;
  record results and any unavailable external prerequisites.
- [ ] 2.2 Validate this change with `openspec validate`, inspect
  `git diff --check`, and obtain review-council approval before PR
  submission.

## Workflow follow-up

- Confirm retained Packit/Testing Farm jobs run on the PR.
