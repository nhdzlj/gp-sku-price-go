# Google Play 全球 SKU 查价系统 — React + Go 重构、Docker 打包测速与压测报告

- **测试环境配置**：Ubuntu 24.04.4 LTS，2 核 2G 云服务器（1.7 GiB 物理内存 + 2.0 GiB Swap）
- **原架构基准**：`gp-sku-price-mvp`（Spring Boot Java 8 + Python 3.11 Flask + Vue 3 Element Plus）
- **重构后架构**：`gp-sku-price-go`（Go 1.23 Gin 合一后端与采集引擎 + React 18 Vite Tailwind）

---

## 一、架构重构与容器精简对比

| 维度 | 原架构 (`gp-sku-price-mvp`) | 重构后架构 (`gp-sku-price-go`) | 变化 |
|---|---|---|---|
| **前端技术栈** | Vue 3 + TypeScript + Element Plus + Nginx | **React 18 + TypeScript + Vite 5 + Tailwind CSS 3 + Nginx** | 主 JS 产物 `1.13 MB` → **`315.77 kB`**（gzip **`96.87 kB`**） |
| **后端与采集引擎** | Spring Boot 2.7 (Java 8) + Python 3.11 (Flask Worker) | **Go 1.23 (Gin) 单体二进制合一**（原生 FDFE Protobuf / Checkin / AAS / 跨国并发查价） | 消除 Java + Python 跨容器 HTTP 序列化损耗 |
| **容器数量** | 5 个（`frontend`, `backend`, `python-worker`, `mysql`, `redis`） | **4 个**（`frontend`, `backend`, `mysql`, `redis`） | 减少 1 个微服务容器 |
| **本地单元测试** | Python `unittest` 8/8 + Spring MockMvc | **Go `go test ./... -v` 8/8 通过** + `tsc -b && vite build` 零报错 | 100% 覆盖 Protobuf、Checkin、熔断、JWT、汇率换算 |

---

## 二、同机 2C2G Docker 打包速度、体积与资源占用对比

> 所有对比数据均在同一台 **2C2G 云服务器** 上实测；两套方案在测试时均启用了国内镜像加速源（阿里云 Maven / 清华 PyPI / npmmirror / GoProxy），仅构建原架构临时镜像用于测速，测试完成后已清理，未启动占用端口。

### 1. 构建耗时与镜像体积对比

| 测试项 | 原架构 (`Java + Python + Vue`) | 新架构 (`Go + React`) | 对比结论 |
|---|---|---|---|
| **基础镜像拉取耗时** | `487.80s`（仅拉取 `python:3.11-slim`, `maven:3.9-eclipse-temurin-8`, `eclipse-temurin:8-jre-alpine`；共用 `node`/`nginx` 已缓存） | **`139.53s`**（拉取 `golang:1.23-alpine`, `alpine:3.20`, `node:22-alpine`, `nginx:1.27-alpine`） | **快 3.50 倍**（减少 ~5.8 分钟） |
| **冷构建耗时（`--no-cache`）** | `300.12s`（Worker `12.08s` + 前端 `53.02s` + Java `235.01s`） | **`132.27s`**（Go `96.59s` + React `35.67s`） | **快 2.27 倍**（省 55.9%） |
| **从零交付总耗时（拉取+冷构建）** | `> 787.92s`（含共享前端基础镜像超过 `850s`） | **`271.80s`**（约 4 分 32 秒） | **整体快约 3 倍** |
| **增量构建（改 1 行代码）** | `53.93s`（Worker `2.06s` + Vue `27.90s` + Java `23.96s`） | `67.38s`（Go `51.62s` + React `15.76s`） | 前端 React **快 43.5%**；Go 未使用 BuildKit `go-build` cache mount 且同时编译双二进制导致重编依赖耗时 `51.62s`（开启 cache mount 后可进一步降至数秒） |
| **应用镜像总体积** | `616.7 MB`（Java `325 MB` + Python `216 MB` + Vue `75.7 MB`） | **`111.3 MB`**（Go **`37.2 MB`** + React **`74.1 MB`**） | **体积缩减 82.0%**（后端缩小 **14.5 倍**） |

### 2. 生产运行态内存占用对比（`docker stats --no-stream`）

| 服务 | 原架构线上 (2C2G) | 新架构线上 (2C2G) 空闲 / 3.6万并发压测峰值 |
|---|---|---|
| **后端业务 + 采集节点** | `280.1 MiB` (Java) + `48.94 MiB` (Python) = **`329.04 MiB`** | **`5.50 MiB`**（空闲） / **`23.95 MiB`**（压测后） |
| **前端 Nginx 容器** | `3.43 MiB` | **`5.04 MiB`**（空闲） / **`5.58 MiB`**（压测后） |
| **Redis 7** | `9.05 MiB` | **`7.04 MiB`** |
| **MySQL 8.0** | `405.3 MiB` | **`464.2 MiB`** |

> **关键收益**：应用服务层内存由 **`332.47 MiB`** 降至 **`10.54 MiB`**（空闲下降 **96.8%**），即使在 36,000 次高并发请求后 Go 后端仍仅占用 **`23.95 MiB`**。

---

## 三、数据迁移与端到端功能测试结果

