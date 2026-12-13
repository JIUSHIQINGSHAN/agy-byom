# 部署交接

适用对象：本仓库定制分支（`custom-zh`）在 Windows 上的本机安装、升级、卸载与发布。核对日期：2026-12-14，依据是仓库内的脚本与代码；各项结论都注明来源，没有核实的部分标为“待确认”。

本说明不是执行授权。安装、升级、卸载、发布会改动本机 Antigravity 的设置或对外发布文件，执行前必须取得项目负责人对具体操作的明确同意。

## 适用环境与边界

- 本项目没有服务器、数据库或线上环境。它在本机运行一个本地网关（只监听 `127.0.0.1:24180`），并给 Antigravity 安装一个面板插件。来源：`README.md`。
- 因此这里的“部署”指两件事：把编译出的 `agy-byom.exe` 装到本机，并让它与 Antigravity 的命令行、IDE 接上。
- 官方支持 Linux、macOS、Windows；本说明只核实了 Windows。来源：`README.md`、`install.ps1`、`get.ps1`。

## 脚本入口与用途

| 入口 | 用途 | 前置条件 | 阅读状态 |
| --- | --- | --- | --- |
| `install.ps1` | 从本仓库源码编译，并安装到本机 | Go 1.26 或更高版本在 PATH 中 | 已通读 |
| `get.ps1` | 下载官方发布版并安装，不需要 Go | 能访问 GitHub | 已读第 1–90 行（共 147 行） |
| `Makefile` | `check`、`build`、`install-local`、`cross` | make、bash、diff、Node.js | 已通读 |
| `scripts/build_studio.mjs` | 把面板源码 `plugin/sidecars/byom_studio/src/` 编译成 `ui.html`；带 `--check` 时只检查、不写入 | Node.js | 已通读 |
| `.github/workflows/ci.yml` | 推送到 `main` 或提交 PR 时自动检查 | 不需要本机操作 | 已通读 |
| `.github/workflows/release.yml` | 推送 `v` 开头的标签时自动编译并发布 | 不需要本机操作 | 已通读 |
| `install.sh`、`get.sh` | Linux 和 macOS 上的对应脚本 | 不适用 | 只做了语法检查，没有读正文 |

`install.ps1` 依次做下面几件事（来源：`install.ps1` 第 13–45 行）：

1. 删除并重建 `internal/plugin/dist`，把 `plugin/` 整个复制进去。
2. 用 `go build` 编译到 `%LOCALAPPDATA%\agy-byom\bin\agy-byom.exe`。
3. 把这个目录加入用户 PATH。
4. 运行 `agy-byom install --sync`、`agy-byom install-plugin --source <仓库>\plugin` 和 `agy-byom doctor`。

## 前置条件

- 编译定制版需要 Go 1.26 或更高版本（`go.mod`、`README.md`）。项目不依赖任何第三方 Go 包。
- 面板源码改动后，需要 Node.js 来重新生成界面文件（`scripts/build_studio.mjs`）。只改 Go 代码时可以跳过。
- 各服务商的凭据只在面板或命令行里交互填写，不写进文档，也不提交到仓库。
- 替换正在运行的程序之前，要先在任务管理器里结束 `agy-byom.exe`，否则 Windows 会拒绝覆盖（`get.ps1` 第 72–83 行）。

## 部署步骤与影响

下面的步骤依据 `install.ps1` 的做法整理，本次没有实际执行：

1. 确认当前在 `custom-zh` 分支，并且 `git status` 没有未提交的改动。
2. 如果改过面板源码，先运行 `node scripts/build_studio.mjs`，并让 `internal/plugin/dist/` 与 `plugin/` 保持一致。这是 `AGENTS.md` 的要求。
3. 编译：`go build -trimpath -ldflags="-s -w" -o agy-byom.exe ./cmd/agy-byom`。编译失败就停在这里，不做后面任何一步。
4. 备份当前已安装的 `agy-byom.exe`。
5. 结束正在运行的 `agy-byom.exe`，用新文件替换 `%LOCALAPPDATA%\agy-byom\bin\agy-byom.exe`。
6. 依次运行 `agy-byom install --sync`、`agy-byom install-plugin --source ./plugin`、`agy-byom doctor`。
7. 面板提示设置有变化时，重启 Antigravity。

安装与同步会写入下列位置。来源：`cmd/agy-byom/main.go`、`internal/config/store.go`、`internal/antigravity/` 下的 `service.go`、`settings.go`、`idesettings.go`、`envhook.go`、`nodewrapper.go`。

