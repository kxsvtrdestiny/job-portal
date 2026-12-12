# 青程 · 校园求职平台

[架构与数据流](docs/design.md) · [接口](docs/api.md) · [33 秒浏览器录屏](docs/demo/walkthrough.mp4) · [截图](docs/demo)

学生确认简历后才能投递。HR 可管理岗位、查阅投递快照、按需发起 AI 匹配。录屏使用虚构数据和本地模拟模型，展示从注册到下架的流程。真实模型需单独配置。

## 准备

以下使用 Linux 或 WSL Bash，从仓库根目录开始。需要 Go 1.24.6+、Node.js 22.12+ 和 npm、Docker Engine + Compose v2、OpenSSL。生成代码另需 protoc 3.21+，仓库已含生成结果。测试脚本使用 Python 3.12。

```bash
cd week07/job-portal
go mod download
go mod verify
go mod vendor
go build ./...
go test ./...
(cd frontend && npm ci && npm run build)
bash scripts/local.sh
chmod 755 migrations
chmod 644 migrations/001_init.sql
docker compose up -d --wait db storage
docker compose exec -T db psql -U postgres -v ON_ERROR_STOP=1 < migrations/001_init.sql
docker compose exec -T db psql -U postgres -v ON_ERROR_STOP=1 < scripts/seed.sql
```

首次执行 local.sh 生成权限受限的 .env，已有文件时拒绝覆盖。也可用 `cp -n .env.example .env` 后手填。后续启动沿用原文件，数据卷密码与初始化时一致。Compose 在本地 5432 创建 postgres 库，首次挂载迁移自动建表。RustFS 提供 S3，端口 9000。logic 启动时检查并创建私有桶，需具备建桶及读写删除对象权限。seed 创建一个不可登录的演示 HR 和开放岗位。请另注册 HR 测试管理流程。

- 本地 logic 使用 DATABASE_URL、S3_ENDPOINT（含协议）、S3_ACCESS_KEY、S3_SECRET_KEY、S3_BUCKET、LOGIC_ADDR。Compose 用 POSTGRES_PASSWORD 和服务名构造数据库连接，覆盖存储及监听地址。
- 在 .env 填写 MODEL_URL（完整的 HTTPS chat/completions 地址）、MODEL_KEY、MODEL_NAME 后重启本地 logic 或执行 `docker compose up -d logic`。模型需支持 JSON 对象输出。缺失时分析显示失败，其他功能可用。使用虚构简历测试。
- web 使用 LOGIC_ADDR、WEB_ADDR、SESSION_KEY（至少 32 字节）。前端仅访问同源 /api，不读取密钥。手填 .env 时使用兼容 Bash 与 Compose 的引号，勿提交真实配置。

## 独立开发

三个终端从仓库根目录分别执行，保留数据库与对象存储。解析子进程依赖 Linux 的 /proc/self/exe。

```bash
cd week07/job-portal
set -a; source .env; set +a
go run ./logic-service
```
```bash
cd week07/job-portal
source .env
SESSION_KEY="$SESSION_KEY" WEB_ADDR="$WEB_ADDR" LOGIC_ADDR="$LOGIC_ADDR" go run ./web
```
```bash
cd week07/job-portal/frontend
npm run dev
```

浏览器访问 http://localhost:5173，Vite 代理到 8080，web 通过 50051 调用 logic。用两个独立标签页分别注册 HR 和学生。新建岗位后还需点击上架。简历推荐每行使用「姓名：」「联系方式：」「教育经历：」「项目经历：」「技能：」等标题；上传后须人工核对。扫描件请手填。

## 镜像与容器

先完成准备步骤。Go 构建优先使用 vendor，前端镜像优先复制 dist。每次改依赖后重新生成 vendor，每次改页面后重新 npm run build。以下从仓库根目录执行。

```bash
docker build -t job-portal/frontend -f week07/job-portal/frontend/Dockerfile week07/job-portal/frontend
docker build -t job-portal/web -f week07/job-portal/web/Dockerfile .
docker build -t job-portal/logic-service -f week07/job-portal/logic-service/Dockerfile .
cd week07/job-portal
docker compose up -d
docker compose ps
docker compose logs --tail 10 logic
```

访问 http://localhost:8088。Nginx 80 代理 web:8080，内部连接 logic:50051、db:5432 和 storage:9000。仅前端及本机调试用依赖端口映射到回环地址。用 docker compose down 停止并保留卷。不要公开暴露 gRPC 或数据库。

## 验证

在 week07/job-portal 执行。脚本会注册随机用户并留下测试记录，仅在开发库运行。

```bash
python3 -m venv /tmp/portal-test
source /tmp/portal-test/bin/activate
pip install httpx reportlab
python scripts/smoke.py http://127.0.0.1:8088
```

独立模式可将地址换成 http://127.0.0.1:8080。验证 AI 错误、重试、并发和缓存时，先停独立 logic，在已加载 .env 的终端执行下行第一条，再在测试终端执行第二条。脚本自带仅本机可访问的模拟服务，切勿用真实密钥。

```bash
MODEL_URL=http://127.0.0.1:9876 MODEL_NAME=test MODEL_KEY=test go run ./logic-service
python scripts/smoke.py http://127.0.0.1:8080 --mock
```

真实模型验收时恢复配置，选择一份尚未分析的投递，点击 AI 匹配分析，刷新重开确认四项结果仍可见。

## 重新生成 gRPC

在 week07/job-portal 执行。没有系统 protoc 时可安装 grpcio-tools，将 protoc 换成 python -m grpc_tools.protoc。

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.6
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.5.1
export PATH="$(go env GOPATH)/bin:$PATH"
protoc -I. --go_out=. --go_opt=paths=source_relative --go-grpc_out=. --go-grpc_opt=paths=source_relative api/portal.proto
go build ./...
```
