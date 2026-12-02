---
title: The outbox
description: How an agent shares files with the person it works for by writing them to /outputs, and what the sandbox does differently when an outbox is mounted.
---

The outbox is a directory, `/outputs` by default, whose top-level files are shared with the person the agent works for. Everything else the agent makes, the workspace included, stays private to the sandbox.

The sandbox does not upload anything itself. An orchestrator mounts the directory and ships what lands in it. Omnia, for example, mounts an `emptyDir` at `/outputs` on every pod-backed sandbox, and a sidecar uploads new files to the person after each tool call. This page covers the sandbox's side: how it tells the agent about the outbox, and which tools can reach it.

## When it is on

The sandbox enables the outbox when the `-outputs` flag (default `/outputs`) names a directory that exists at startup. A sandbox without one behaves exactly as it did before the outbox existed: no new paths, no new guidance, and `render_*` still require `output_path`.

Read-only mode never enables it, because no tool there can write a file.

## What the agent is told

The rule, in the words the agent sees: put anything the person should see in `/outputs/`, and everything else stays private. It reaches the agent in two places:

- **Tool descriptions.** `Write`, `Bash`, `render_mermaid` and `render_dot` each carry the rule, and `Read` says it can read the outbox. This is the channel every MCP client passes to the model.
- **Server instructions.** The MCP `initialize` response carries a longer briefing, for clients that pass server instructions to the model.

Both are plain prose with no provider-specific markup, so any model behind any client reads the same rule.

## Which paths reach it

An **absolute** path at or under the outbox resolves against the outbox. Every other path, relative ones included, resolves against the workspace as before. So `outputs/x.png` is a workspace file, and `/outputs/x.png` is shared.

Only a top-level regular file is shared, so the tools accept only that. These are refused with an error naming the right shape (`/outputs/<name>`):

| Path | Why it is refused |
|---|---|
| `/outputs` | The directory itself, not a file. |
| `/outputs/charts/a.png` | A file in a subdirectory is never shared. |
| `/outputs/link.txt`, a symlink | A symlink is never shared, wherever it points. |
| `/outputs/../etc/passwd` | It cleans to a path outside the outbox, so it resolves against the workspace and is refused there. |

Write, Edit and render build a file in a hidden staging subdirectory of the outbox and rename it into place, so nothing half-written is ever a top-level file there.

`Bash` is not path-checked. A command that writes into a subdirectory of `/outputs` succeeds, and that file is not shared.

## Tools that use it

| Tool | With an outbox |
|---|---|
| [Write](/tools/write/) | Writes `/outputs/<name>`. Overwriting still requires a prior Read. |
| [Edit](/tools/edit/) | Edits `/outputs/<name>` after a Read. The workspace's post-edit lint and format feedback is skipped, because an outbox file is not part of the project. |
| [Read](/tools/read/) | Reads `/outputs/<name>`. An image or audio file comes back as media, so the agent can check a chart it made. |
| [render_mermaid / render_dot](/tools/render-diagrams/) | `output_path` is optional. Without it, the diagram is written as a new PNG in the outbox. |
| [Bash](/tools/bash/) | Its description carries the rule. Scripts write there directly. |

## Related

- [Path containment](/concepts/path-containment/): the workspace boundary the outbox sits beside.
- [Read-only mode](/concepts/readonly-mode/): never has an outbox.
