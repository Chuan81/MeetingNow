# Linux 上部署 MeetingNow

[返回首页](../README.md) · [使用指南](guide.md) · [接口](api.md)

**空库的第一个注册账号自动成为管理员。请先保持回环绑定，完成注册并确认管理员身份后，再开放访问。** 首次启动期间不要提前配置公网反代或隧道共享。

## 首次启动

在装有 Docker Engine、Docker Compose v2（支持 `up --wait`）、Bash、OpenSSL、gzip、awk 和 GNU coreutils 的 Linux 主机上，从仓库根目录执行以下命令。构建需要访问镜像仓库、Go 和 npm 依赖源。主机无需安装 Go、Node.js 或 MySQL。

```bash
bash deploy/init-env.sh
docker compose --env-file .env config --quiet
docker compose --env-file .env up -d --build
docker compose --env-file .env ps
```

初始化脚本根据 `.env.example` 生成权限为 600 的 `.env`，为 MySQL root、应用账号和 JWT 分别生成 32 字节随机值，已有文件时拒绝覆盖。也可手动复制模板并用三次独立的 `openssl rand -hex 32` 填满空值。检查当前 Shell 是否设置了同名变量，它们会覆盖文件中的值。不要提交密钥、备份或公开完整的 Compose 配置输出。

等待三个服务均为 `healthy`，再执行以下检查。

```bash
curl -fsS http://127.0.0.1:8080/api/health
```

本机浏览器打开 <http://127.0.0.1:8080>。远程主机可在自己电脑运行 `ssh -N -L 18080:127.0.0.1:8080 user@server`，访问 <http://127.0.0.1:18080>。立即注册管理员并验证管理页面可访问。后续注册默认为员工。

## 服务与对外访问

- 仅 frontend 发布端口，默认 `127.0.0.1:8080`。端口冲突时修改 `.env` 的 `HTTP_PORT`，重新执行启动命令并同步调整访问地址。修改 `BIND_ADDRESS` 为非回环地址会扩大访问范围。
- Nginx 提供静态文件，支持直接刷新 `/overview` 等前端路由。同域 `/api/` 原样转发给 `backend:8080`，包括 `/api/events` 的 WebSocket 升级。推荐保持回环绑定，由宿主机 HTTPS 反向代理转发全站到该端口，保留原始 Host，使用 HTTP/1.1 并传递 Upgrade、Connection 请求头，适当延长空闲超时。登录后可在浏览器网络面板检查事件连接是否返回 101。
- MySQL 8.4 仅在 Compose 网络中提供服务。应用账号在 meetingnow 库中执行自动迁移，DSN 包含 `parseTime=true&loc=UTC`。后端和 Nginx 使用非 root 用户和只读根文件系统。
- 数据库健康检查使用应用账号执行 `SELECT 1`。后端 `GET /api/health` 正常返回 200，不可用返回 503。前端同时检查首页和代理后的健康接口。启动按数据库、后端、前端顺序等待健康。异常时运行 `docker compose --env-file .env logs --tail=100 db backend frontend`，分享日志前删除敏感信息。

## 持久化与升级

MySQL 数据保存在命名卷 `mysql_data`，实际卷名带 Compose 项目前缀。固定部署目录和项目名，避免切换到新卷。`docker compose --env-file .env down` 保留数据，**加上 `-v` 会删除卷**。旧卷上的数据库密码不会因修改 `.env` 而更新，轮换时需同步修改数据库账号。轮换 JWT 密钥会使现有令牌失效。

升级前先备份，再更新代码并重新执行 `docker compose --env-file .env up -d --build`。确认健康状态和登录功能。

## 备份与恢复

```bash
bash deploy/backup.sh
```

数据库运行时可在线备份。脚本使用容器内的 mysqldump 以单事务导出应用库，避免与表结构迁移同时执行。成功后打印 `backups/` 下的压缩文件路径。将备份和 `.env` 分别加密保存到异机，定期在隔离环境演练恢复。备份不包含 MySQL 系统账号或密钥。

**恢复会停服并删除重建整个 meetingnow 库。** 仅使用可信的本脚本备份。先关闭外部入口，确认项目、备份时间和可用磁盘空间。新主机先准备好 `.env` 和对应版本的代码。将下面的文件名替换为实际路径。

```bash
bash deploy/restore.sh --confirm backups/meetingnow-YYYYMMDDTHHMMSSZ-XXXXXXXX.sql.gz
```

脚本检查压缩流及首尾标记，等待数据库可用，停止前后端并自动备份当前库。预备份失败时不会清库。导入成功后重新启动并等待健康。核对管理员登录、会议室和预约记录后再开放入口。

导入失败可能留下部分数据。保持入口关闭，检查日志和剩余空间，保留原始备份及首次恢复前打印的预备份。排除故障后用同一命令指定原备份重试，或指定首次预备份回滚。若恢复的是空库，重新执行首次管理员注册流程。