| # | 测试项 | 结果 | 实测详情 |
|---|---|---|---|
| 1 | 前端页面加载 (`GET /`) | **PASS** | HTTP 200，成功返回 React 入口与静态资源 |
| 2 | 服务健康检查 (`GET /api/health`) | **PASS** | HTTP 200，`{"status":"ok"}` |
| 3 | 验证码与登录鉴权 (`GET /api/auth/captcha` + `POST /api/auth/login`) | **PASS** | HTTP 200，正确下发 JWT 与菜单/按钮权限树 |
| 4 | RBAC 权限隔离 (`GET /api/admin/users`) | **PASS** | `super_admin` 返回 `200`，普通用户返回 `403` |
| 5 | `X-API-Key` 请求头鉴权 (`GET /api/auth/me`) | **PASS** | HTTP 200，正常识别用户身份 |
| 6 | 迁移数据完整性校验 | **PASS** | `users=2`、`sku_games=8`、`sku_catalog=64`、`sku_price_snapshots=1053`、`gp_accounts=8` 国（9 条记录，11 个国家状态就绪） |
| 7 | 游戏分组与 SKU 常用库 CRUD 闭环 | **PASS** | 新建游戏分组 → 新建子 SKU 自动继承包名 → 修改中文名 → 清理删除全通过 |
| 8 | **Google Play 多国真实 FDFE 并发查价**（`com.nexon.overgeared` / `com.nexon.og_package_0006`） | **PASS** | 携带 `force_refresh=true` 并发请求 `US / PH / UA`，耗时 **`1,873 ms`**，`3/3` 可购：`US` `$73.00` (`¥487.51`)、`PH` `₱5,200.00` (`¥543.40`)、`UA` `3 999,99 UAH` (`¥589.34`) |
| 9 | **Redis 价格缓存二次命中校验** | **PASS** | `force_refresh=false` 二次请求端到端耗时 `100.3 ms`（跨公网 RTT），三国全部返回 `source: "redis_cache"` |
| 10 | 异步批量查价任务 (`POST/GET /api/batch-tasks`) | **PASS** | `task_id=1` 自动完成且状态流转为 `DONE` |
| 11 | 自动备份脚本与定时任务 (`scripts/backup_db.sh`) | **PASS** | 已配置每日 `03:30` cron；手动执行成功生成 `26K` `.sql.gz` 与 `5.0K` `config_*.tar.gz` |
| 12 | 原服务器零中断健康检查 (`/api/health`) | **PASS** | HTTP 200，`{"status":"ok"}`，原生产服务全程未受影响 |

---

## 四、高并发压力测试结果（每梯度 3,000 请求）

> 使用 Go 原生压测器 `/app/gp-loadtest` 通过 Nginx `127.0.0.1:80` 对全链路（Nginx → Go → Redis / MySQL）加压；查价场景仅压测 Redis 缓存命中态，严禁并发冲击 Google 官方接口。

| 压测场景 | 并发数 | 总请求 | 200 成功率 | 错误数 | 吞吐量 (RPS) | 平均延迟 (ms) | P50 (ms) | P95 (ms) | P99 (ms) |
|---|---|---|---|---|---|---|---|---|---|
| **`GET /api/health`**（网关+Go存活） | 50 | 3,000 | **100%** | 0 | **4,711.14** | 10.45 | 9.81 | 18.48 | 29.51 |
| **`GET /api/health`** | 100 | 3,000 | **100%** | 0 | **4,370.86** | 22.35 | 20.68 | 40.90 | 63.28 |
| **`GET /api/health`** | 200 | 3,000 | **100%** | 0 | **3,783.35** | 50.34 | 47.27 | 91.76 | 118.38 |
| **`GET /api/auth/me`**（JWT+权限树+Redis配额） | 50 | 3,000 | **100%** | 0 | **2,900.38** | 16.98 | 14.00 | 29.76 | 95.99 |
| **`GET /api/auth/me`** | 100 | 3,000 | **100%** | 0 | **2,880.12** | 33.92 | 32.19 | 57.96 | 77.13 |
| **`GET /api/auth/me`** | 200 | 3,000 | **100%** | 0 | **2,799.67** | 68.73 | 65.16 | 107.19 | 137.20 |
| **`GET /api/catalog`**（MySQL 64条SKU查询） | 50 | 3,000 | **100%** | 0 | **978.94** | 50.41 | 45.81 | 91.01 | 275.93 |
| **`GET /api/catalog`** | 100 | 3,000 | **100%** | 0 | **929.30** | 105.62 | 98.41 | 201.20 | 281.26 |
| **`GET /api/catalog`** | 200 | 3,000 | **100%** | 0 | **962.56** | 201.28 | 188.18 | 357.93 | 458.73 |
| **`POST /api/query`**（缓存命中+配额扣减+汇率换算） | 50 | 3,000 | **100%** | 0 | **1,865.61** | 26.63 | 26.44 | 42.89 | 50.06 |
| **`POST /api/query`** | 100 | 3,000 | **100%** | 0 | **1,798.03** | 54.86 | 53.68 | 81.49 | 95.49 |
| **`POST /api/query`** | 200 | 3,000 | **100%** | 0 | **1,833.37** | 105.49 | 102.03 | 142.03 | 225.43 |

- **压测总计**：12 组共 **36,000 次**高并发请求，**HTTP 200 成功率 100%（0 超时、0 失败）**。
- 在 2 核 2G 云服务器上，核心查价链路（`POST /api/query` 缓存态）稳定达到 **~1,800–1,865 RPS**，50 并发下 P95 仅 **`42.89 ms`**，200 并发下 Go 后端峰值内存仅 **`23.95 MiB`**。
