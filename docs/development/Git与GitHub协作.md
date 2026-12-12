# Git 与 GitHub 协作

## 本地分支与拉取

GitHub 默认分支是 `main`，用于发布。本地日常开发以 `develop` 为起点，长期保留这两个分支。在同一个项目目录切换分支。

| 用户要求 | 操作 |
| --- | --- |
| 拉取最新代码 | 从仓库根目录执行 `git status --short --branch` 和 `git fetch origin --prune`。没有进行中的任务且工作区干净时，切到本地 `develop`，执行 `git merge --ff-only origin/develop`。首次没有本地 `develop` 时，用 `git switch --track origin/develop` 创建跟踪分支。 |
| 继续当前任务并拉取更新 | 留在当前模块分支。核对同名远程分支的差异，有上游且本地可以快进时再快进。需要纳入最新 `develop` 时，先核对分支和工作区差异，并按用户指定范围整合。 |
| 开始新的开发任务 | 即使上次推送后已回切，也要重新执行上方「拉取最新代码」的状态检查、远端刷新和本地同步步骤，以纳入此后 CI 合入的提交。确认工作区干净且 `develop` 与 `origin/develop` 指向同一提交后，执行 `git switch -c develop-<模块名> origin/develop`。若刷新失败、有未提交改动、本地领先或已分叉，保留现场并说明差异，不从旧版本开分支。 |
| 继续已有任务 | 保留当前改动，沿用该任务已有的模块分支，无需重新从 `develop` 建分支。 |
| 查看线上版本或紧急修复 | 查看线上版本时按同样的快进规则更新本地 `main`。紧急修复从最新 `origin/main` 新建模块分支。 |

