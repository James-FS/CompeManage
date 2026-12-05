# CompeManage 工作区指引

- 从仓库根目录查看 Git 变更。只改一端时，从对应的[后端指引](CompeManage_backend/AGENTS.md)或[前端指引](CompeManage_frontend/AGENTS.md)开始，在对应应用目录验证。
- 按功能找页面、接口、处理函数或测试，先看[功能地图](docs/功能地图.md)。查全部角色、默认授权和接口限制，先看[角色与权限参考](docs/角色与权限参考.md)。
- 涉及跨端定位、角色授权或记录可见性时，可使用仓库 Skill [compemanage-trace](.agents/skills/compemanage-trace/SKILL.md)。
- 跨端问题从页面文字或报错中的接口路径开始。前端在 `CompeManage_frontend/CompeManage/src/api/index.js` 查完整路径。后端在 `CompeManage_backend/routes/routes.go` 先按 `/api/<模块>` 找路由组，再搜组内路径，因为 Gin 把两段分开注册。
- 用 `rg -n -F` 在指定文件或目录搜原文，只读命中位置和直接相关的调用、测试。需要还原合仓前的改动时，查阅相应的前端或后端旧仓库。
- 启动和部署查[项目 README](README.md)的对应小节。角色、审核状态和导出口径查[数据流转与权限速查](docs/数据流转与权限速查.md)的对应小节。

## AI 修改代码与提交 GitHub

- 修改代码前，在原项目目录检查 Git 状态和当前分支，按最新的 `origin/develop` 就地新建并切换到 `develop-<模块名>`。例如 `git switch -c develop-registration origin/develop`，或 `git checkout -b develop-registration origin/develop`。用户为当前任务指定分支时，按用户指定的分支执行。
- 同一任务沿用已建分支。同名分支用于其他任务时，取能区分模块的名称。保留工作区内已有改动，Git 因文件重叠拒绝切换时，报告受影响的文件。远端尚无 `develop` 时，先说明缺少开发基线及需从哪次提交建立。
- 提交前核对差异和相关测试，只暂存本任务的文件。提交和推送都使用对应的 `develop-<模块名>` 分支。收到提交指令时完成本地提交，收到推送、开 PR 或合并指令时执行对应的远端操作。
- 提交标题使用 `type(scope): summary`，跨模块且无单一范围时用 `type: summary`。模块 PR 的标题和 squash 提交沿用[提交消息规范](docs/GitHub协作规则.md#提交消息规范)。
- 模块 PR 的目标分支是 `develop`。看 CI 时核对 PR 当前提交的结果，失败或冲突时先处理原因。`develop` 到 `main` 使用独立发布 PR。具体流程与自动化方案见 [GitHub 协作规则](docs/GitHub协作规则.md)。
