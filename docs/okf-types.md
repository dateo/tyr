---
type: Reference
title: "Concept types"
description: "The OKF type values this bundle uses and what each is for; the docs check accepts no other."
tags: [docs, okf, conventions]
status: stable
timestamp: "2026-12-03T10:00:00Z"
generated: {by: docs-agent/1, at: "2026-12-03T10:00:00Z"}
sources:
  - tools/docscheck/main.go
---

# Concept types

Every page of this bundle (one Markdown file with YAML frontmatter,
[Open Knowledge Format v0.2](https://github.com/GoogleCloudPlatform/knowledge-catalog/blob/main/okf/SPEC.md))
has a `type` from this table. `make docs-check` fails on any other.

| `type` | Purpose | Example |
| --- | --- | --- |
| `Concept` | How a part of Tyr works and why: its parts, flows and rules | [Architecture](architecture.md), [Stress tests](stress-tests.md) |
| `Howto` | The steps of one task, start to finish | none yet |
| `Reference` | Material to look things up in: commands, keys, modules, settings, assessments | [Using Tyr](usage.md), [The TUI](tui.md) |
| `Design` | A design proposal or brief, kept for its reasoning | [Design proposal](DESIGN.md) |

# What does every page carry?

- **Frontmatter.** `type`, `title`, a one-sentence `description`, `tags`,
  `status` (`draft`, `stable` or `deprecated`), `timestamp` (the last change
  of the content, UTC) and `generated` (`by`, `at`). OKF requires only
  `type`; this bundle requires more.
- **Who wrote it.** `generated.by` names the role, not the model:
  `docs-agent/<n>` for pages an agent wrote, `human:<id>` for pages a
  person wrote.
- **Sources.** A page derived from code lists the files or packages in
  `sources` and ends with `# Citations`, one numbered line per source.
- **Indexes.** `index.md` in every folder lists its pages and subfolders;
  only the root `index.md` has frontmatter (`okf_version`). Every page is
  listed by an index.
- **Log.** [log.md](log.md) records changes under `## YYYY-MM-DD` headings,
  newest first.
- **Diagrams** are Mermaid code blocks.
- **Links are relative** and point at files that exist.

# Citations

1. `tools/docscheck/main.go`: the rules `make docs-check` enforces.