| 位置 | 写入者 | 内容 |
| --- | --- | --- |
| `%APPDATA%\agy-byom\` | agy-byom 自身 | 配置 `config.json`、统计数据、`launch-antigravity.cmd` |
| `%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup\agy-byom.vbs` | `install` | 开机自动启动网关；写入后会立即启动一次 |
| `%USERPROFILE%\.gemini\antigravity-cli\settings.json` | `install --sync`、`sync-antigravity` | 命令行用的模型列表条目 |
| `%USERPROFILE%\.gemini\antigravity\settings.json` | 同上 | Antigravity Hub 的同类条目 |
| `%APPDATA%\Antigravity IDE\User\settings.json` | 同上 | IDE 的两项设置；IDE 的用户数据目录不存在时不写 |
| `%USERPROFILE%\.gemini\config\plugins\agy-byom\` | `install-plugin` | 面板插件 |
| `%APPDATA%\Antigravity\bin\agy-node.cmd` | `install`、`install-plugin`、`repair-node-wrapper` | IDE 用来启动面板的脚本；会被改写成纯 ASCII 加 CRLF 换行，并设为只读 |

三份设置文件在第一次被修改前，会留下一次性的 `.agy-byom.bak` 备份（`internal/antigravity/settings.go` 第 341 行）。与 agy-byom 无关的设置项会原样保留（`docs/ARCHITECTURE.md` 第 2 节 B2）。

有两点需要特别注意：

- **`get.ps1` 和软件里的“更新”功能取的都是官方版本**（`get.ps1` 第 13 行，`README.md` 的 “Build from source” 一节）。在本机运行它们，会把定制版覆盖成官方版，中文界面和 Windows 修复都会消失。
- **`install.ps1` 会在仓库里留下多余文件。** 它把 `plugin/sidecars/byom_studio/src/` 也复制进了 `internal/plugin/dist/`，而 `Makefile` 的做法是排除这个目录，Git 也没有忽略它。运行之后 `git status` 会出现一批未跟踪的文件，提交前要留意。

## 验证方法

下面分三类记录，避免把“看过”当成“测过”。

**已阅读脚本：** 见上文“脚本入口与用途”的“阅读状态”一栏。

**已本地验证**（2026-12-14，Windows，Go 1.27.5）：

| 检查 | 结果 |
| --- | --- |
| `gofmt -l .` | 没有输出 |
| `go vet ./...` | 通过 |
| `go build ./cmd/agy-byom` | 编译成功 |
| `go test -count=1 ./...` | 11 个包中 8 个通过；3 个测试失败，原因见 `docs/project/DEVELOPMENT.md` |
| `node scripts/build_studio.mjs --check` | 通过 |
| `internal/plugin/dist/` 与 `plugin/` 逐文件比对（不含 `src/`） | 一致 |

**未验证：**

- `make check`、`make install-local`、`make cross`：本机没有 make，没有运行。
- `go test -race`：Windows 上需要 C 编译器，本机没有，没有运行。
- `get.ps1` 第 91–147 行，以及 `install.sh`、`get.sh` 的正文，没有阅读。
- `install`、`install-plugin`、`sync-antigravity`、`uninstall`、`repair-node-wrapper`、`update`：只读了代码，本次都没有执行。

**已在目标环境实测：** 无。

## 回滚方法

| 情况 | 做法 | 依据 |
| --- | --- | --- |
| 新程序有问题 | 结束 `agy-byom.exe`，用部署第 4 步留下的备份文件换回去 | 备份由部署的人自己保留 |
| 不想让 agy-byom 随 Antigravity 启动 | 运行 `agy-byom uninstall`：删除开机自启脚本，并清理设置文件里属于 agy-byom 的条目 | `cmd/agy-byom/main.go` 第 1058–1095 行 |
| 想保留设置里的条目 | 运行 `agy-byom uninstall --keep-settings` | 同上 |
| 想彻底移除 | 运行 `agy-byom uninstall --purge`：另外删除 `%APPDATA%\agy-byom\` 和面板插件目录 | 同上 |

- `--purge` 删除的配置无法恢复。需要保留配置时，先运行 `agy-byom export-config` 导出。
- `uninstall` 不会删除程序文件，也不会把它从 PATH 中移除，这两项需要手动处理。依据是同一段代码里没有相关操作。
- 设置文件旁边的 `.agy-byom.bak` 备份在卸载后仍然保留（`README.md`），可以用来人工对照恢复。
- 以上卸载行为都来自阅读代码，没有实际执行过。

## 证据与未确认事项

- 发布：向仓库推送 `v` 开头的标签会触发 `release.yml`，在该仓库下自动发布正式版。本仓库是否需要、是否允许这样做：待确认。
- 自动检查只对推送到 `main` 的提交和 PR 生效（`.github/workflows/ci.yml` 第 3–6 行）。推送到 `custom-zh` 不会触发，定制分支只能依靠本地验证。
- 官方上游在分叉点之后的新改动还没有核对：待确认。
