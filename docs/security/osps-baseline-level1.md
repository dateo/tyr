---
type: Reference
title: "OpenSSF Security Baseline Level 1 self-assessment"
description: "Tyr's self-assessment against the 24 requirements of OpenSSF OSPS Baseline Level 1, catalog 2026-08-28, with the evidence for each."
tags: [security, openssf, osps-baseline]
status: stable
timestamp: "2026-11-29T10:22:37Z"
generated: {by: docs-agent/1, at: "2026-12-03T10:00:00Z"}
---

# OpenSSF Security Baseline Level 1 self-assessment

Tyr is assessed against the [OpenSSF Open Source Project Security Baseline](https://baseline.openssf.org/)
Level 1, catalog [2026-08-28](https://baseline.openssf.org/versions/2026-08-28.html):
24 requirements for "any code or non-code project with any number of
maintainers or users".

## Statement

As of 2026-11-29, Tyr meets **all 24** OpenSSF Security Baseline Level 1
requirements at `github.com/dateo/tyr` (before the move: at
`github.com/noahzmr/tyr` since 2026-11-18). The repository is public, `main` is
protected by an active ruleset, v1.0.1 ships with a license (MPL-2.0; Apache-2.0 from the next release on), private
vulnerability reporting and push protection are on, and `SECURITY.md`,
`CONTRIBUTING.md` and the bug report template are in place.

The build pipeline is in good shape: CI runs on `push` to `main` and on
`pull_request` (not `pull_request_target`), with read-only permissions and no
secrets, and passes untrusted pull request text through environment variables
instead of into the script.

## Move to dateo (2026-11-28)

Tyr moves to the dateo organisation: `github.com/dateo/tyr`. Everything the
repository itself holds already points there (module path, documentation,
`SECURITY.md`, `CONTRIBUTING.md`, the issue template links,
`security-insights.yml`, the release configuration). What lives in GitHub's
settings is checked again after the transfer, because some of it belongs to
the account or the organisation rather than the repository:

| After the transfer | Controls | How |
|---|---|---|
| Organisation `dateo` requires two-factor authentication | AC-01.01 | *Organisation settings › Authentication security*; `scripts/github-settings.sh` prints it |
| Organisation base permission is *No permission* or *Read*; members with write access are named by hand | AC-02.01 | *Organisation settings › Member privileges*; the script prints it |
| Ruleset *protect main* is still active on `dateo/tyr` | AC-03.01, AC-03.02 | `scripts/github-settings.sh` creates or updates it from `.github/rulesets/main.json` |
| Private vulnerability reporting, secret scanning, push protection | VM-02.01, BR-07.01 | the same script enables them |
| The repository is public and Issues are on | QA-01.01, QA-01.02, GV-02.01 | the transfer keeps visibility; the script turns Issues on |
| The scanner passes again | all | run `pvtr` against `dateo/tyr`, record it under "Scanner run" |

Checked on 2026-11-28 through GitHub's public API: the repository is public,
the ruleset and private vulnerability reporting moved with it, and the old URL
redirects. AC-03.01, AC-03.02, QA-01.01 and VM-02.01 are **Met** again. The
organisation settings (AC-01.01, AC-02.01) and secret scanning (BR-07.01) are
not visible without an owner's token; the owner checked them on 2026-11-29
(two-factor authentication required in `dateo`, base permission *No
permission* or *Read*, secret scanning and push protection on for
`dateo/tyr`), so all three are **Met** again. The repository has two
collaborators, both owners. On 2026-11-29 `scripts/github-settings.sh` ran
against `dateo/tyr` (About section, ruleset, private vulnerability reporting,
secret scanning) and printed the organisation settings: two-factor
authentication required, default permission *read*. The scanner then gave the
same result as before the move (see "Scanner run").
GitHub redirects `github.com/noahzmr/tyr`, so old links and clones keep
working, but the official URL is `github.com/dateo/tyr` from now on.

## Scanner run

2026-11-29, against `dateo/tyr` after the move: same versions, catalog and
applicability as below, with an owner's classic token. **23 Passed**, AC-03.01
Failed (the scanner limit explained below), BR-01.02 not run (retired). The
scanner found the ruleset's deletion protection (AC-03.02), the organisation's
two-factor requirement and base permission (AC-01.01, AC-02.01), secret
scanning with push protection (BR-07.01) and the public repository (QA-01.01).
The per-control table below is unchanged by the run.

2026-11-18, against `main`: **pvtr v0.24.1** with **pvtr-github-repo-scanner
v0.33.2**, catalog `osps-baseline` (2026-08), applicability `maturity-1`,
with the owner's fine-grained token. Run twice: before and after
`security-insights.yml` was merged.

| Result | First run (16:41 UTC) | Second run (16:48 UTC) |
|---|---|---|
| Passed | 21 | **23** |
| Failed | AC-03.01, DO-01.01 | AC-03.01 |
| Not applicable | QA-04.01 | - |
| Not run | BR-01.02 (retired, only listed) | BR-01.02 |

Passed in the second run: AC-01.01, AC-02.01, AC-03.02, BR-01.01, BR-01.03,
BR-03.01, BR-03.02, BR-07.01, DO-01.01, DO-02.01, GV-02.01, GV-03.01,
LE-02.01, LE-02.02, LE-03.01, LE-03.02, QA-01.01, QA-01.02, QA-02.01,
QA-04.01, QA-05.01, QA-05.02, VM-02.01.

- **DO-01.01** failed in the first run because the scanner reads the user
  guide from a Security Insights file, which did not exist yet; with
  `security-insights.yml` declaring the quick start (README) and the
  detailed guide (`docs/README.md`) it passes. QA-04.01 now passes too: the
  file lists Tyr's single repository.
- **AC-03.01** is a limit of the scanner, not of the protection: it counts
  a ruleset as protecting the default branch only when it has *Restrict
  updates* or requires at least one approving review
  (`BranchProtectionRestrictsPushes` in the scanner). The ruleset *protect
  main* requires a pull request (with no approval, since a sole maintainer
  cannot approve their own pull request), which blocks every direct push -
  the requirement's "an enforcement mechanism MUST prevent the change". The
  scanner itself rates this result at medium confidence. Making it pass
  would take a bypass (one approval with the owner exempt, or *Restrict
  updates* with an admin bypass for pull requests), which weakens the
  protection; the ruleset stays as it is.

## Per-control status

Status: **Met**, **Gap** (open), **Verify** (a setting in GitHub that cannot be
read from outside; check it and record the date).

| Control | Requirement (short) | Status | Evidence / what is missing |
|---|---|---|---|
| OSPS-AC-01.01 | MFA for sensitive actions on the repository | Met | Before the move: two-factor authentication on the owner's account (confirmed 2026-11-18). In `dateo`: the organisation requires two-factor authentication for all members (confirmed by the owner, 2026-11-29) (*Organisation settings › Authentication security*); `scripts/github-settings.sh` prints the setting |
| OSPS-AC-02.01 | New collaborators get manually assigned, least privileges | Met | In `dateo`: base permission *No permission* or *Read* (confirmed by the owner, 2026-11-29; `dateo/tyr` has two collaborators, both owners), and write access granted per person or team by an owner (*Organisation settings › Member privileges*; the script prints the base permission). Contributions come as pull requests from forks and need no access |
| OSPS-AC-03.01 | Direct commits to the primary branch are prevented | Met | Ruleset *protect main* (target: the default branch, empty bypass list): pull request required, status check `test` must pass; confirmed active on `dateo/tyr` on 2026-11-28 (rules: deletion, non_fast_forward, pull_request, required check `test`); its definition is in `.github/rulesets/main.json` and `scripts/github-settings.sh` applies it to `dateo/tyr`. Releases go through a pull request too (`make release-prepare`, then `make publish` pushes only the tag) |
| OSPS-AC-03.02 | Deleting the primary branch needs explicit confirmation | Met | The same ruleset restricts deletions and blocks force pushes of `main` (confirmed on `dateo/tyr`, 2026-11-28) |
| OSPS-BR-01.01 | CI sanitises untrusted metadata | Met | `.github/workflows/ci.yml`: triggers `push` (main) and `pull_request`; the pull request title and body reach the script only as environment variables (`PR_TITLE`, `PR_BODY`), never as `${{ }}` inside `run:` |
| OSPS-BR-01.03 | CI on untrusted code has no privileged credentials | Met | `pull_request` (not `pull_request_target`): fork pull requests get no secrets; `permissions: contents: read`; the workflow uses no secrets. Releases are built locally (`make publish`), not in CI |
| OSPS-BR-03.01 | Official project channels use encryption | Met | The only official channel is `https://github.com/dateo/tyr` (the old `https://github.com/noahzmr/tyr` redirects) (issues, releases); every project link in the documentation is `https` |
| OSPS-BR-03.02 | Distribution channels are authenticated against tampering | Met | GitHub Releases over HTTPS with `SHA256SUMS`; the README's install steps download over `https` and check the sums (becomes reachable once the repository is public) |
| OSPS-BR-07.01 | No unencrypted secrets stored in version control | Met | GitHub secret scanning with push protection is on for `dateo/tyr` (confirmed by the owner, 2026-11-29; before the move 2026-11-18; `scripts/github-settings.sh` keeps it on): a push with a recognised secret is rejected. Also gitleaks in the pre-commit hook (staged changes) and in CI (the whole history; no findings), `.gitignore` for `iso/netbox.json`, `iso/webhooks.json`, `iso/ca/` and exports, and credentials never written into snapshots |
| OSPS-DO-01.01 | User guides for all basic functionality (after a release) | Met | `README.md` (install, quick start, requirements) and `docs/` (`usage.md`: build, remote hosts, CLI reference, exit codes, environment, keys; TUI, health checks, stress tests, acceptance and ISO, reports, NetBox, webhooks, tools) |
| OSPS-DO-02.01 | A guide for reporting defects (after a release) | Met | `CONTRIBUTING.md` ("Reporting a bug") and the bug report template `.github/ISSUE_TEMPLATE/bug_report.yml` (version, system, command, what happened, `tyr report --format json`); the README's "Report an issue" opens it |
| OSPS-GV-02.01 | Public mechanism for discussing changes and problems | Met | Public GitHub Issues with a bug report template, and pull requests |
| OSPS-GV-03.01 | Documented contribution process (or "not accepted") | Met | `CONTRIBUTING.md`: issues first for larger changes, fork and pull request against `main`, hooks, tests and documentation, commit messages, maintainer review, Apache-2.0 for contributions |
| OSPS-LE-02.01 | Source code license is OSI / FSF approved | Met | Apache License 2.0 (OSI-approved) since 2026-12-03, before that Mozilla Public License 2.0 (also OSI-approved); copyright and libraries in `NOTICE`, third-party names in `TRADEMARKS.md` |
| OSPS-LE-02.02 | Released assets' license is OSI / FSF approved | Met | Releases after v1.0.1 are Apache-2.0; v1.0.1 stays MPL-2.0 (both OSI-approved; v1.0.0 was published before the license) |
| OSPS-LE-03.01 | License in `LICENSE` / `COPYING` / `LICENSES/` | Met | `LICENSE` (plain Apache-2.0 text, recognised by license scanners) |
| OSPS-LE-03.02 | License included with the released assets | Met | `LICENSE` and `NOTICE` are in every archive, checked in `tyr_1.0.1_linux_arm64.tar.gz`; `TRADEMARKS.md` joins them from the next release |
| OSPS-QA-01.01 | Repository publicly readable at a static URL | Met | <https://github.com/dateo/tyr>, public (confirmed 2026-11-28; public at <https://github.com/noahzmr/tyr> since 2026-11-18, and GitHub redirects the old URL with a 301); GitHub recognised the license as MPL-2.0; after the relicensing it should show Apache-2.0 |
| OSPS-QA-01.02 | Public record of every change: what, who, when | Met | The public Git history records author and date of every commit; changes reach `main` as pull requests |
| OSPS-QA-02.01 | Dependency list for direct language dependencies | Met | `go.mod` / `go.sum` (Go modules); release tooling is pinned by version in `scripts/release.sh` and the `Makefile` |
| OSPS-QA-04.01 | Multi-repository projects list their codebases | Met | Tyr is a single repository; the README's "Codebases" section says so and names what comes from other projects |
| OSPS-QA-05.01 | No generated executable artifacts in version control | Met | The committed `tyr-linux-amd64` is removed (2026-11-18) and `/tyr-linux-*` ignored; `scripts/check-binaries.sh` fails on executables and packaged binaries in the pre-commit hook and in CI. The old file remains in the Git history |
| OSPS-QA-05.02 | No unreviewable binary artifacts in version control | Met | Apart from the binary above, the only non-text files are about 120 tiny sysfs fixture files (`uevent`, `vpd`, `cmdline`, about 1 KB in all), generated from source by `tools/genfixture`, and the documentation's screenshots and diagrams (`docs/images/`) |
| OSPS-VM-02.01 | Security contacts in the documentation | Met | `SECURITY.md`: the maintainer as security contact, reporting through a private GitHub security advisory, what to include, supported versions, scope. Private vulnerability reporting is enabled on `dateo/tyr` (confirmed 2026-11-28; `scripts/github-settings.sh` keeps it on), so the advisory form is open to reporters; no email address is needed - the Baseline accepts the forge's own reporting tool |

## Plan to reach Level 1

In this order; each step names the requirements it closes.

1. ~~Choose and add a license~~ (LE-02.01, LE-03.01): done 2026-11-18,
   MPL-2.0 with `NOTICE` and `COPYRIGHT_HEADER.txt`; relicensed under
   Apache-2.0 on 2026-12-03 (releases up to v1.0.1 stay MPL-2.0).
2. ~~Ship the license with the releases~~ (done: v1.0.1, 2026-11-18) (LE-02.02, LE-03.02): `LICENSE`
   and `NOTICE` are in `archives.files`; publish the next release (v1.0.1
   or later). v1.0.0 stays as published, without a license; its CHANGELOG
   entry says so.
3. ~~Remove the committed binary~~ (QA-05.01): done 2026-11-18, with a
   check in the hook and CI. The file stays in the history; removing it
   from there means rewriting history and force-pushing, which is optional.
4. ~~Add the project documents~~ (VM-02.01, GV-03.01, DO-02.01): done
   2026-11-18 - `SECURITY.md` (private GitHub security advisories),
   `CONTRIBUTING.md`, the bug report template.
5. ~~Make the repository public~~ (done 2026-11-18) (QA-01.01, QA-01.02, GV-02.01) with Issues
   on. Before that: review the history for anything not meant to be public
   (hosts, addresses, customer names in fixtures or documentation examples,
   tokens) - the history becomes public with it.
6. ~~Turn on GitHub's protections~~ (done 2026-11-18) (BR-07.01, VM-02.01): *Settings → Advanced
   Security*: private vulnerability reporting, secret scanning, push
   protection, Dependabot alerts.
7. ~~Protect `main`~~ (done 2026-11-18, ruleset *protect main*) (AC-03.01, AC-03.02): *Settings → Rules → Rulesets →
   New branch ruleset*, target the default branch, enforcement *Active*, no
   bypass: *Restrict deletions*, *Block force pushes*, *Require a pull request
   before merging*, *Require status checks to pass* (the `test` job). The
   release flow already works with it (`make release-prepare`, then `make
   publish` after the merge; DEVELOPER.md "Releasing").
8. ~~Confirm the account settings~~ (AC-01.01, AC-02.01): two-factor
   authentication and the collaborator list confirmed by the owner,
   2026-11-18. Review the collaborators again when someone is added.
9. ~~Check and record~~ (done 2026-11-18, see "Scanner run"): run the OSPS Baseline scanner (`pvtr` with the
   `osps-baseline` catalog, as other projects do) against `main`, update the
   statement and this table, and optionally publish a machine-readable
   `security-insights.yml` that points to this document.
10. ~~**After the move to dateo**: transfer the repository, check the
   settings, turn every **Verify** back into **Met**, run
   `scripts/github-settings.sh` and rerun the scanner against `dateo/tyr`~~
   (done 2026-11-29, see "Scanner run").

Worth doing while at it, though not Level 1: pin the GitHub Actions in
`ci.yml` to commit SHAs instead of `@v4` / `@v5`, and sign release tags or
artifacts.

## Keeping this current

Update this document when the repository settings, the branch protection,
the release process or a workflow change, and after each scanner run, with
the date.
