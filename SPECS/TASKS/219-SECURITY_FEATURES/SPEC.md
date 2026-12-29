# SPEC: 219 — SECURITY_FEATURES

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [SECURITY](../../FEATURES/022-SECURITY/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — a policy for the options of the config that need a permission of the platform |
| Status | I (implemented) — on a branch of `lx-1.15`, not released; package tests over a live box ([HISTORY.md](HISTORY.md)) |
| Build tag | — |
| Related | [175](../175-TAILSCALE_STATE_RECOVERY/SPEC.md) (a node that fails does not stop the core), [115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.md) (the status of Tailscale) |

## Problem

Upstream asks a policy before it uses some options: `adapter.CheckSecurityFeature`. A host that embeds the core registers the policy. The Android build of libbox needs one, and the only answer upstream's policy can give is an error on which the whole config does not load, which a phone with many nodes cannot afford.

## Rule

1. A policy may refuse one feature and keep the config. The part that asked for the feature works without it, and where nothing is left, that one node is disabled.
2. The core in an Android app refuses every feature that is asked about. There is no option to allow one.
3. A feature upstream adds later is refused too, without a change here.
4. The reason is a `WARN` line with the tag of the node, and the status of the node where it has one.
5. The policy of upstream's daemon and of the Windows app is unchanged: an error at load. The desktop binary, `lxd` and libbox on Apple systems register no policy: everything is allowed, as before.

| Option | On Android |
|---|---|
| `ssh_server` of a `tailscale` endpoint | the endpoint works, the SSH server is not created; the refusal is in `Health` of the status |
| `csd.wrapper_path`, `hip.wrapper_path`, `tncc.wrapper_path` of `openconnect` | the wrapper is dropped, the endpoint works as one without it: a gateway that asks for the check of the device gets the report the core builds itself. If the tunnel does not come up, the refusal is added to `error` and `lastError` of the status |
| `write_to_system` of `ntp` | the core takes the time from NTP for itself, the system clock is left alone |
| a `tor` outbound | the outbound is disabled: it keeps its tag, so groups and rules with it stay valid, and every connection through it ends with the refusal |

A disabled outbound does not give its traffic to another one. A group picks another member by its own rules.

The check of a config in the app uses the same policy, so it accepts what the start accepts. `sing-box check` registers none and answers as before.

## Mechanism

- `adapter.NewSecurityPolicyLx(where, allowed...)` makes the policy. Its answer is the type `SecurityFeatureRefusedLx`; that type is what tells "without this feature" from "without this config".
- Tailscale, OpenConnect and NTP drop the refused option before upstream's own check, one line in each file. A refusal nobody handled reaches the outbound and endpoint managers, which put a disabled node in its place.
- libbox registers the policy in the context of the service and of the config check, when it runs on Android.

An allow list takes the names `tailscale.ssh_server`, `openconnect.csd.wrapper_path`, `openconnect.hip.wrapper_path`, `openconnect.tncc.wrapper_path`, `ntp.write_to_system` and `tor`; an unknown name is an error. Android passes none. Another host can register a policy with its own list the same way; the daemon does not.

## On a merge from upstream

`TestSecurityFeatureNamesLxCoverTheTree` fails when upstream adds, renames or removes a check. A new feature needs a name in the table and an answer to what is left without it. For an outbound or an endpoint the managers already give an answer; in an inbound, a service, a DNS server or a certificate provider a refusal still fails the config.

## Checked

Package tests on Linux in lx-ci, with the platform passed as an argument: a config with all the options over a live box, its start, the log, the status, upstream's kind of policy and the absence of one. Not checked on a device.
