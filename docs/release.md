# 发布 MeetingNow

推送以 `v` 开头的 Git 标签（如 `v2.0.0`）会触发 [Release 工作流](../.github/workflows/release.yml)。标签也用作镜像版本，最多 128 个字符，只能包含英文字母、数字、点、下划线和连字符。工作流不更新 `latest` 镜像标签。

## 发布前检查

- 确认待发布提交已通过 CI，并包含 `deploy/frontend.Dockerfile` 和 `deploy/backend.Dockerfile`。两者都以仓库根目录为构建上下文，需支持 Linux amd64 和 arm64。
- 确认仓库允许工作流使用 `GITHUB_TOKEN` 写入 Packages 和创建 Release。已有的 GHCR 包需授予该仓库写入权限。
- 选用尚未发布的版本号。确认准备好对外发布后，再为目标提交创建并推送标签。

## 下载与校验

工作流使用 Go 1.25 交叉编译后端（关闭 CGO），使用 Node.js 24 构建前端。两个多架构镜像都推送成功后，工作流会复核校验和并创建 GitHub Release，自动生成发布说明。

| 附件 | 用途 |
| --- | --- |
| `meetingnow-linux-amd64` | Linux x86-64 后端 |
| `meetingnow-linux-arm64` | Linux ARM64 后端 |
| `meetingnow-frontend.tar.gz` | 含 `dist/` 目录的前端静态资源 |
| `SHA256SUMS` | 以上三个文件的 SHA-256 校验和 |

将四个附件下载到同一目录，在 Linux 上执行以下命令。确认三项校验均通过后再使用文件。

```sh
sha256sum -c SHA256SUMS
```

按服务器架构选择后端文件并赋予执行权限，例如 `chmod +x meetingnow-linux-amd64`。在空目录中运行 `tar -xzf meetingnow-frontend.tar.gz`，将解出的 `dist/` 作为静态站点根目录。

## GHCR 镜像

镜像名中的仓库所有者和仓库名均转为小写，版本保留原始标签。以 `Chuan81/MeetingNow` 的 `v2.0.0` 为例，Docker 会自动选择对应平台。

```sh
docker pull ghcr.io/chuan81/meetingnow-frontend:v2.0.0
docker pull ghcr.io/chuan81/meetingnow-backend:v2.0.0
```

若发布中途失败，部分镜像可能已推送。重试前先检查 Actions 日志、GHCR 版本和 GitHub Release 附件，避免重复创建同名 Release。
