# 学科竞赛管理系统（CompeManage）

CompeManage 面向高校的学生、教师、评审专家和竞赛管理人员，支持赛事申报、报名与作品提交、专家评审、获奖填报及统计上报。系统采用前后端分离架构，接入学校 CAS 统一身份认证和数据大厅。

## 本地快速启动

| 组件 | 开发环境 |
| --- | --- |
| 后端 | Go 1.26.11+、Gin、GORM，默认端口 `8080` |
| 前端 | Vue 3、Vite 7、Element Plus、Pinia，默认端口 `5219`。建议使用 Node.js `24.15.0` 或更新的 `24.x`，以满足当前锁文件中的依赖要求 |
| 数据库与缓存 | 开发 Docker Compose 提供 MySQL 8.0 和 Redis，默认端口分别为 `3306`、`6379` |
| Windows 启动脚本 | PowerShell 7（`pwsh`）和 Docker Desktop |

### 1. 准备配置和前端依赖

从项目根目录运行以下 PowerShell 命令。已有本地配置时，直接核对配置值。

```powershell
if (-not (Test-Path CompeManage_backend/.env)) {
    Copy-Item CompeManage_backend/.env.example CompeManage_backend/.env
}
if (-not (Test-Path CompeManage_backend/config/config-dev.yaml)) {
    Copy-Item CompeManage_backend/config/config-dev.example.yaml CompeManage_backend/config/config-dev.yaml
}
Set-Location CompeManage_frontend/CompeManage
npm ci
```

使用 Bash 时，可以用 `cp -n` 将两个模板分别复制至对应路径，再进入 `CompeManage_frontend/CompeManage` 运行 `npm ci`。

- 后端从自身工作目录读取 `.env` 和 `config/config-dev.yaml`。已经设置的系统环境变量优先于 `.env`，绑定的环境变量优先于 YAML。`APP_ENV=development` 选择开发配置，已设置 `ENV` 时优先使用 `ENV`。
- 使用开发 Compose 新建 MySQL 时，将 `.env` 中的 `DB_PASSWORD` 设为 Compose 中的 `MYSQL_ROOT_PASSWORD`，并为 `JWT_SECRET` 生成随机密钥。如果调整 MySQL 宿主端口，在 `.env` 中将 `MYSQL_PORT`（Compose 端口映射）和 `DB_PORT`（后端连接端口）设为同一个值。
- 接入学校服务时，按实际环境填写 CAS 和数据大厅配置。使用本地账号登录时，可以先完成应用和数据库的联调。

### 2. 启动前后端

在 Windows 上，回到项目根目录，双击 `start-dev.bat`，或运行以下命令。

```powershell
pwsh -File ./start-dev.ps1
```

脚本会启动 MySQL 和 Redis，等待端口可连接，再分别打开前端和后端终端。停止应用时，在两个终端各按一次 `Ctrl+C`。需要停止数据库和缓存时，在后端目录运行 `docker compose stop`。

开发 Compose 使用独立的 `compemanage-mono-dev` 项目名。MySQL 数据写入新目录下的 `CompeManage_backend/mysql_data/`，Redis 使用该项目自己的数据卷。若旧版服务仍占用默认端口，请在启动前释放对应端口。

也可以从项目根目录分别打开两个终端，手动启动。使用本机或已有的 MySQL 和 Redis 时，填写对应连接配置即可跳过 `docker compose up -d`。

**后端终端**

```bash
cd CompeManage_backend
docker compose up -d
go run main.go
```

**前端终端**

```bash
cd CompeManage_frontend/CompeManage
npm run dev -- --strictPort
```

### 3. 检查服务并登录

