# CompeManage 工作区指引

从当前任务的工作树根目录核对 Git 变更，在对应应用目录验证。按下表选入口，找不到时查[文档中心](docs/README.md)。用 `rg -n -F` 搜原文，只读相关章节、调用方和测试。合仓前的历史查相应旧仓库。

## 按任务定位

| 任务 | 首先查看 |
| --- | --- |
| 启动或部署 | [本地启动](README.md#本地快速启动) · [部署与运维](docs/development/部署与运维.md) |
| 修改代码 | [编码规范](docs/development/编码规范.md)及对应的[前端](docs/development/前端开发.md)或[后端](docs/development/后端开发.md)指南 |
| 只读咨询或审查 | 从指定文件、差异或[功能地图](docs/project/功能地图.md)定位实现，按问题追查调用方 |
| 纯文档修改 | 核对目标章节、引用方、链接和涉及的命令 |
| 判断角色授权、审核状态、数据范围和导出口径 | [角色与权限参考](docs/business/角色与权限参考.md) · [数据流转与权限速查](docs/business/数据流转与权限速查.md) |
| 遇到熟悉的错误 | 按报错、页面文字或 API 搜[排查案例](docs/knowledge/troubleshooting/)，再核对源码 |
| 创建或处理 Issue | 按[Issue 与 AI 修复](docs/development/Git与GitHub协作.md#issue-与-ai-修复)填写模块标题、核对验收条件、关联提交 |

跨端定位可用 [compemanage-trace](.agents/skills/compemanage-trace/SKILL.md)。从页面原文或请求路径查前端 `src/api/index.js`，再在后端 `routes/routes.go` 分别搜 Gin 路由组和组内路径。

## 实施与交付

- 修改后端表、列、索引或约束时，同步递增 `CompeManage_backend/database/schema.go` 的 `SchemaVersion`，追加新版本的建表摘要并运行 `TestSchemaVersionMatchesModels`，核对并发分支的版本号及旧库升级路径。按[数据库迁移](docs/development/后端开发.md#数据库迁移)验证升级和重复启动。

- 新增、调整功能或修复缺陷前先说明方案，完成后汇报行为变化、关键代码位置、实际验证和文档更新。遵循 [AI 开发流程](docs/ai/AI开发流程.md)。
- 按[改动范围选测](docs/development/测试与验收.md#按改动验证)，修改后重跑受影响用例。共用逻辑和跨端契约覆盖相关调用方。定向验证不足或用户、发布流程明确要求时才跑全量。纯文档只核对文档。
- 同批核对功能地图、模块说明、权限和验证入口，更新受影响内容。将可复用的缺陷经验按[收尾要求](docs/ai/AI开发流程.md#功能变更收尾)记录。

## Git 操作

- 新任务按[本地分支与拉取](docs/development/Git与GitHub协作.md#本地分支与拉取)检查状态、工作树和远端。其他任务占用当前目录时用[独立工作树](docs/development/Git与GitHub协作.md#并行开发)，继续任务回到原工作树。禁止切换、暂存或搁置其他任务的改动。
- 仅经授权推送。按[提交与推送](docs/development/Git与GitHub协作.md#提交与推送)核对范围和远端分支。`develop-*` 会自动排队集成，临时保存用 `wip/*`，等待审查用 `review/*`。
- 推送后[按工作树收尾](docs/development/Git与GitHub协作.md#推送后回切-develop)，删除分支前核对[清理条件](docs/development/Git与GitHub协作.md#模块分支清理)。

## 禁止过度防御性编程

- 遵循 KISS、YAGNI、Fail Fast 和契约式设计。先修根因，在系统边界校验外部输入，在内部信任类型和已建立的契约，契约失效时尽早显式失败。
- 避免重复校验和无依据的防御分支。仅在能处理、恢复或补充诊断信息时捕获异常，禁止静默失败或将失败伪装成成功。禁止未经明确需求引入兜底、重试、降级或兼容逻辑。
- 防御措施应有明确依据，并与实际风险相匹配。保留必要的安全、数据完整性和可靠性保障。详见[实现原则](docs/development/编码规范.md#禁止过度防御性编程)。
