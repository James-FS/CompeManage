# CompeManage 文档中心

[本地快速启动](../README.md#本地快速启动) · [项目概览](project/项目概览.md) · [系统架构](project/系统架构.md) · [功能地图](project/功能地图.md)

## 按问题查找

| 我想知道 | 阅读入口 |
| --- | --- |
| 这个角色能操作什么？ | [角色与权限参考](business/角色与权限参考.md)查默认授权和接口限制 |
| 这条记录谁能看、谁能审？ | [数据流转与权限速查](business/数据流转与权限速查.md)查归属、状态与导出口径 |
| 改动会影响哪些入口？ | 从[功能地图](project/功能地图.md)找调用方，再核对[编码规范](development/编码规范.md)中的接口契约 |
| 如何开发和验证？ | [前端开发](development/前端开发.md) · [后端开发](development/后端开发.md) · [测试与验收](development/测试与验收.md) |
| 如何排查故障？ | [按症状查案例](knowledge/troubleshooting/README.md) · [查请求日志](development/后端开发.md#按问题编号查请求日志) |
| 如何提交、发布和部署？ | [Git 与 GitHub 协作](development/Git与GitHub协作.md) · [自动发布](development/测试与验收.md#分支自动合并与发布) · [部署与运维](development/部署与运维.md) |
| 如何与 AI 协作？ | [工作区约束](../AGENTS.md) · [实施与交付](ai/AI开发流程.md) · [Skills 使用说明](ai/Skills使用说明.md) |

## 按业务查找

- 账号 · [登录与数据同步](business/modules/登录与数据同步.md) · [用户与权限管理](business/modules/用户与权限管理.md)
- 赛事 · [赛事申报与目录](business/modules/赛事申报与目录.md) · [报名与作品](business/modules/报名与作品.md) · [专家评审](business/modules/专家评审.md)
- 成果 · [获奖](business/modules/获奖.md) · [赛事总结](business/modules/赛事总结.md) · [数据汇总](business/modules/数据汇总.md)
- 公共服务 · [通知](business/modules/通知.md) · [附件](business/modules/附件.md)

## 历史与维护

[技术决策](knowledge/decisions/README.md)记录长期选择及影响。[2026 年获奖填报修改报告](archive/2026/获奖填报修改报告-2026-10-10.md)仅供追溯，现行业务以模块说明和当前实现为准。

- 每条详细规则只在对应主题维护，其他页面引用该章节。模块按操作入口、规则与范围、验证入口组织，按需补充关联模块。
- 功能变更时[同批更新说明](ai/AI开发流程.md#功能变更收尾)。排查案例保留症状、复现条件、根因、修复和验证，新案例同步更新症状索引。
- 日常变更由 Git、Issue 和 PR 记录。临时计划和会话交接留在任务中，值得长期保存的阶段报告按年份归档。
