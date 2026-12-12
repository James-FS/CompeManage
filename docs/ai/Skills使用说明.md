# CompeManage Skills 使用说明

项目 Skill 放在仓库的 `.agents/skills/`。每个目录中的 `SKILL.md` 说明适用场景和工作步骤。在 Codex 等开发助手中，可以在请求里直接点名 Skill，并提供页面、报错、方案或交接目标。

## 项目中的 Skills

| Skill | 作用 | 什么时候用 |
| --- | --- | --- |
| [`compemanage-trace`](../../.agents/skills/compemanage-trace/SKILL.md) | 从页面文字、报错或 API 路径找到 Vue 页面、前端请求、Gin 路由、后端处理函数及相关测试，并核对角色授权、记录范围和业务状态。 | 查某个按钮为什么不可用、某个学院为什么看不到一条记录，或某个附件下载请求在哪一层被拒绝。 |
| [`diagnosing-bugs`](../../.agents/skills/diagnosing-bugs/SKILL.md)（原 `diagnose`） | 为疑难缺陷或性能回退建立可重复的验证步骤，缩小复现条件，逐项验证根因，修复后重跑原始场景和相关回归用例。 | 缺陷偶发、涉及多个入口，或能找到相关代码但还无法证明根因。 |
| [`grilling`](../../.agents/skills/grilling/SKILL.md) | 查清事实，分轮确认关键决策和验收条件。 | 权限、历史数据或状态规则待定。 |
| [`compemanage-review`](../../.agents/skills/compemanage-review/SKILL.md) | 只读审查差异，按严重程度报告具体问题、触发条件和验证方法。 | 复核未提交改动、提交或 PR。 |
| [`handoff`](../../.agents/skills/handoff/SKILL.md) | 在系统临时目录生成脱敏交接文档，记录工作树、改动归属、授权、验证和待办。 | 换会话或交给其他开发者时显式调用。 |

原 `grill-me` 入口已合并到 `grilling`。支持技能调用的客户端可直接点名，例如 `$handoff`。未发现技能时可指定上表对应的 SKILL.md 路径。
| [`caveman`](../../.agents/skills/caveman/SKILL.md) | 用短句汇报，保留技术术语、代码和错误原文。启用后在当前会话持续生效，可用 `stop caveman` 恢复常规回复。 | 想快速看改动摘要、测试结果或任务进度时。 |

## 使用示例

- **定位问题**。用 `compemanage-trace` 查院级管理员的获奖导出下拉框从哪里取数据，并指出后端在哪一层决定赛事是否可见。
- **复现和修复**。用 `diagnosing-bugs` 排查某赛事导出的附件一与附件二记录对不上，先说明如何稳定复现，再用同一场景验证修复。
- **确认业务规则**。用 `grilling` 讨论赛事重新指派负责人后，历史获奖应由哪个学院导出。
- **审查代码**。用 `compemanage-review` 审查当前未提交改动，重点核对获奖列表和导出的数据范围。
- **交接验证**。用 `handoff` 给下一轮会话写一份交接文档，重点记录当前分支、已确认的导出口径、已运行的用例和剩余验证。

涉及代码修改和验证时，按仓库的[编码规范](../development/编码规范.md)和[测试与验收](../development/测试与验收.md)选择测试范围。遇到熟悉的页面报错或接口异常时，先查[缺陷修复经验](../knowledge/troubleshooting/README.md)的对应条目。
