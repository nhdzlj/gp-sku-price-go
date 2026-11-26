# Google Play 全球 SKU 精准查价系统（React + Go 重构版）

基于 `microg/GmsCore` FDFE `skuDetails` 私有协议实现的 Google Play 全球内购 / 订阅 SKU 精准查价系统（**非汇率估算**，直接返回各国家真实当地货币售价与人民币折算对比）。

本仓库为全栈重构版本：采用 **Go 1.23 (Gin)** 单体后端合一替代原 `Spring Boot (Java)` 网关与 `Python Flask Worker` 采集节点，前端采用 **React 18 + TypeScript + Vite 5 + Tailwind CSS 3**，容器精简为 **4 个**。详细 Docker 打包测速与压测对比见 [TEST_REPORT.md](./TEST_REPORT.md)。

---

## 一、核心特性

- **原生 FDFE Protobuf 协议引擎（Go 实现）**：
  - 实现 `SkuDetailsRequest` / `GoogleApiResponse` / `CheckinRequest` / `CheckinResponse` 纯 Go 线协议编解码；
  - 支持 `INAPP`（一次性商品）与 `SUBS`（订阅商品多阶段报价）解析，失败场景自动回退互查。
- **Google 账号号码池与风控保护**：
  - 支持 `accounts.json` 持久化与后台可视化管理、批量 JSON 导入；
  - 支持留空 `GSF ID` 自动向 `android.clients.google.com/checkin` 申请虚拟设备 ID；
  - 支持 `aas_et/...` 主令牌自动换取与续期 `ya29.` 访问令牌；
  - 同国家多账号 Round-Robin 轮询、单账号 `1.5s` 节流间隔保护、连续 3 次失败自动熔断禁用。
- **高并发查价与缓存体系**：
  - 多国家选区通过 Go goroutine 并发查价，Redis TTL 缓存（默认 `21600s` / 6 小时可配），单 SKU 自动反查已沉淀包名；
  - 内置 `open.er-api.com` 实时汇率 + 60+ 币种兜底，支持按折合人民币（CNY）排序对比。
- **企业级权限与工作台（16 个 React 页面）**：
  - JWT + `X-API-Key` 双认证、RBAC 角色菜单/按钮权限、用户日配额与允许国家控制、安全审计日志；
  - 三栏查价台（游戏父子分组树 + 号码池国家联动单选/多选 + 矩阵/列表双视图 + CSV 导出）、异步批量任务与历史快照对比。

---

## 二、系统架构与容器服务

| 服务名 | 技术栈 | 默认端口 | 说明 |
|---|---|---|---|
| `frontend` | React 18 + TypeScript + Vite 5 + Tailwind CSS 3 + Nginx 1.27 Alpine | `80`（可配） | 静态资源托管、Gzip 压缩与 `/api/` keepalive 反向代理 |
| `backend` | Go 1.23 (Gin) + 内置 FDFE 采集引擎 | `8080`（内网） | 认证鉴权、RBAC、配额缓存、FDFE Protobuf 查价、异步批量任务 |
| `mysql` | MySQL 8.0 | `3306`（内网） | 用户权限、游戏与 SKU 常用库、号池配置、价格快照与审计日志 |
| `redis` | Redis 7 Alpine | `6379`（内网） | SKU 价格 TTL 缓存、用户每日配额计数、图形验证码与登录防爆破锁定 |

### 重构前后对比摘要（同机 2C2G 环境实测）

| 指标 | 原架构 (`Java + Python + Vue`) | 重构后 (`Go + React`) |
|---|---|---|
| 运行容器数 | 5 个 | **4 个** |
| 应用镜像总体积 | `616.7 MB` | **`111.3 MB`**（Go 后端仅 `37.2 MB`） |
| 2C2G 冷构建耗时（含国内镜像源） | `300.12s` | **`132.27s`** |
| 后端空闲内存占用 | `329.04 MiB` (Java + Python) | **`5.50 MiB`**（36,000 次并发压测后峰值 `23.95 MiB`） |
| 缓存态查价压测吞吐量（200 并发） | - | **`1,833.37 RPS`**（100% HTTP 200） |

---

## 三、目录结构

