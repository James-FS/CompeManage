# 后端脚本

历史数据处理见 [2026 年四组获奖修复与回滚](award_history_2026/README.md)。该脚本只在显式执行时更新数据。

## 测试脚本

命令从 `CompeManage_backend/` 执行。先按[后端开发](../../docs/development/后端开发.md#本地启动)启动独立测试实例，确认脚本中的目标地址、账号和请求路径与测试环境一致。

| 文件 | 用途 |
| --- | --- |
| [stress-test.js](stress-test.js) | 使用 `TEST_TOKEN` 运行带认证的 k6 读接口用例 |
| [auth-stress-test.js](auth-stress-test.js) | k6 登录与认证后接口用例 |
| [smoke-login.ps1](smoke-login.ps1) | 本地登录及会话冒烟检查 |

```powershell
$env:TEST_TOKEN = '测试环境的访问令牌'
k6 run scripts/stress-test.js
```

负载测试前安装 k6。结果重点看 `http_req_duration`、`http_req_failed` 和 `iteration_duration`。其他自动化测试入口见[测试与验收](../../docs/development/测试与验收.md)。
