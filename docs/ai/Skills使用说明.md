# CompeManage Skills 使用说明

项目 Skill 放在仓库的 `.agents/skills/`。每个目录中的 `SKILL.md` 说明适用场景和工作步骤。在 Codex 等开发助手中，可以在请求里直接点名 Skill，并提供页面、报错、方案或交接目标。

## 项目中的 Skills

| Skill | 作用 | 什么时候用 |
| --- | --- | --- |
| [`compemanage-trace`](../../.agents/skills/compemanage-trace/SKILL.md) | 从页面文字、报错或 API 路径找到 Vue 页面、前端请求、Gin 路由、后端处理函数及相关测试，并核对角色授权、记录范围和业务状态。 | 查某个按钮为什么不可用、某个学院为什么看不到一条记录，或某个附件下载请求在哪一层被拒绝。 |
| [`diagnosing-bugs`](../../.agents/skills/diagnosing-bugs/SKILL.md)（原 `diagnose`） | 为疑难缺陷或性能回退建立可重复的验证步骤，缩小复现条件，逐项验证根因，修复后重跑原始场景和相关回归用例。 | 缺陷偶发、涉及多个入口，或能找到相关代码但还无法证明根因。 |
| [`grill-me`](../../.agents/skills/grill-me/SKILL.md) | 发起方案讨论。助手先查清代码和文档能回答的事实，再分轮提出需要开发者决定的问题，并给出建议。 | 开始实现前，需要明确角色权限、历史数据口径、审核状态或验收条件。 |
| [`grilling`](../../.agents/skills/grilling/SKILL.md) | 执行 `grill-me` 的分轮访谈，先确定会影响后续问题的决定，再追问由此产生的边界情况。 | 日常从 `grill-me` 发起，由它调用 `grilling`。 |
| [`handoff`](../../.agents/skills/handoff/SKILL.md) | 把当前会话整理成带时间的 Markdown 交接文档，引用已有 Issue、提交和文件，记录待办并提醒接手者复核当前状态。交接文件默认写到系统临时目录，Windows 上为 `%TEMP%`。 | 要换会话继续开发、交给另一位开发者复核，或把长任务的一部分交给其他助手。 |
| [`caveman`](../../.agents/skills/caveman/SKILL.md) | 用短句汇报，保留技术术语、代码和错误原文。启用后在当前会话持续生效，可用 `stop caveman` 恢复常规回复。 | 想快速看改动摘要、测试结果或任务进度时。 |

## 使用示例

- **定位问题**。用 `compemanage-trace` 查院级管理员的获奖导出下拉框从哪里取数据，并指出后端在哪一层决定赛事是否可见。
- **复现和修复**。用 `diagnosing-bugs` 排查某赛事导出的附件一与附件二记录对不上，先说明如何稳定复现，再用同一场景验证修复。
- **确认业务规则**。用 `grill-me` 讨论赛事重新指派负责人后，历史获奖应由哪个学院导出。先核对现有规则，再列出需要我决定的事项。
- **交接验证**。用 `handoff` 给下一轮会话写一份交接文档，重点记录当前分支、已确认的导出口径、已运行的用例和剩余验证。

涉及代码修改和验证时，按仓库的[编码规范](../development/编码规范.md)和[测试与验收](../development/测试与验收.md)选择测试范围。遇到熟悉的页面报错或接口异常时，先查[缺陷修复经验](../knowledge/troubleshooting/README.md)的对应条目。
