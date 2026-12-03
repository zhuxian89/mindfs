# 项目修改范围

本仓库是 MindFS 的 fork。项目自行开发和维护的是 Cloud Relay 后端。

- 代码修改仅限 `cloud/` 下的 Relay 后端源码及其对应测试。
- 上游 MindFS 代码一律只读，包括 `server/`、`web/` 和各平台客户端。`server/internal/relay/` 属于上游节点端，同样只读。
- 排查问题时可以阅读上游代码。若根因在上游，指出具体位置和依据，只在 Relay 后端范围内实施修复。

## MindFS Relay 更新步骤

1. 将上游 `upstream/main` 合并到 fork 的 `main` 并推送，等待该提交的 GitHub Actions 工作流 `Build Relay image` 成功发布镜像。
2. 更新服务器部署文件，保留 `cloud/deploy/.env` 和本机 Compose 端口映射 `13005:8080`。
3. 从现有容器读取 Compose 项目名，在现有项目中执行升级。当前服务器的项目名为 `deploy`。

   ```bash
   cd /root/ai-projects/mindfs/cloud/deploy
   docker inspect --format '{{index .Config.Labels "com.docker.compose.project"}}' mindfs-relay
   export COMPOSE_PROJECT_NAME=deploy  # 使用上一步查到的项目名
   export COMPOSE_FILE=docker-compose.1panel.yml
   export RELAY_IMAGE=ghcr.io/zhuxian89/mindfs-relay:latest
   ./auto-upgrade.sh
   ```

4. 升级脚本会备份数据库、同步前端资产并验证服务。脚本成功后，在同一终端检查容器状态和本机 HTTP 端点。

   ```bash
   docker compose ps
   curl --fail --silent --show-error http://127.0.0.1:13005/healthz
   curl --fail --silent --show-error http://127.0.0.1:13005/readyz
   ```

5. 任一步失败时停下排查，保留现有数据卷。禁止执行 `docker compose down -v`。
