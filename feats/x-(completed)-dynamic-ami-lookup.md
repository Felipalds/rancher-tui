# Feature: Dynamic AMI Lookup via Terraform Data Sources

**Status:** Implemented

## Problem

The AWS template launched instances from a hardcoded AMI ID (`ami = "{{.AMI}}"` in
`internal/providers/aws/templates/main.tf.tmpl`), resolved from a static per-region table
(`internal/config/amis.go`). AMI IDs are region-specific *and* mutable (publishers re-bake
images on a regular cadence), so a hand-maintained table goes stale and silently installs the
wrong OS (observed: "Ubuntu 22.04 / us-west-2" launched an Amazon Linux instance).

## What was implemented

Resolve the AMI at apply time with a `data "aws_ami"` block keyed by the selected distro's
owner ID + name pattern. An explicit AMI ID remains an optional override.

- **`internal/providers/aws/distros.go`** — a `Distro` catalog (display name → owner ID, name
  pattern, SSH user) for Ubuntu 22.04/24.04, RHEL 9, Debian 12, Amazon Linux 2023, SLES 15 SP6,
  plus `FindDistro`, `DistroNames`, and `DefaultDistroName`.
- **`main.tf.tmpl` rewritten** — emits `data "aws_ami" "selected"` (owner + name filter,
  `most_recent = true`) when no override AMI is set, and the instance uses
  `ami = {{.AMIReference}}` (`data.aws_ami.selected.id` or the quoted override). Instances get
  `lifecycle { ignore_changes = [ami] }` so a newer image doesn't recreate running nodes. The
  dead `data "aws_ami" "ubuntu"` block is gone.
- **`AWSConfig`** gained `Distro`, `AMIOwner`, `AMINamePattern` plus `UseAMILookup()` /
  `AMIReference()`. `FromMap` reads `distro`, resolves owner/pattern from the catalog, and
  defaults to Ubuntu 22.04 when neither `ami` nor `distro` is given. A legacy `ami` still wins
  when set, so existing clusters keep deploying unchanged.
- **Create form** — the OS Image picker is sourced from `aws.DistroNames()` + "Custom"; known
  distros store `distro` in the cluster/provider config (no catalog lookup required) and the
  SSH user auto-fills from the distro map, while "Custom" stores an explicit `ami`. Profiles
  gained a `distro` field (`internal/config/profiles.go`) and save/load it.

## Not done / follow-ups

- `amis.yaml` and the AMIs management screen remain as an **optional override table** but are no
  longer wired into the create form's image resolution.
- The legacy, unused `internal/generator/tofu.go` inline template (old `workflow.Runner`, not
  on the live `ModularRunner` deploy path) still hardcodes an AMI; left as-is since it is dead
  code.
