---
title: Read
description: Read a file from the workspace with line-numbered output, or an image or audio file as media.
---

Read a file from the workspace and return its content as `cat -n`-style numbered lines. An image or audio file comes back as media instead, so an agent can look at a chart it made.

## Schema

| Param | Type | Required | Default | Notes |
|---|---|---|---|---|
| `file_path` | string | yes | — | Absolute or workspace-relative path. |
| `offset` | number | no | 1 | 1-based line to start reading at. |
| `limit` | number | no | 2000 | Maximum lines to return. |

## Behaviour

- Path goes through `Workspace.Resolve` first. Any path that resolves outside the workspace is rejected. With an [outbox](/concepts/outbox/), `/outputs/<name>` is readable too.
- Output format: `LINENO\tCONTENT\n` per line — standard `cat -n` shape.
- On success, the path is recorded in the session's [read-tracker](/concepts/read-tracker/). This is the gate that `Edit` and overwriting `Write` check.
- If the target doesn't exist or is a directory, returns an error result.
- If `offset` exceeds total line count, returns an error result.

## Images and audio

Read sniffs the file's first 512 bytes. It returns one MCP `image` content block for PNG, JPEG, GIF and WebP, and one `audio` block for WAV, MP3 and OGG; `offset` and `limit` are ignored. An MP3 without an ID3 tag, or Ogg audio, is recognised by its `.mp3`, `.ogg`, `.oga` or `.opus` extension. Anything that sniffs as text stays text, whatever its extension, so an SVG is returned as numbered lines.

A media file over 5 MiB is refused with an error asking for a smaller version, rather than sending a body that large back to the model.

## Example response

```
1	package main
2	
3	import "fmt"
4	
5	func main() { fmt.Println("hello") }
```

## Limits

- Single lines must be ≤ 1 MiB (bufio.Scanner token cap). Minified JS/CSS with no newlines beyond that limit returns `bufio.Scanner: token too long`.
- Binary files other than the images and audio above are not specifically detected — the scanner splits on `\n` and garbage may be emitted.
- Offsets < 1 are treated as 1.

## Related

- [Edit](/tools/edit/) — requires a prior Read of the edited file.
- [Write](/tools/write/) — requires a prior Read when overwriting an existing file.
- [Glob](/tools/glob/) — find paths, then Read them.