```text
gp-sku-price-go/
├── backend/
│   ├── cmd/
│   │   ├── server/main.go          # Go HTTP 服务入口 (:8080)
│   │   └── loadtest/main.go        # 内置高并发压测工具
│   ├── internal/
│   │   ├── config/                 # 环境变量配置加载
│   │   ├── fdfe/                   # Protobuf 编解码、账号池轮询/熔断、Checkin/AAS、FDFE 客户端
│   │   ├── handler/                # 认证、查价、批量任务、后台管理 API 处理器
│   │   ├── model/                  # 数据模型与 JSON 响应结构
│   │   ├── security/               # HS256 JWT、BCrypt、API Key 与权限中间件
│   │   ├── service/                # 查价编排、汇率换算、异步批量任务
│   │   └── store/                  # MySQL 持久化、Schema 初始化、Redis/内存双模缓存
│   ├── Dockerfile                  # 多阶段编译 golang:1.23-alpine -> alpine:3.20
│   └── go.mod
├── frontend/
│   ├── src/
│   │   ├── api/                    # Axios 实例与 JWT 拦截器
│   │   ├── components/             # 通用弹窗等组件
│   │   ├── context/                # 登录鉴权与 Toast 上下文
│   │   ├── layouts/                # 侧边动态菜单与顶部状态栏
│   │   ├── pages/                  # 16 个功能页面（含 QueryPage 三栏工作台与 admin/*）
│   │   └── utils/                  # 70+ 国家/币种中英文映射
│   ├── Dockerfile                  # 多阶段构建 node:22-alpine -> nginx:1.27-alpine
│   └── nginx.conf
├── sql/init.sql                    # MySQL 8.0 完整建表脚本
├── scripts/
│   ├── backup_db.sh                # MySQL + Redis + 配置定时备份脚本
│   └── restore_db.sh               # 一键从 .sql.gz 恢复数据库
├── docker-compose.yml
├── .env.example
├── accounts.example.json
└── TEST_REPORT.md
```

---

## 四、Docker 一键部署

### 1. 准备配置文件

```bash
cp .env.example .env
cp accounts.example.json accounts.json
```

> **代理配置提示**：
> - 如服务器需要通过宿主机代理（例如无头 `mihomo` / Clash）访问 Google Play，可在 `.env` 中设置：
>   `HTTP_PROXY=http://host.docker.internal:7890` 与 `HTTPS_PROXY=http://host.docker.internal:7890`。
> - 宿主机代理需开启 `allow-lan: true` 并放行 Docker 网段访问 `7890` 端口（如 `ufw allow from 172.16.0.0/12 to any port 7890 proto tcp`）。
> - `docker-compose.yml` 已默认设置 `NO_PROXY=localhost,127.0.0.1,mysql,redis,backend,frontend`，确保容器内网通信不走代理。
> - 切勿向账号 `proxy` 字段填写容器自身的 `127.0.0.1:7890`。

### 2. 构建并启动服务

```bash
docker compose up -d --build
```

启动完成后访问 `http://<你的服务器IP>`（若修改了 `.env` 中的 `WEB_PORT`，则访问对应端口）。

- 默认内置初始账号（仅在数据库首次空库初始化时生成，**登录后请立即修改密码并更换 `.env` 中的 `JWT_SECRET` 与 `MYSQL_PASSWORD`**）：
  - 超级管理员：`admin` / `admin123`
  - VIP 演示账号：`demo` / `demo123`

### 3. 常用运维与定时备份

```bash
# 查看容器状态
docker compose ps

# 查看后端实时日志
docker compose logs -f backend

# 手动备份 MySQL + Redis + 配置到 backups/
chmod +x scripts/backup_db.sh scripts/restore_db.sh
./scripts/backup_db.sh

# 从备份恢复数据库
./scripts/restore_db.sh backups/gp_sku_price_YYYYMMDD_HHMMSS.sql.gz
```

建议配置每日定时备份（`crontab -e`）：
```cron
30 3 * * * /opt/gp-sku-price-go/scripts/backup_db.sh >> /var/log/gp_backup.log 2>&1
```

---

## 五、本地开发、测试与内置压测工具

### 1. 后端单元测试与本地运行

```bash
cd backend
go test ./... -v
go build -o gp-server ./cmd/server
```

### 2. 前端类型检查与构建

```bash
cd frontend
npm ci
npm run build
```

本地开发模式启动（默认将 `/api` 代理至 `http://127.0.0.1:8080`）：
```bash
npm run dev
```

### 3. 使用内置高并发压测工具 (`cmd/loadtest`)

Docker 镜像 `/app/gp-loadtest` 已随后端一并编译打包，可直接测试 `health`、`auth_me`、`catalog`、`query_cached`（仅压测缓存命中态，避免冲击 Google Play 上游接口）：

```bash
# 在宿主机复制出压测二进制并执行
docker compose cp backend:/app/gp-loadtest /tmp/gp-loadtest
/tmp/gp-loadtest \
  -base-url http://127.0.0.1:80 \
  -token "<YOUR_JWT_TOKEN>" \
  -scenario query_cached \
  -concurrency 100 \
  -requests 3000 \
  -pkg com.example.game \
  -sku pack_1 \
  -countries US
```
