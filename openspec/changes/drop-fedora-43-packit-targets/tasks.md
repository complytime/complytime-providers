# Tasks

## 1. Retire Fedora 43

- [x] 1.1 Remove Fedora 43 from all five Packit jobs; verify
  parsed YAML equals the baseline minus those entries and run
  `yamllint .packit.yaml` and `packit validate --offline`.
- [x] 1.2 Update the release branch list and CI changelog entry;
  verify current branches match `.packit.yaml`, and assess README
  and AGENTS impact without changing historical references.

## 2. Integration Validation

- [x] 2.1 Run `make build` and `make test` as required by local CI;
  record results and any unavailable external prerequisites.
- [ ] 2.2 Validate this change with `openspec validate`, inspect
  `git diff --check`, and obtain review-council approval before PR
  submission.

## Workflow follow-up

- Confirm retained Packit/Testing Farm jobs run on the PR.

## Validation Results

- `yamllint .packit.yaml`: passed.
- `packit validate --offline`: passed.
- Parsed-YAML comparison against `upstream/main`: passed; all five
  jobs differ only by Fedora 43 removal. Explicit assertions
  verified retained Fedora/CentOS targets, downstream branch
  lists, unchanged EPEL repositories, and matching release docs.
  The unchanged baseline fails the expected-result comparison.
- `make build` and `make test`: passed.
- README and AGENTS: no structural or usage changes needed.
- Review council is blocked: this session does not expose
  `plan_review_dispatch`, `dispatch_review_runs`, or
  `consolidate_dispatch`. Enable the review-dispatch tools and run
  `/uf.review-council code` before creating the PR. No substitute
  review or gate waiver has been used.
