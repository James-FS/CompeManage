# GitHub 协作规则

开发分支采用 `develop-<模块名>`。模块改动先进入 `develop`，发布时再同步到 `main`。本地分支、提交范围和推送约定见[开发规范](开发规范.md)。

```text
develop-registration ─┐
develop-award-import ─┼─ 验证后进入 develop ─ 发布到 main
develop-review ───────┘
```

## 日常提交

| 阶段 | 操作 |
| --- | --- |
| 开始任务 | 在原项目目录执行 `git status --short --branch`，从最新 `origin/develop` 就地新建并切换到模块分支。同一任务可直接切换回已建分支。 |
| 提交 | 运行受影响的测试，按本次授权范围核对暂存区。在模块分支按改动目的分批提交，并附上改动摘要和验证结果。 |
| 推送与 PR | 经用户授权推送同名远端分支。开模块 PR 时选择 `base=develop`、`head=develop-<模块名>`。检查最新提交的 CI 结果及合并冲突。 |
| 合并模块 | 自动合并按候选提交执行。手动合并时按本次指令处理，并在合并前核对目标分支和当前提交的检查结果。 |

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
- 模块 PR 标题和手动 squash 提交使用同一格式。手动创建发布 PR 时，标题标明对应发布批次。

## 自动合并与发布

自动合并、定时发布和手动重验的现行流程见[分支自动合并与发布](测试与验收.md#分支自动合并与发布)。工作流发现冲突时，先将最新 `origin/develop` 合入对应模块分支，解决冲突并验证后推送模块分支。
