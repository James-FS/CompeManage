# CompeManage 工作区指引

- 从仓库根目录查看 Git 变更。只改一端时，从对应的[后端指引](CompeManage_backend/AGENTS.md)或[前端指引](CompeManage_frontend/AGENTS.md)开始，在对应应用目录验证。
- 跨端问题从页面文字或报错中的接口路径开始。前端在 `CompeManage_frontend/CompeManage/src/api/index.js` 查完整路径。后端在 `CompeManage_backend/routes/routes.go` 先按 `/api/<模块>` 找路由组，再搜组内路径，因为 Gin 把两段分开注册。
- 用 `rg -n -F` 在指定文件或目录搜原文，只读命中位置和直接相关的调用、测试。需要还原合仓前的改动时，查阅 [README](README.md#合仓基线) 中记录的旧仓库。
- 启动和部署查[项目 README](README.md)的对应小节。角色、审核状态和导出口径查[数据流转与权限速查](docs/数据流转与权限速查.md)的对应小节。
