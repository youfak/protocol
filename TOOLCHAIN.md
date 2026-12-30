# Pinned protobuf toolchain

This repository pins every tool that writes the committed `*.pb.go` files, so a
regeneration on Windows, on Linux and in CI produces byte-identical output. The
pin is enforced, not advisory: each generation entry point exits non-zero when a
tool reports a different version, and it fails before any file is rewritten.

## Pinned versions

| Tool | Version | Reported by |
| --- | --- | --- |
| `protoc` | `33.2` | `libprotoc 33.2` |
| `protoc-gen-go` | `v1.36.11` | `protoc-gen-go v1.36.11` (`protoc-gen-go.exe v1.36.11` on Windows) |
| `protoc-gen-go-grpc` | `v1.6.0` | `protoc-gen-go-grpc 1.6.0` |

`protoc 33.2` reports itself as `protoc v6.33.2` inside the generated header, so
every committed `*.pb.go` starts with:

```
// versions:
// 	protoc-gen-go v1.36.11
// 	protoc        v6.33.2
// source: <module>/<module>.proto
```

A different major (for example `libprotoc 35.1`, which writes `protoc v7.35.1`)
rewrites that header in all 20 modules and produces a diff with no semantic
change, which is exactly what this pin prevents.

## protoc 33.2 artifact

| Field | Value |
| --- | --- |
| Official URL | <https://github.com/protocolbuffers/protobuf/releases/download/v33.2/protoc-33.2-win64.zip> |
| SHA256 | `376770cd4073beb63db56fdd339260edb9957b3c4472e05a75f5f9ec8f98d8f5` |
| Size | `3429944` bytes |
| `--version` output | `libprotoc 33.2` |
| `protoc.exe` SHA256 | `9808ac8ee7bae498ab06320c2324fb2753a435fa089f46134f394f680f9f112e` |
| `protoc.exe` size | `12691927` bytes |

The digest above was compared with the `digest` field published for the
`protoc-33.2-win64.zip` release asset by the GitHub REST API
(`/repos/protocolbuffers/protobuf/releases/tags/v33.2`), which reports
`sha256:376770cd4073beb63db56fdd339260edb9957b3c4472e05a75f5f9ec8f98d8f5` and
size `3429944`. Check a fresh download with:

```powershell
(Get-FileHash protoc-33.2-win64.zip -Algorithm SHA256).Hash.ToLowerInvariant()
(Get-Item protoc-33.2-win64.zip).Length
```

```sh
sha256sum protoc-33.2-win64.zip
stat -c %s protoc-33.2-win64.zip
```

## Do not overwrite the system-wide protoc

The `protoc` on a developer machine's `PATH` is not part of this repository and
must never be replaced, upgraded or deleted to satisfy this pin. On the Windows
machine used to produce the committed files the `PATH` resolves to
`D:\Tools\protoc-35.1-win64\bin\protoc.exe` (`libprotoc 35.1`), which is the
wrong version by design of this document: it is simply not the tool this
repository uses. Select the pinned binary instead of mutating the machine:

- `mage go` / `mage verify` prefer `./tools/protoc/bin/protoc.exe` inside the
  repository and only fall back to `PATH`.
- `gen.sh` and `gen.cmd` honour the `PROTOC` environment variable:
  `PROTOC=/path/to/protoc-33.2/bin/protoc ./gen.sh`.
- The plugins are installed by `mage dep` (`go install` at the pinned versions)
  and are checked the same way; `PROTOC_GEN_GO` and `PROTOC_GEN_GO_GRPC`
  override the resolved plugin binaries.

Because the versions are compared, pointing any entry point at the system
`protoc` fails immediately with `protoc version mismatch` and writes nothing.

## Where the pins live

All three generation entry points must carry the same three constants verbatim:

