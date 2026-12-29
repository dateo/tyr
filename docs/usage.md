---
type: Reference
title: "Using Tyr"
description: "The reference behind the README: building and installing Tyr, running it on remote hosts and Kubernetes nodes, every command and flag, exit codes, environment variables, keys and terms."
tags: [usage, cli, install]
status: stable
timestamp: "2026-11-28T14:01:15Z"
generated: {by: docs-agent/1, at: "2026-12-03T10:00:00Z"}
sources:
  - cmd/tyr/main.go
  - Makefile
---

# Using Tyr

The reference behind the [README](../README.md): building and installing,
running Tyr on remote hosts and Kubernetes nodes, every command and flag, exit
codes, environment variables, the TUI's keys, and the terms Tyr uses.

- [Build instructions](#build-instructions)
- [Run on a remote host](#run-on-a-remote-host)
- [CLI reference](#cli-reference)
- [Keys](#keys)
- [Glossary](#glossary)

## Build instructions

### Build

```bash
CGO_ENABLED=0 go build -o tyr ./cmd/tyr
```

`CGO_ENABLED=0` makes the binary static, so it runs on any Linux of the same
architecture. A plain `go build` works too, but links against the build host's
C library.

### Run from source

```bash
go run ./cmd/tyr
```

### Install system-wide

```bash
CGO_ENABLED=0 go build -o tyr ./cmd/tyr \
  && chmod +x tyr \
  && sudo mv tyr /usr/local/bin/
```

or `make install`, which also strips the binary and stamps the version.
Verify:

```bash
which tyr             # /usr/local/bin/tyr
tyr version
```

### Uninstall

```bash
sudo rm /usr/local/bin/tyr      # or: make uninstall
```

### Cross-compile

```bash
make cross    # dist/tyr-linux-amd64, dist/tyr-linux-arm64, dist/SHA256SUMS
```

or by hand:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o tyr-linux-amd64 ./cmd/tyr
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o tyr-linux-arm64 ./cmd/tyr
```

### Tests

```bash
go test ./...     # unit tests, golden screens, fixtures
make lint         # gofmt, go vet, staticcheck
```

## Run on a remote host

```bash
# copy (ssh host uname -m: x86_64 = amd64, aarch64 = arm64)
scp dist/tyr-linux-amd64 dist/SHA256SUMS admin@host:/tmp/
ssh admin@host 'cd /tmp && sha256sum --ignore-missing -c SHA256SUMS && mv tyr-linux-amd64 tyr && chmod +x tyr'

ssh -t admin@host sudo /tmp/tyr                                  # TUI
ssh admin@host sudo /tmp/tyr report                              # text report
ssh admin@host sudo /tmp/tyr report --format json > host.json    # snapshot, keep for history
ssh admin@host sudo /tmp/tyr stress --component full --duration 10m --yes
```

Without a terminal on stdout `tyr` prints the text report, so `ssh host tyr`
and cron work unchanged.

On a **Kubernetes node** without SSH, a node debug pod reaches the host
(kubectl 1.27 or later; the pod sees the host under `/host`):

```bash
kubectl debug node/k8s-node-03 -it --profile=sysadmin --image=busybox   # prints the pod's name
kubectl cp dist/tyr-linux-amd64 node-debugger-k8s-node-03-xxxxx:/host/tmp/tyr   # second terminal
chroot /host /tmp/tyr                                                    # in the pod: TUI or report
```

Delete the pod afterwards (`kubectl delete pod node-debugger-…`).

| What | Where on the remote host | Fetch |
|---|---|---|
| Report | stdout | redirect |
| TUI export (`e`) | `tyr-snapshot-<host>-<time>.json` and `.md` in the working directory | `scp host:/tmp/tyr-snapshot-* .` |
| Stress results | `/var/lib/tyr/runs/*.json`, else `./tyr-runs/` | `scp 'host:/var/lib/tyr/runs/*.json' .` |

## CLI reference

| Command | Does |
|---|---|
| `tyr` | TUI (text report when stdout is not a terminal) |
| `tyr report` | health report: `--format text\|json\|markdown`, `--from FILE` renders a saved snapshot or stress result |
| `tyr stress` | stress test: `--component cpu\|memory\|storage\|network\|full` |
| `tyr accept` | acceptance test: health check, CPU / memory / disk load, second check, judged against limits: PASS, REMARKS, FAIL; `--profile quick\|burnin\|extended`, `--limits FILE` ([acceptance.md](acceptance.md)) |
| `tyr netbox` | write this machine to NetBox: device, ports, inventory items, tags from rules, a journal entry; `--dry-run`, `--facts`, `--test`, `--from RESULTS` ([netbox.md](netbox.md)) |
| `tyr notify` | the webhooks tests notify: list, `--test` (send a test or `--event fail` as an example), `--validate` ([webhooks.md](webhooks.md)) |
| `tyr core-test CPU` | test an offline (suspect) CPU: online only for the test, isolated, offline again after; `--restore` cleans up after a kill |
| `tyr history PATH…` | history from saved JSON: `--format markdown\|json`, `--host NAME` |
| `tyr view PATH…` | show a `.md` file, one document's report, or the history of several in a pager |
| `tyr fsck [DEV\|MOUNT]` | list filesystems, check one (`--repair` to repair): unmounts and mounts again when nothing uses it, repair asks for the device path, never from the live ISO ([health-checks.md](health-checks.md#filesystem-errors-check-and-repair)) |
| `tyr net-peer` | far end of the network test, on a second host |
| `tyr check-native` | compare Tyr's own SMBIOS, NIC and BMC readers with dmidecode, ethtool and ipmitool on this host (root); lists every difference |
| `tyr version` | version, commit, build time |

### Common flags

| Flag | Default | Meaning |
|---|---|---|
| `--crit-temp`, `--warn-temp` | 90, 75 | limits for sensors without their own; given explicitly they also replace the built-in AMD CPU limits |
| `--no-ipmi`, `--no-dmidecode`, `--no-smart`, `--no-redfish` | off | skip a source (`--no-dmidecode` skips SMBIOS altogether) |
| `--smart-interval` | 5m | reuse SMART data this long (`r` and stress snapshots always read fresh) |
| `--redfish HOST` | | BMC address for Redfish when its host interface (iLO Virtual NIC) is off; credentials from `TYR_REDFISH_USER` / `TYR_REDFISH_PASSWORD` or `/etc/tyr/redfish.conf` |
| `--nic-all` | off | include virtual interfaces (bridges, veth …; VPN tunnels are always shown) |
| `--sel-all` | off | all SEL entries, not only warnings and errors |
| `--require-encryption` | off | unencrypted filesystems, data disks and swap become warnings (also `TYR_REQUIRE_ENCRYPTION=1`, or `require_encryption` in an acceptance profile) |
| `--timeout` | 10s | per collector |
| `--fixtures DIR` | | run against a recorded host |

TUI only: `--refresh 5s`, `--mouse`, `--netbox-config FILE`, `--tags FILE`,
`--webhooks FILE`. Report: `--section cpu,memory,…`,
`--inventory`, `--core-test`, `--charts mermaid|text`. Stress: `--duration`,
`--engine`, `--cpus`, `--mem-percent` (up to 100), `--mode read|file`,
`--fft small|large|blend` (torture engine), `--target`, `--size`, `--streams`, `--reverse`, `--run-dir`, `--yes`,
`--include-suspect-cores`. Accept: `--profile`, `--limits`, `--out`,
`--peer`, `--token`, `--print-profile`, `--yes`, `--plain` (plain lines instead
of the live view on a terminal), `--netbox` / `--no-netbox`, `--webhooks FILE` /
`--no-webhook`. Stress also takes `--webhooks` / `--no-webhook`. NetBox:
`--netbox-config FILE`, `--tags FILE`, `--dry-run`, `--facts`, `--test`,
`--validate`, `--from DIR|FILE`. Core test: `--duration`, `--yes`, `--restore`.
Net peer: `--listen`, `--token`, `--idle`. Fsck: `--repair`, `--confirm DEVICE`
(repair without the prompt), `--yes` (unmount for a check without asking).

### Exit codes

| Code | Report | Stress | Accept |
|---|---|---|---|
| 0 | OK | PASS | PASS |
| 1 | WARN | WARN | REMARKS |
| 2 | CRIT | FAIL | FAIL |
| 3 | UNKNOWN or error | aborted or not run | INCOMPLETE |

`tyr netbox`: 0 written, 1 written with problems, 2 nothing written (no
connection, token refused), 3 bad settings, 4 a virtual machine (nothing to
do; `--allow-vm` writes it). `tyr notify --test`: 0 delivered,
2 a webhook failed, 3 bad or no settings. `tyr fsck`: 0 clean or repaired,
1 errors remain or the run failed, 2 blocked or not confirmed, 3 bad usage.

### Environment

| Variable | For |
|---|---|
| `TYR_REDFISH`, `TYR_REDFISH_USER`, `TYR_REDFISH_PASSWORD` | the BMC's Redfish service when its host interface is off |
| `TYR_NETBOX_URL`, `TYR_NETBOX_TOKEN` | NetBox ([netbox.md](netbox.md)) |
| `TYR_WEBHOOK_URL`, `_FORMAT`, `_EVENTS`, `_TOKEN`, `_SECRET`, `_INSECURE` | one more webhook ([webhooks.md](webhooks.md)) |
| `TYR_SOURCE` | the source tree for building the ISO from the TUI (`I`) |
| `TYR_REQUIRE_ENCRYPTION` | `1`: like `--require-encryption` |

Given to `make iso`, every `TYR_NETBOX_*` and `TYR_WEBHOOK_*` variable goes
into the image ([acceptance.md](acceptance.md#build)).

## Keys

| Navigation | | Health | | Data | |
|---|---|---|---|---|---|
| `1`–`0` | switch tab | `n` | next problem | `r` | refresh now |
| `tab` `⇧tab` | next / prev tab | `!` | problems only | `p` | pause / resume |
| `↑↓` `jk` | move | `o` | worst first ↔ physical | `e` | export JSON + Markdown |
| `←→` `hl` | move / regions | `v` | switch view | `c` | copy serial / report |
| `pgup` `pgdn` | page | `/` | search | `R` | reports |
| | | | | `N` `W` | NetBox, webhooks |
| | | | | `I` | build the ISO, write a USB stick |
| | | | | `B` `K` | browse files, check / repair a filesystem |
| | | `i` | explain the selected alert | `A` | alert reference |
| `g` `G` | top / end | `t` | CPU load ↔ temperature | `s` `S` `F` | Stress tab, stress this, full test |
| `enter` | open | `a` | empty DIMM slots | `q` | quit |
| `esc` | back | `h` | virtual NICs | `?` | help with this tab's keys |

All keys per tab: [tui.md](tui.md).

## Glossary

| Term | Meaning |
|---|---|
| **BMC / IPMI** | the server's management controller and its protocol; Tyr only runs read-only IPMI commands |
| **SEL** | the BMC's system event log |
| **Redfish** | the BMC's HTTPS API; Tyr only reads (GET) |
| **IML** | HPE's Integrated Management Log: the server's hardware event log in iLO |
| **pstore** | the kernel's last messages before a crash, kept across the reboot |
| **Suspect core** | a physical core with one of its two threads offline; stress tests leave it alone |
| **rx_missed / rx_dropped** | packets the NIC lost for lack of buffers / packets the kernel did not deliver |
| **ECC: CE / UE** | corrected / uncorrected memory errors; growing CE is a warning, any UE is critical |
| **EDAC** | the Linux driver framework that counts ECC errors per DIMM |
| **MCE** | machine check exception: the CPU reporting a hardware error |
| **Tjmax** | the highest temperature a CPU is specified for; it throttles itself there |
| **SMART** | a drive's self-monitoring data: reallocated and pending sectors, wear, errors |
| **PPIN** | Protected Processor Inventory Number, a unique CPU id |
| **VPD** | Vital Product Data: a PCI card's part and serial number |
| **PSI** | Linux pressure stall information; "full" memory stall means thrashing |
| **OSC 52** | the terminal escape sequence that writes to the clipboard, also over SSH |
| **Fixture** | a recorded host (sysfs/procfs files and tool output) for tests and demos |
| **iSCSI session / IQN** | a connection to a storage target over TCP; targets and initiators are named by an IQN (`iqn.2019-10.io.longhorn:pvc-…`) |
| **replacement_timeout** | how long the kernel holds I/O while an iSCSI path is down before it fails it (NVMe-oF: `ctrl_loss_tmo`) |
| **NVMe-oF** | NVMe over a network (TCP, RDMA, FC); Longhorn's v2 data engine uses NVMe/TCP |
| **LUKS / dm-crypt** | Linux disk encryption: dm-crypt encrypts a block device, LUKS is its on-disk header with the key slots |
| **SED / TCG Opal** | a self-encrypting drive and the standard to control it; it protects data at rest only once locking is set up with a password |
| **fsck** | a filesystem check (and repair): `e2fsck`, `xfs_repair`, `btrfs check` / `scrub` |
| **Sparse file** | a file whose unwritten parts take no space on disk: its apparent size is larger than its size on disk |
| **Longhorn** | Kubernetes block storage: each volume is an iSCSI target (v1 engine) on the node using it, its replicas are files in the nodes' data paths (`/var/lib/longhorn`) |
| **multipathd** | the daemon that joins several paths to one device; it must not claim Longhorn's devices |

# Citations

1. `cmd/tyr/main.go`: the commands, flags and exit codes.
2. `Makefile`: the build, install and cross targets.
