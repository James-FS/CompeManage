# 学科竞赛管理系统（CompeManage）

CompeManage 面向高校的学生、教师、评审专家和竞赛管理人员，支持赛事申报、报名与作品提交、专家评审、获奖填报及统计上报。系统采用前后端分离架构，接入学校 CAS 统一身份认证和数据大厅。

[文档中心](docs/README.md) · [项目概览](docs/project/项目概览.md) · [部署与运维](docs/development/部署与运维.md)

## 本地快速启动

| 组件 | 开发环境 |
| --- | --- |
| 后端 | Go 1.26.11+、Gin、GORM，默认端口 `8080` |
| 前端 | Vue 3、Vite 7、Element Plus、Pinia，默认端口 `5219`。建议使用 Node.js `24.15.0` 或更新的 `24.x`，以满足当前锁文件中的依赖要求 |
| 数据库与缓存 | 开发 Docker Compose 提供 MySQL 8.0 和 Redis，宿主机默认端口分别为 `3306`、`16379` |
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

开发 Compose 使用独立的 `compemanage-mono-dev` 项目名。MySQL 数据写入新目录下的 `CompeManage_backend/mysql_data/`，Redis 使用该项目自己的数据卷。

已有开发环境请将后端 `.env` 中的 `REDIS_HOST` 设为 `127.0.0.1`、`REDIS_PORT` 设为 `16379`，避免连到 WSL 或旧项目的 Redis。开发 Compose 与本机后端共用这个端口变量，容器内仍用 `6379`。只更新 Redis 时，在后端目录运行 `docker compose up -d redis`，用 `docker compose port redis 6379` 核对映射，再重启后端。

也可以从项目根目录分别打开两个终端，手动启动。使用本机或已有的 MySQL 和 Redis 时，填写对应连接配置即可跳过 `docker compose up -d`。

**后端终端**

```bash
cd CompeManage_backend
docker compose up -d
go run main.go
```

首次启动或数据库结构版本升级时自动迁移，版本一致时跳过 AutoMigrate。旧库升级前先备份，手动复查和版本维护见[数据库迁移](docs/development/后端开发.md#数据库迁移)。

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

GitHub Actions 运行 Go 竞态测试、独立 MySQL 权限回归、前端单元测试、构建和两组模拟接口浏览器检查。推送时额外构建并扫描后端容器镜像，真实获奖导入的浏览器联调可手动运行。入口和报告位置见[测试与验收](docs/development/测试与验收.md#github-actions)。
