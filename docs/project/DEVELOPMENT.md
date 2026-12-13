# 开发约定：定制分支在 Windows 上的构建与验证

通用的代码规范在 `AGENTS.md`、`CODING_STANDARDS.md` 和 `docs/ARCHITECTURE.md`，这里不再重复。本文件只补充它们没有覆盖的内容：本分支的来历，以及在没有 make 的 Windows 上怎样完成等价的检查。核对日期：2026-12-14。

## 分支与仓库

- `custom-zh` 是定制分支，从官方 v1.5.2（提交 `799c2bf`）分出。
- 修改面板源码（`plugin/`）之后，必须让 `internal/plugin/dist/` 保持一致，这是 `AGENTS.md` 的要求。`Makefile` 的 `sync-plugin` 做的就是这件事，并且会排除 `sidecars/byom_studio/src/`。
- 面板界面文件 `plugin/sidecars/byom_studio/ui.html` 由 `src/` 下的语言包和模板生成，不要手工修改。改动 `src/` 之后运行 `node scripts/build_studio.mjs`。
- 官方上游的新版本怎样并入本分支，目前还没有约定，见 `docs/project/TASKS.md`。

## 运行与验证

提交之前，官方要求通过两道关：`make check` 和 `go test -race -count=1 ./...`（`CODING_STANDARDS.md`）。

`make check` 依赖 make 和一批 Unix 工具。在只有 Windows 命令行的机器上，可以把它包含的检查逐项执行（对应 `Makefile` 第 18–26 行和 `.github/workflows/ci.yml`）：

| `make check` 中的检查 | 单独执行的命令 | 通过标准 |
| --- | --- | --- |
| Go 代码格式 | `gofmt -l .` | 没有任何输出 |
| 面板语言包与界面文件 | `node scripts/build_studio.mjs --check` | 输出里出现 passed |
| 插件副本一致 | 比较 `plugin/` 与 `internal/plugin/dist/`，不含 `src/` | 没有差异 |
| Go 静态检查 | `go vet ./...` | 退出码为 0 |
| 面板脚本语法 | `node --check plugin/sidecars/byom_studio/main.mjs` | 退出码为 0 |
| Shell 脚本语法 | `bash -n install.sh get.sh` | 退出码为 0 |
| 安装脚本校验和回归 | `bash tests/get_checksum_test.sh` | 退出码为 0 |

最后两项需要 bash，Windows 上可以使用 Git 自带的 Bash。“面板脚本语法”一项需要真正的 Node.js；`node` 命令被其他软件顶替时，这一项会报出与代码无关的错误。

运行测试的命令是 `go test -count=1 ./...`。

## Windows 上已知的测试失败

下面 3 个测试在 Windows 上会失败，原因都在测试自身或运行环境，与 `custom-zh` 的定制改动无关。2026-12-14 已经在分叉点的官方代码上复现了前两个。

| 测试 | 原因 |
| --- | --- |
| `TestUpdateApplyEndToEndVerifiedStageAndFinish` | 测试用一段 Unix shell 脚本冒充新程序去启动，Windows 无法执行（`cmd/agy-byom/update_cmd_test.go` 第 155 行） |
| `TestServeReleaseStartupPluginAutoSync` | 原因待确认；官方代码在本机同样失败 |
| `TestStudioI18nDefaultSwitchingAndRendering` | 测试要通过 `node` 运行面板脚本（`internal/server/studio_i18n_test.go` 第 353 行），需要真正的 Node.js |

`go test -race` 在 Windows 上还需要 C 编译器（例如 gcc），没有就无法运行。

这 3 个测试的处理安排记在 `docs/project/TASKS.md`。

## 改动与交付

- 一次只做一件事，不夹带无关的改动。交付时说明改了什么、跑了哪些验证、哪些没有验证。
- 涉及安装、升级、卸载、发布时，先读 `docs/project/DEPLOYMENT.md`，并取得负责人的明确同意。
- 不把凭据写进代码、文档或提交。问题反馈的规则见 `LLM_GUIDE.md`。