## 手动部署（不使用 Compose）

1. 准备 MySQL 8 数据库。升级旧实例前备份数据库，在副本上验证迁移。应用启动时会调用 GORM AutoMigrate，首次启动账号需要相应建表与修改表结构权限。
2. 按下表配置后端。在 `backend` 运行 `go mod download` 和 `go build -o meetingnow .`，启动编译产物。使用 YAML 时保持工作目录为 backend。
3. 在 `frontend` 运行 `npm ci`、`npm run build`，将 `dist` 的内容部署到静态站点根目录。
4. 将同域 `/api/` 原路径转发到后端。首次使用空库时，先在受控环境注册管理员，再开放访问。使用第二个普通账号确认没有审批入口。

## 后端配置

环境变量优先于 `backend/config/config.local.yaml`，后者覆盖 `backend/config/config.yaml`。请勿提交本地配置。旧版升级后替换过去写入仓库的数据库密码和签名密钥。

| 环境变量 | YAML 路径 | 配置说明 |
| --- | --- | --- |
| MEETINGNOW_DATABASE_DSN | database.dsn | 必填，包含库名。建议使用 `parseTime=true&loc=UTC`，旧库应先核对历史时间的时区。 |
| MEETINGNOW_JWT_SECRET | jwt.secret | 至少 32 字节，使用随机生成且可持久化的密钥，多实例保持一致。 |
| MEETINGNOW_SERVER_PORT | server.port | 默认 8080，范围 1 到 65535。 |
| 仅 YAML | jwt.expire_hours | 默认 24 小时，正整数。 |

## 同域代理示例

放在已有 HTTPS 站点的 Nginx server 块中，按机器环境调整静态目录和端口。后端默认监听所有接口，请通过网络访问规则限制直连。

```nginx
root /srv/meetingnow/dist;
location /api/ {
    proxy_pass http://127.0.0.1:8080;
    proxy_http_version 1.1;
    proxy_set_header Upgrade $http_upgrade;
    proxy_set_header Connection "upgrade";
    proxy_read_timeout 1h;
    proxy_set_header Host $http_host;
    proxy_set_header X-Forwarded-Proto $scheme;
}
location / {
    try_files $uri $uri/ /index.html;
}
```

## 验收与恢复

- 直接刷新 `/my/bookings` 应能载入应用。若返回 404，检查首页回退规则。
- 未登录访问 `/api/rooms` 应收到 JSON 且业务码为 401。若收到 HTML，检查代理匹配顺序。
- 检查登录、建房、两人争抢同一时段、审批和签到。自动验证方法见[首页验证步骤](../README.md#验证)。冒烟测试只适用于全新临时库。
- 回滚时停止写入，保留故障现场的数据库副本，恢复同一发布批次的前端、后端和配置。若表结构不兼容，先在隔离环境验证备份恢复及增量数据处理，再切换流量。

## 2.0 运维

首次部署可直接运行 `bash deploy/install.sh`。在干净的 main 分支上运行 `bash deploy/update.sh` 会拉取 origin/main，检查能否快进，完成备份后快进并重建服务。请另行保存密钥。升级前确认旧库的时间字段与 DSN 时区一致。

启动时按 `schema_migrations` 中的版本记录执行迁移。版本 1 建立原有用户、房间、预约结构，版本 2 新增审计表和日程复合索引。升级大表时预留维护窗口，先启动一个后端实例完成迁移。WebSocket 的变更通知只在当前进程广播，默认部署使用单个后端实例。

### 启用每日备份

可选的 systemd 定时器默认在本机时间 03:00 运行，关机错过后会补跑。以下示例假定部署目录为 `/opt/MeetingNow` 且只有受信任的运维人员能修改其中的脚本和配置。若路径不同，先修改 service 文件的 WorkingDirectory 和 ExecStart。备份不会自动删除，请按容量和保留策略归档。

```bash
sudo install -m 0644 deploy/meetingnow-backup.{service,timer} /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now meetingnow-backup.timer
sudo systemctl start meetingnow-backup.service
sudo systemctl list-timers meetingnow-backup.timer
```

### 裸机 API 常驻服务

如使用上面的手动部署方式，可选用 `deploy/meetingnow.service`。先创建无登录权限的 meetingnow 系统用户和同名组，将二进制放到 `/opt/MeetingNow/backend/meetingnow`，确保服务用户可以读取并执行。将后端环境变量写入仅 root 可读的 `/etc/meetingnow/backend.env`，每行一项，使用 `KEY=value` 格式。该文件和 Compose 的 .env 用途不同。

```bash
sudo install -m 0644 deploy/meetingnow.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now meetingnow.service
sudo systemctl status meetingnow.service
```
