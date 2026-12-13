# Troubleshooting: Windows

This page covers the Windows-specific failures that are hard to spot because
they surface as a sidecar that never starts, or as routing that silently does
nothing.

## BYOM Studio sidecar does not start

### Symptoms

- The BYOM Studio panel in Antigravity shows no connection, or the panel
  never renders.
- `~/.gemini/antigravity/sidecar_data/agy-byom/byom_studio/logs/sidecar.log`
  repeats `=== sidecar "agy-byom/byom_studio" started at ... ===` without ever
  printing `[sidecar] listening on 127.0.0.1:<port>`.
- The log contains one of:

  ```
  'ECTRON_RUN_AS_NODE' is not recognized as an internal or external command
  系统找不到指定的路径。
  The system cannot find the path specified.
  ```

### Cause

Antigravity's IDE launches every sidecar through a small batch wrapper it
writes to `%APPDATA%\Antigravity\bin\agy-node.cmd`:

```bat
@echo off
set ELECTRON_RUN_AS_NODE=1
"<execPath>" %*
```

Two properties of that file decide whether `cmd.exe` can run it:

1. **Line endings.** `cmd.exe` terminates commands on CRLF. A wrapper whose
   lines end with a bare LF is parsed as one continued command line, so
   `set ELECTRON_RUN_AS_NODE=1` is executed as a *command* instead of
   assigning the variable.
2. **Encoding.** `cmd.exe` decodes batch files with the system OEM code page
   (936 on zh-CN Windows, 65001 on a UTF-8 console). The literal
   `<execPath>` embeds the Windows account name, so a non-ASCII account name
   corrupts the path unless the file happens to be encoded in exactly that
   code page.

Neither property is fatal on its own — an all-ASCII wrapper with LF endings
runs fine, and a UTF-8 wrapper with CRLF endings runs fine on a UTF-8
console. The combination is what breaks:

| Content | Endings | Result |
| --- | --- | --- |
| ASCII | CRLF | runs |
| ASCII | LF | runs |
| UTF-8 | CRLF | runs (UTF-8 console) |
| UTF-8 | LF | **fails** |
| GBK | CRLF | runs under code page 936 only |

The IDE regenerates the wrapper on every start, so a manual fix alone is not
durable.

### Fix

```bash
agy-byom repair-node-wrapper
```

The repair rewrites the wrapper as pure ASCII with CRLF line endings and a
`%LOCALAPPDATA%`-relative executable path, then marks the file read-only so
the IDE keeps the repaired copy:

```bat
@echo off
set ELECTRON_RUN_AS_NODE=1
"%LOCALAPPDATA%\Programs\Antigravity\Antigravity.exe" %*
```

`agy-byom install` and `agy-byom install-plugin` run the same repair
automatically, and `agy-byom doctor` reports the wrapper state:

```bash
agy-byom doctor --json   # -> "nodeWrapper": { "compliant": true, ... }
```

Use `--unlock` to remove the read-only protection and let the IDE manage the
file again.

### Manual fix

If you prefer to edit the file yourself, replace its content with the block
above (note the CRLF line breaks) and mark it read-only:

```powershell
$wrapper = "$env:APPDATA\Antigravity\bin\agy-node.cmd"
Set-ItemProperty -Path $wrapper -Name IsReadOnly -Value $false
[System.IO.File]::WriteAllBytes($wrapper, (New-Object System.Text.UTF8Encoding($false)).GetBytes(
  "@echo off`r`nset ELECTRON_RUN_AS_NODE=1`r`n`"%LOCALAPPDATA%\Programs\Antigravity\Antigravity.exe`" %*`r`n"))
Set-ItemProperty -Path $wrapper -Name IsReadOnly -Value $true
```

Restart Antigravity afterwards. The IDE logs a harmless
`Failed to create node wrapper: EPERM` when it tries to overwrite the
read-only file.

## Routing has no effect

Routing changes are only visible when the routed model differs from the
default one. Check that `agy-byom doctor` does not report dangling routing
references, and that the tiers in the Studio route to different models.

### Upstream that retired `/v1/chat/completions`

Some OpenAI-compatible relays have switched to the Responses API and answer
`/v1/chat/completions` with:

```
本站已停用 /v1/chat/completions 接口，请改用 /v1/responses
```

When such a relay is the preferred node of a model pool, every request to
that pool fails even though the pool looks healthy. Switch the relay's
interface type to *responses* (in 10Router: the node's `apiType`, its
connection and the model-pool members all have to agree), or remove it from
the pool.

A relay that only accepts streamed requests needs `stream: true`; a
non-streamed probe against it fails even when the relay is healthy.