- 打开[登录页](http://localhost:5219/#/login)。Vite 将 `/api` 请求代理到 `http://localhost:8080`。
- 访问[后端健康检查](http://localhost:8080/health)，确认响应中的 `data.status` 为 `ok`。如果后端启动时报数据库连接错误，可在后端目录用 `docker compose ps` 和 `docker compose logs mysql-db` 检查 MySQL 是否已完成初始化。
- 登录页默认显示「统一身份认证登录」。点击「管理员账号登录」可以展开密码表单，使用本地数据库中的账号登录。
- 首次启动会迁移数据表并初始化角色、权限和学院。新环境需由部署人员为已有账号分配首个 `school_admin` 角色。使用密码登录的账号还需配置有效的 bcrypt 密码哈希。

## 主要业务

| 模块 | 支持的操作 |
| --- | --- |
| 赛事目录与申报 | 查看赛事目录、维护赛事和举办年份、批量导入赛事。赛事申报可保存草稿、提交、撤回和审核，通过后进入正式赛事目录。 |
| 报名与作品 | 配置报名与作品提交时间、个人或团队要求、赛道和材料。学生报名、维护团队与指导教师信息，报名通过后可在规定时间内提交作品。管理人员审核报名并查阅作品。 |
| 专家评审 | 管理人员分配任务、跟踪进度并确认结果。评审人对分配给自己的作品评分和填写评语。确认结果后可生成获奖名单。 |
| 获奖填报与审核 | 支持按赛事导入获奖名单，也支持用一份 Excel 导入多个赛事。学生可申报获奖、查看审核状态和驳回原因并重新提交。指导教师可查看本人指导的获奖项目，并在业务允许时提交更正。 |
| 获奖导出与上报 | 可按赛事年份导出附件一（获奖项目）、附件二（获奖学生）和汇总上报表，数据按当前账号及报表口径过滤。 |
| 通知、总结与统计 | 支持通知发布与撤回、赛事总结草稿与归档，以及赛事、报名、获奖和总结数据统计。 |
| 用户、权限与附件 | 校级管理员可分配用户角色和院级管理员的管理学院。报名、作品和获奖证明等附件通过受控接口访问。 |

「统一导入获奖名单」按当前赛事年份匹配 Excel 中的完整赛事名称，在预览中处理同名赛事和校验错误。重复记录会跳过，失败行可导出修正后重交。每次最多 5000 行，请求大小上限为 20 MB。 [统一获奖导入实现说明](CompeManage_backend/docs/统一获奖导入实现说明-2026-10-29.md)

## 角色与数据范围

每个账号最多关联一个授权角色，学生、教职工等人员身份单独记录。院级管理员审核申报按项目来源学院，管理正式赛事按赛事所属单位。赛事负责人主要按指派关系访问记录。

查七种角色的完整授权和接口限制，见[角色与权限参考](docs/角色与权限参考.md)。查业务流转、审核状态和导出口径，见[数据流转与权限速查](docs/数据流转与权限速查.md)。

## 接口与目录

- `POST /api/login` 处理密码登录，`GET /api/cas/login` 和 `GET /api/cas/callback` 处理统一身份认证。受保护的请求使用 `Authorization: Bearer <token>`。
- 业务 API 使用 `/api` 前缀。文件下载和预览使用 `GET /api/file/download/:type/:filename`，由后端检查业务关联。

| 目录 | 内容 |
| --- | --- |
| `CompeManage_backend/` | API、业务控制器、数据库迁移、权限初始化、数据同步和部署配置。 |
| `CompeManage_frontend/CompeManage/` | Vue 应用、Vitest 单元测试和 Playwright 端到端测试。 |
| `docs/` | 功能地图、角色权限、模块说明和测试验收。 |

## 测试与构建

在对应应用目录执行命令。前端构建输出到 `CompeManage_frontend/CompeManage/dist/`。

| 目录 | 命令 | 用途 |
| --- | --- | --- |
| 后端 | `go test ./...` | 运行 Go 测试 |
| 后端 | `go vet ./...` | 运行 Go 静态检查 |
| 前端 | `npm run test:unit` | 运行 Vitest 单元测试 |
| 前端 | `npm run build` | 构建前端静态文件 |
| 前端 | `npm run test` | 运行 Playwright 端到端测试 |

默认 Playwright 配置使用 Chromium 和 Vite preview。首次运行前，在前端目录执行 `npx playwright install chromium` 和 `npm run build`。准备独立的测试后端、测试数据库和用例所需账号，并为 preview 保留 `5219` 端口。端到端测试会向数据库写入业务数据。

GitHub Actions 运行 Go 竞态测试、独立 MySQL 权限回归、前端单元测试、构建和两组模拟接口浏览器检查。推送时额外构建并扫描后端容器镜像，真实获奖导入的浏览器联调可手动运行。入口和报告位置见[测试与验收](docs/测试与验收.md#github-actions)。

## 生产部署与数据库升级

合仓后的 CI 负责验证本次构建。发布镜像和切换服务器部署按下方步骤单独执行。

1. 在后端目录将 `docker-compose.prod.example.yml` 和 `config/config-prod.example.yaml` 分别复制为 `docker-compose.prod.yml` 和 `config/config-prod.yaml`。填入部署环境的数据库密码、JWT 密钥、CAS 配置和数据大厅凭据，并核对生产 Compose 的后端镜像。
2. 在后端目录运行 `docker compose -f docker-compose.prod.yml up -d`。该配置启动后端、MySQL 和 Redis。构建前端后，由 Nginx 等 Web 服务提供 `dist/`，将同域的 `/api/` 请求转发到后端。CAS 回调地址应与对外访问地址一致。
3. 部署配置将后端 `./static` 挂载到容器的 `/app/static` 持久化上传文件。已有容器首次使用该挂载前，先将旧容器的 `/app/static` 内容复制到宿主机对应目录。
4. 旧库升级前先备份数据库。升级到单角色模型时，在启动新版本应用前运行 `go run ./cmd/user_role_migrate --mode dry-run` 检查迁移报告。实际迁移和校验按[后端 README](CompeManage_backend/README.md#数据库迁移)执行。

后端每 5 分钟更新赛事状态，每 6 小时同步本科生、教职工、学院和部门数据。数据同步依赖学校网络与数据大厅凭据，研究生同步目前暂停。

## 相关文档

- [功能地图与模块文档](docs/功能地图.md)
- [角色与权限参考](docs/角色与权限参考.md)
- [数据流转与权限速查](docs/数据流转与权限速查.md)
- [测试与验收](docs/测试与验收.md)
- [后端 README](CompeManage_backend/README.md)
- [前端 README](CompeManage_frontend/README.md)
