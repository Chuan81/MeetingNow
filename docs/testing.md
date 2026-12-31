# 后端测试

[返回首页](../README.md) · [查看 CI](https://github.com/Chuan81/MeetingNow/actions/workflows/ci.yml)

所有命令均从 `backend` 目录运行。建议使用 Go 1.25+、MySQL 8 和 Node.js 24。竞态检测需要支持 CGO 的工具链，Windows 上请确认 GCC 可用。

## 快速检查

```powershell
go test -count=1 ./...
go vet ./...
```

未设置 `MEETINGNOW_TEST_DSN` 时，测试会跳过依赖 MySQL 的用例。加上 `-v` 可查看跳过原因。此时的覆盖率只代表本机运行的部分。

## 完整检查

使用独立的本地 MySQL 测试实例，账号需能创建、迁移和删除临时数据库。连接串必须使用 127.0.0.1，末尾保留斜杠且不填库名。请将示例中的账号、密码和端口换成本机测试实例的值。

```powershell
$env:MEETINGNOW_TEST_DSN = 'tester:password@tcp(127.0.0.1:3306)/'
go test -count=1 -race '-coverpkg=./...' '-coverprofile=coverage.out' ./...
node ../scripts/coverage.mjs coverage.out
go tool cover '-func=coverage.out'
```

每个调用 `newSuite` 的测试使用随机命名的 `meetingnow_test_*` 数据库，通过正式迁移逻辑建表。测试结束后关闭连接池并删除本次创建的数据库。测试不读取应用连接串。若进程被强制终止，需在测试实例上核对残留数据库。

CI 会启动临时 MySQL 8、运行静态检查和竞态检测，并将覆盖率报告保存为 `backend-coverage`，保留 14 天。覆盖率按语句数计算，同一代码块被多个测试包执行时只计一次。后端整体低于 80% 或 `api/booking_handler.go` 低于 90% 时检查失败。

## 并发回归与性能基准

```powershell
go test -race -count=10 -shuffle=on -run 'TestConcurrent|TestBookingInsertRollback' ./api
go test -run '^$' -bench . -benchmem -cpu=4 ./api ./utils
```

- 8 个用户抢同一时段，断言仅一个请求成功，并核对实际落库记录。
- 同一用户同时提交 8 个相邻时段，断言只有 3 条成功且与返回结果一致。
- 审批与拒绝、签到与撤销各自竞争，核对最终状态与胜出操作相符。
- 在插入后注入错误，确认事务回滚且原时段可以重试。
- 基准测试衡量并发查询会议室占用情况、JWT 签发和解析。HTTP 请求通过 httptest 在进程内执行，不包含公网传输耗时。

共享测试环境使用应用的全局配置和连接池。请勿给这些顶层测试加 `t.Parallel()`。同一测试内部可以并发向路由发起请求。

## Linux 容器及浏览器回归

CI 的 compose 任务在全新卷上执行安装脚本，通过 Nginx 打开实际生产页面并连接 MySQL。两个浏览器会话分别验证管理员与员工视图，覆盖门牌二维码显示、扫码链接回跳、WebSocket 变更、签到、时间轴拖选、周期预约、日历导出和操作审计。最后执行备份和恢复，核对预约总数。

本地仅可对**全新可丢弃**的测试实例执行以下命令。测试会创建首位管理员，使用随机密码。请勿用于实际部署。Linux 需要本机 Chrome，Windows 使用 Edge。此命令不自动执行恢复。

```bash
cd frontend
npm ci
node e2e.mjs http://127.0.0.1:8080 --fresh-db
```
