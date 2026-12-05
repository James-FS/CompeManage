# GitHub 协作规则

开发分支采用 `develop-<模块名>`。模块改动先进入 `develop`，发布时再将 `develop` 合并到 `main`。AI 的开分支和提交规则见[根 AGENTS.md](../AGENTS.md)。

```text
develop-registration ─┐
develop-award-import ─┼─ 模块 PR → develop ─ 发布 PR → main
develop-review ───────┘
```

## 日常提交

| 阶段 | 操作 |
| --- | --- |
| 开始任务 | 在原项目目录执行 `git status --short --branch`，从最新 `origin/develop` 就地新建并切换到模块分支。同一任务可直接切换回已建分支。 |
| 提交 | 运行受影响的测试，核对暂存区只包含本次任务的文件。在模块分支提交，并附上改动摘要和验证结果。 |
| 推送与 PR | 经用户授权推送同名远端分支。开模块 PR 时选择 `base=develop`、`head=develop-<模块名>`。检查最新提交的 CI 结果及合并冲突。 |
| 合并模块 | 推荐把模块 PR squash 到 `develop`，每个任务在集成分支保留一条易读的提交。多个模块 PR 都准备就绪时，以更新后的 `develop` 为基线核对后续 PR 的检查。 |

在同一个项目目录运行以下命令，示例为报名模块。

```bash
git fetch origin develop
git switch -c develop-registration origin/develop
```

也可用 `git checkout -b develop-registration origin/develop` 完成同样的切换。已有本地同名分支且属于本任务时，用 `git switch develop-registration`。只纳入本次任务的文件，工作区其他改动继续保留。Git 因文件重叠拒绝切换时，先处理提示中的文件。

## 提交消息规范

提交标题采用 [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/) 的格式，有明确模块时写 `type(scope): summary`，仓库级改动没有单一模块时写 `type: summary`。

| 类型 | 用途 | 示例 |
| --- | --- | --- |
| `feat` | 新功能 | `feat(review): add scoring progress filters` |
| `fix` | 修复已有行为 | `fix(award): match import rows by student number` |
| `refactor` | 保持行为的结构调整 | `refactor(registration): split registration handlers` |
| `docs` | 文档和协作规则 | `docs(github): document commit message conventions` |
| `test` | 只添加或调整测试 | `test(permissions): cover cross-college access` |
| `ci` | CI 和自动化检查 | `ci(github): run browser checks on pull requests` |
| `build` | 构建流程或构建依赖 | `build(frontend): update the build toolchain` |
| `perf` | 性能优化 | `perf(award): reduce duplicate import queries` |
| `chore` | 其他仓库维护 | `chore: update editor settings` |
| `revert` | 撤回已有提交 | `revert(award): restore previous import behavior` |

- `type` 和 `scope` 用小写英文。范围优先用业务模块或基础设施名称，例如 `registration`、`award-import`、`review`、`permissions` 或 `github`。
- 标题用一行写清具体动作和对象，优先沿用仓库简短的英文风格，避免使用 `update`、`fix bug` 这类无法定位改动的描述。
- 一个提交集中说明一个目的。修复同时补回归测试时，按修复目的使用 `fix`。需解释原因、影响或迁移步骤时，在标题后空一行写正文。回退提交保留原提交引用。
- 有不兼容变更时，在类型或作用域后加 `!`，并在 `BREAKING CHANGE:` 中说明影响和迁移方式。
- 模块 PR 标题和合并到 `develop` 的 squash 提交使用同一格式。`develop` 到 `main` 的发布 PR 使用对应批次标题，合并时保留发布 merge commit。

## 建立 develop 并启用自动合并

当前 GitHub 远端只有 `main`。[现有 CI](../.github/workflows/ci.yml)已经包含 `develop` 的 push 和 PR 触发范围。

1. 选定 `main` 上用作初始基线的提交，从该提交建立并推送 `develop`。保留 `main` 作为仓库默认分支。
2. 先用一个 `develop-<模块名>` 的 PR 跑通 GitHub 上的 `backend`、`backend-mysql`、`frontend` 三项检查，再把这三项设为 **`develop` 的必过项**。`backend-image` 在 push 时执行，作为后续发布检查。
3. 在仓库设置启用 **Allow auto-merge**。需要自动合并的模块 PR 在检查待运行时启用 auto-merge，GitHub 会在合并条件满足后合并。这个方案的必过项应用于 `develop`。

最近一次远端 CI 仍有前端单测和镜像扫描失败。先让对应作业在 GitHub 上通过，再启用自动化，以实际运行结果为准。

## 定时发布到 main

先采用**定时创建或复用发布 PR，确认后合并**。发布 PR 使用 `base=main`、`head=develop`，标题标明发布批次。可先以每周五 16:30 香港时间为试行窗口，实际频率按发布安排确定。

- 同一个发布窗口只处理一条 `develop` 到 `main` 的发布 PR。两分支没有待发布差异时结束。有在途发布 PR 时复用该 PR。
- 发布前核对候选提交及其 CI，遇到镜像扫描失败、测试失败或冲突时保留 PR，等待处理。发布合并推荐保留 merge commit，让 `main` 承接 `develop` 的提交历史。`main` 如有紧急修复，先把修复同步回 `develop`，再做下一轮发布。
- 运行稳定后，可升级为定时自动合并。给发布作业单独授权，并在合并前再次核对当前 PR 的 head、目标分支变化以及对应版本的 CI 结果。同一时刻只执行一个发布作业。定时作业定义放在默认分支。
- 如果发布 PR 需要由自动化创建，且后续 CI 也要自动启动，推荐使用只安装在这个仓库的 GitHub App token。使用工作流自己的 `GITHUB_TOKEN` 创建或更新 PR 时，后续检查可能需要人工批准。

GitHub 参考文档：[PR 自动合并](https://docs.github.com/en/pull-requests/how-tos/merge-and-close-pull-requests/automatically-merging-a-pull-request) · [定时触发](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#schedule) · [由工作流触发其他工作流](https://docs.github.com/en/actions/how-tos/write-workflows/choose-when-workflows-run/trigger-a-workflow)
