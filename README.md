# MeetingNow 2.1

[![CI](https://github.com/Chuan81/MeetingNow/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/Chuan81/MeetingNow/actions/workflows/ci.yml)
[![Backend coverage minimum 80%](https://img.shields.io/badge/backend%20coverage%20gate-80%25-147d72)](docs/testing.md)
[![Booking coverage minimum 90%](https://img.shields.io/badge/booking%20coverage%20gate-90%25-147d72)](docs/testing.md)

在日程上拖选会议时间，按人数、设备和空闲时段找房间。团队成员可从门牌扫码签到，管理员可以查看审批、近七天使用统计和操作审计。

[使用指南](docs/guide.md) · [Linux 部署](docs/deployment.md) · [OpenAPI](docs/openapi.yaml) · [接口说明](docs/api.md) · [测试](docs/testing.md) · [发布](docs/release.md)

![在日程上拖选时段并提交周期预约](docs/media/timeline.gif)

## Linux 快速部署

在已安装 Docker Engine 和 Compose v2 的 Linux 主机上运行以下命令。安装脚本会生成独立随机密钥、构建镜像并等待 MySQL、Go API 和 Nginx 通过健康检查。

```bash
git clone https://github.com/Chuan81/MeetingNow.git
cd MeetingNow
bash deploy/install.sh
```

默认仅监听 [127.0.0.1:8080](http://127.0.0.1:8080)。**空库首位注册用户自动成为管理员，请先完成注册，再配置外部访问。** 手机扫码和门牌应使用同一个可访问的 HTTPS 域名。升级、备份、恢复和裸机部署请看[部署手册](docs/deployment.md)。

## 2.1 浅色主题

点击登录页或顶栏的太阳按钮切换到浅色，点击月亮恢复深色。首次访问沿用深色。主题保存在当前浏览器，同一站点的标签页会同步切换。

![浅色主题下的会议室日程，使用模拟数据](docs/media/light-theme.png)

## 功能

- **工作台**　显示当前空闲、今日场次、待审批和时段占用率。管理员另有七天用量、热门时段和爽约估算。
- **日程**　点选或拖选空白时段。输入参会人数后，优先推荐能容纳参会者且有空档的较小房间。
- **每周预约**　共 2 或 3 次，包含首次。所有场次在同一事务中检查和写入，任一场冲突都会回滚。
- **会议室门牌**　显示当前状态、未来 24 小时安排和签到二维码，不展示会议主题或申请人。
- **实时更新**　WebSocket 推送变更提示，掉线后使用轮询。站内消息提示审批变化及临近会议，已通过的预约支持导出 ICS。
- **操作审计**　管理员按用户名、操作对象、请求方法和业务结果筛选预约与会议室写操作。

<details>
<summary>查看会议室筛选、签到与审批演示</summary>

动图使用本地构建和模拟数据。以下三段保留旧版导航布局。

![筛选会议室并预约](docs/media/reserve.gif)
### 会议签到

![确认签到](docs/media/checkin.gif)

### 管理员审批

![通过预约并筛选待审批申请](docs/media/review.gif)

</details>

## 使用流程

- 管理员新增会议室，设置容量、设备、审批要求和最短提前时间（至少 5 分钟）。
- 员工筛选会议室，查看当日占用情况，也可以按会议时长寻找下一个空闲时段。表单显示浏览器本地时间。
- 同一会议室的创建请求使用 MySQL 事务和行锁。待审批、已通过和已签到的有效预约占用时段，首尾相接的两场会议可以连续安排。
- 每位用户在每间会议室默认最多保有 3 条有效的待审批或已通过预约。管理员可通过、拒绝或撤销预约。
- 会议开始前后各 30 分钟内可以签到，会议结束后不可签到。查询预约列表时会更新过期和完成状态。

## 本地开发（PowerShell 示例）

建议使用 MySQL 8、Go 1.25+ 和 Node.js 24。先新建数据库，后端启动时自动创建或更新表结构。

```sql
CREATE DATABASE meetingnow CHARACTER SET utf8mb4;
```

在项目根目录打开 PowerShell，将连接串中的用户和密码替换为本机配置。以下随机密钥仅用于本地临时运行，重新生成会使旧登录失效。

```powershell
Set-Location backend
$env:MEETINGNOW_DATABASE_DSN = 'user:password@tcp(127.0.0.1:3306)/meetingnow?charset=utf8mb4&parseTime=true&loc=UTC'
$env:MEETINGNOW_JWT_SECRET = node -p "require('node:crypto').randomBytes(32).toString('hex')"
go run .
```

也可以在已忽略的 `backend/config/config.local.yaml` 设置 `database.dsn` 和 `jwt.secret`，环境变量优先。密钥至少 32 字节。默认端口 8080，可通过 `MEETINGNOW_SERVER_PORT` 修改。更换端口时同步调整前端代理。

另开终端运行前端，访问 Vite 输出的本地地址。

```powershell
Set-Location frontend
npm ci
npm run dev
```

**首次部署请在开放访问前注册管理员**。空数据库中的第一个账号自动成为管理员，之后注册的账号为员工。生产环境请持久化密钥，将 `/api` 反向代理到后端，并为前端路由配置回退到 `index.html`。

## 验证

在 `backend` 下运行 `go test ./...` 和 `go vet ./...`。未配置独立测试库时会跳过 MySQL 集成测试，详见[完整检查](docs/testing.md#完整检查)。在 `frontend` 下运行 `npm run build` 完成类型检查和打包。

端到端测试会写入数据。请使用连接全新临时数据库的本地后端，从项目根目录运行以下命令。

```powershell
node scripts/smoke.mjs http://127.0.0.1:8080/api --fresh-db
```

测试覆盖管理员与员工注册登录、并发冲突、审批权限、取消、签到和占用列表。每次运行都需要新的空库。