| Constant | `magefile.go` | `gen.sh` | `gen.cmd` |
| --- | --- | --- | --- |
| protoc | `protocVersion = "33.2"` | `EXPECTED_PROTOC_VERSION="33.2"` | `EXPECTED_PROTOC_VERSION=33.2` |
| protoc-gen-go | `protocGenGoVersion = "v1.36.11"` | `EXPECTED_PROTOC_GEN_GO_VERSION="v1.36.11"` | `EXPECTED_PROTOC_GEN_GO_VERSION=v1.36.11` |
| protoc-gen-go-grpc | `protocGenGoGrpcVersion = "v1.6.0"` | `EXPECTED_PROTOC_GEN_GO_GRPC_VERSION="v1.6.0"` | `EXPECTED_PROTOC_GEN_GO_GRPC_VERSION=v1.6.0` |

Version comparison rules, identical in all three entry points:

1. `protoc` is compared against the whole `--version` line `libprotoc <pin>`.
2. A plugin prints `<binary name> <version>`, and `protoc-gen-go` prints the
   `.exe` suffix on Windows, so only the last whitespace-separated token is
   compared; the program name is never part of the comparison.
3. A reported plugin version without a leading `v` (`protoc-gen-go-grpc` prints
   `1.6.0`) is normalised to `v1.6.0`, so the install pin and the reported pin
   stay one value.
4. Any mismatch, missing binary or unreadable `--version` exits non-zero before
   the first `protoc` invocation, so no `*.pb.go` is touched.

The post-processing step is also identical in all three entry points: remove
`,omitempty` from every `*.pb.go` struct tag, everywhere it appears (not only at
the end of a tag), rewrite a file only when the text actually changed, and write
it back without a BOM and without changing its line endings.

## Three-platform consistency criteria

Regenerating must produce no diff. Run the criteria from the repository root on
each platform, with a clean working tree:

Linux and CI (and Windows through Git Bash):

```sh
PROTOC=/path/to/protoc-33.2/bin/protoc ./gen.sh
git diff --exit-code -- '*.pb.go'
```

Windows (`cmd.exe`):

```bat
set PROTOC=C:\path\to\protoc-33.2\bin\protoc.exe
gen.cmd
if errorlevel 1 exit /b 1
git diff --exit-code -- "*.pb.go"
```

Every platform, equivalent gate that never writes to the repository:

```sh
mage verify
```

`mage verify` regenerates all modules into a temporary directory with the pinned
protoc and pinned plugins, applies the same `,omitempty` removal, and fails if
any generated file differs from the committed one after line endings are
normalised (CRLF and LF are treated as equal, which is what
`core.autocrlf=true` does on commit).

Acceptance is: on Windows, Linux and CI, the regeneration command exits `0` and
`git diff --exit-code -- '*.pb.go'` reports nothing.

## 中文摘要

- `protoc` 固定为 **33.2**（官方 `protoc-33.2-win64.zip`，SHA256
  `376770cd4073beb63db56fdd339260edb9957b3c4472e05a75f5f9ec8f98d8f5`，
  3,429,944 字节，`--version` 输出 `libprotoc 33.2`），与 GitHub 发布资产
  `digest` 逐字一致。
- 插件固定为 `protoc-gen-go v1.36.11` 与 `protoc-gen-go-grpc v1.6.0`
  （插件打印 `1.6.0`，三个入口都按「补 `v` 前缀」归一化后比较）。
- **禁止覆盖或替换系统全局 `protoc`**（本机 `PATH` 上为 `libprotoc 35.1`）。
  通过 `PROTOC` 环境变量、仓库内 `tools/protoc` 或 `mage` 的查找顺序选用 33.2。
- 三个入口（`magefile.go`、`gen.sh`、`gen.cmd`）的版本常量和后处理逻辑必须逐字一致；
  版本不符以非零退出码失败，且在任何文件被改写之前失败。
- 一致性判据：重新生成后 `git diff --exit-code -- '*.pb.go'` 无输出；
  不落盘的等价门禁为 `mage verify`。
