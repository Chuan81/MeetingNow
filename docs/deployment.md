# 部署与维护

[返回首页](../README.md) · [使用指南](guide.md) · [接口](api.md)

## 启动顺序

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
    proxy_set_header Host $host;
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
