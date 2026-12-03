---
okf_version: "0.2"
---

# Tyr documentation

Documentation of Tyr, the hardware inventory, health-check and stress-test
tool for Linux servers and workstations by dateo: how it is built, what it
checks and tests, its reports and integrations, and its terminal UI. It goes
deeper than the top-level [README](../README.md) (user-facing) and
[DEVELOPER.md](../DEVELOPER.md) (contributor-facing). Start with
[Using Tyr](usage.md) or the [architecture](architecture.md).

* [Using Tyr](usage.md) - The reference behind the README: building and installing Tyr, running it on remote hosts and Kubernetes nodes, every command and flag, exit codes, environment variables, keys and terms.
* [Architecture](architecture.md) - How Tyr is built: one Go binary whose sources and collectors fill a single snapshot that the TUI, the CLI, the stress engine, the acceptance test and the reports read.
* [Health checks](health-checks.md) - Every health-check module of Tyr: its data sources, the checks it runs, the limits it applies and the findings it reports.
* [Stress tests](stress-tests.md) - How a Tyr stress test runs from plan to verdict: the lifecycle, the engines, the guard that stops a run, the verdicts, the network peer and the torture test.
* [Acceptance test and the Tyr ISO](acceptance.md) - The acceptance test `tyr accept` with its profiles, limits files and single verdict, and how to build and boot the Tyr ISO that runs it.
* [NetBox](netbox.md) - What Tyr writes to NetBox (device, interfaces, inventory items, tags and journal entries), its settings, tag rules and facts, and how the ISO uses it.
* [Webhooks](webhooks.md) - The webhook notifications that Tyr's tests send: events, formats, settings, environment variables and their use on the ISO.
* [Reports and history](reports.md) - Tyr's Markdown and JSON reports for hosts, stress runs and history, their Mermaid charts, and how to view, save and copy them.
* [The TUI](tui.md) - Every tab, view and key of Tyr's terminal UI, with its layouts and themes.
* [External tools](tools.md) - The external tools Tyr can use, what it reads by itself instead, what to install from the distribution or the vendor, and their official documentation.
* [Brand](brand.md) - The tyr mark Load t by dateo: its files, colours, sizes and terminal banners.
* [Design proposal](DESIGN.md) - The original design proposal for Tyr, kept for its reasoning: package structure, shared data model, JSON schema and the stress-test interface.
* [Design](design/) - The brief for the TUI redesign and the screens before it.
* [Security](security/) - Tyr's OpenSSF OSPS Baseline Level 1 self-assessment.
* [Concept types](okf-types.md) - The OKF type values this bundle uses and what each is for; the docs check accepts no other.
* [Change log](log.md) - What changed in this documentation, newest first.

## Diagram sources

The overview pictures in the [README](../README.md) are
[archify](https://github.com/tt-a1i/archify) diagrams; the pages show the same
content as Mermaid. Their sources and interactive pages are in
[diagrams/](diagrams/): [architecture](diagrams/architecture.architecture.json),
[stress lifecycle](diagrams/stress-lifecycle.lifecycle.json) and
[reports](diagrams/reports.dataflow.json). Re-render with `make diagrams`, see
[DEVELOPER.md](../DEVELOPER.md#6-diagrams).