工作区有未提交改动，或本地与上游已经分叉时，先完成 fetch 并说明差异，保留工作区和本地提交。仅拉取代码无需执行 `git add`、`git commit` 或 `git stash`。模块分支推送完成后按[推送后回切 develop](#推送后回切-develop)收尾。

## 提交与推送

1. 用户要求上传或推送且未指定范围时，从仓库根目录盘点当前工作区已暂存、未暂存和未跟踪的改动，并核对对应本地分支上尚未推送的提交。默认覆盖全部可提交的项目改动，包括本轮开始前已有的改动。忽略规则照常适用，密钥和个人环境配置留在本地。用户指定范围时按该范围执行，例如只要求提交本次改动时，暂存区只包含本次改动。
2. 按业务模块或改动目的分批，有依赖的批次先推基础改动。同一功能的实现和对应测试放在一批，独立模块或独立用途的改动各自提交。逐批核对暂存内容，按改动范围验证，提交标题使用 `type(scope): summary`，仓库级改动可省略 `scope`。已提交的内容沿用原有提交。
3. 推送前，先把授权范围内未提交的改动做成相应批次的 Git 提交，再把各批次推送到对应远程分支。用户同时指定合并目标时，按该指令合并。完成后确认远程包含各批次提交，汇报分支、提交及仍留在本地的改动和原因。

### 推送后回切 develop

1. 完成本轮推送后，执行 `git fetch origin --prune` 刷新远端状态，确认远端同名分支或已合入的目标分支包含当前模块分支的最新提交，再用 `git status --short --branch` 检查工作区。远端已核实且工作区干净时，执行 `git switch develop`，可以快进时用 `git merge --ff-only origin/develop` 更新本地 `develop`。远端验证或合并可以继续运行。
2. 用户要求留在模块分支、工作区仍有改动、分支仍有未推送提交或远端结果尚未核实时，保留当前分支并汇报状态。如果 Git 无法切换或快进，保留现场并说明原因。
3. 下次开始任务时按[本地分支与拉取](#本地分支与拉取)处理。模块分支是否可删除，按[模块分支清理](#模块分支清理)单独核对。

## 模块分支清理

- 清理前刷新远程状态，核对 `develop-<模块名>` 的最新改动已进入本次指定的目标分支。普通合并或快进可用 `git merge-base --is-ancestor` 验证。Squash 或 rebase 合并时，核对 GitHub 的已合并 PR、目标分支和 PR 合并时的源提交，确认分支合并后没有新增提交。
- 核对本地分支没有未推送的提交，也没有正在使用该分支的工作区或依赖该分支的开放 PR。搁置时间只用于提醒检查。长期保留 `main` 和 `develop`。
- PR 合并后由 GitHub 自动删除远程模块分支。直接合入 `develop` 的远程模块分支由[分支自动化](测试与验收.md#分支自动合并与发布)核对并清理。直接合入其他目标分支时，在确认远程提交已合入且没有开放 PR 依赖后清理。删除本地分支前另查工作区和未推送提交，最后刷新远程跟踪引用。

## Issue 与 AI 修复

### 提交 Issue

- 标题统一用 `【模块名】具体问题或需求`。选负责处理的业务模块，沿用项目里的名称，例如 `【获奖管理】统一导入预览未显示错误行号`、`【专家评审】评分列表增加进度筛选`。跨模块问题用主要业务模块，涉及的其他入口在正文列出。
- 一个 Issue 对应一个可独立验收的问题或需求。缺陷使用 GitHub 的「缺陷报告」表单，写清页面或接口、操作角色、复现步骤、实际结果和预期结果。功能需求写清使用场景和可验证的验收条件。截图和日志只附已脱敏的内容。
- AI 代拟或创建 Issue 时也采用上述格式。经授权创建后，使用 GitHub 返回的 Issue 链接继续任务。

### 交给 AI 处理

1. 提供 Issue 链接或本仓库的编号。AI 核对仓库、编号、开放状态、正文和相关评论，确认处理范围及验收条件。涉及角色或入口时，从[功能地图](../project/功能地图.md)查对应模块。
2. 按[日常提交](#日常提交)使用模块分支，按[改动范围](测试与验收.md#按改动验证)验证。结束时记录根因或需求、改动、实际验证结果，以及尚待验证的事项。
3. 经授权提交或开 PR 时，按下表引用 Issue。推送和合并沿用仓库授权及[分支自动化](测试与验收.md#分支自动合并与发布)流程。

可直接对 AI 说「请处理这个 Issue：`<Issue 链接>`。按仓库规则修改和验证，汇报实际结果，并在授权的提交或 PR 中关联该 Issue。」

### 关联与关闭

| 场景 | 写法与结果 |
| --- | --- |
| `develop` 模块 PR | 在 PR 正文写 `Refs #123`，让读者能打开对应 Issue。 |
| 部分完成或仍需人工验收 | 在提交正文写 `Refs #123`，在总结里记录剩余条件，Issue 保持开放。 |
| 已满足全部验收条件 | 在完成该 Issue 的提交正文中单独写一行 `Fixes #123`。每个完整解决的 Issue 各写一行。手动 squash 合并时，将关闭关键词保留在最终提交正文。 |
| 发布到 `main` | 核对 `main` 已包含对应修复，查看 Issue 关闭状态。若仍开放，先核对发布结果和最终提交正文。确需手动关闭时，在验收完成且已有关闭授权后执行，并附上提交或 PR 链接。 |

提交标题仍使用下文的 Conventional Commits 格式，例如 `fix(award-import): show invalid row numbers`。空一行后在正文添加 `Fixes #123`。

模块分支合入 `develop` 表示已集成。GitHub 在带关闭关键词的提交进入默认分支 `main` 时自动关闭 Issue。PR 正文里的关闭关键词仅对以默认分支为目标的 PR 生效。项目的自动发布可直接推进分支，因此关闭关键词放在随发布进入 `main` 的提交里。[GitHub 关闭关键词规则](https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/linking-a-pull-request-to-an-issue)

## 日常提交

按[本地分支与拉取](#本地分支与拉取)开始任务。切换分支时保留已有改动，若文件重叠导致 Git 拒绝切换，先核对冲突文件。按[提交与推送](#提交与推送)核对范围，附改动摘要和验证结果。

经用户授权推送同名远端分支。开模块 PR 时选择 `base=develop`、`head=develop-<模块名>`。检查最新提交的 CI 结果及合并冲突。
自动合并按候选提交执行。手动合并时按本次指令处理，并在合并前核对目标分支和当前提交的检查结果。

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
