# TraceLab — 校园点餐与食材批次追溯系统

CSC3170 课程项目（**CUHK(SZ) Campus Food Ordering System**）。学生可注册登录、单品或同店多菜品下单、修改待发餐订单并确认收货；管理员可分派配送员、按厨房锅次发餐、按食材批次双向追溯受影响订单，并维护门店与配送员数据。

> English documentation: [`README.md`](README.md).

## 整体架构

系统严格按 **前端、后端、数据库三进程分离** 运行：

```text
React 19 + Vite (127.0.0.1:5173)  ──/api/*──▶  Go HTTP API (127.0.0.1:8081)  ──SQL──▶  PostgreSQL 17 (127.0.0.1:15432)
```

| 层级 | 目录 | 核心职责 |
|---|---|---|
| **数据库** | `db/`, `compose.yaml` | 表结构、完整性约束、`available_batch` 视图与三套可重置种子数据（`demo`/`example`/`k90`） |
| **后端 API** | `api/` | 认证与 RBAC 权限、订单与 CRUD 接口、ACID 事务、锅次加锁、追溯 SQL 与实时高亮日志 |
| **前端界面** | `web/` | 学生/管理员双角色工作台、同店购物车、订单详情与追溯弹窗、浅/深色主题切换 |
| **实验与脚本** | `experiments/`, `scripts/` | 10 万行反向索引 `EXPLAIN (ANALYZE, BUFFERS)` 实验与第 18 讲 `K90` 并发实验 |

## 核心设计与评分功能覆盖

### 数据库与后端工程设计
- **规范化模式（`db/01_schema.sql`）**：10 张 BCNF/3NF 核心表（`account`、`store`、`menu_item`、`courier`、`food_order`、`order_line`、`ingredient_lot`、`kitchen_batch`、`batch_input`、`serving`）及 `available_batch` 视图（剩余可用份数）。
- **完整性与无冗余金额**：下单由后端查表取权威单价并快照至 `order_line.unit_cents`，订单总额始终由 `SUM(qty * unit_cents)` 派生；配合复合主键、`CHECK` 约束与外键 `ON DELETE RESTRICT` 防止误删关联门店/配送员。
- **安全与权限隔离（`api/`）**：仅 Go 后端直连 PostgreSQL；密码使用 `pgcrypto` 加盐 bcrypt 哈希，会话使用 `HttpOnly` Cookie 严格隔离 `student` 与 `admin` 权限。
- **ACID 事务与并发控制**：`POST /api/orders/{id}/dispatch` 在 `READ COMMITTED` 事务中先锁 `food_order FOR UPDATE`，再按 `batch_id` 升序锁定 `kitchen_batch` 行，杜绝死锁与最后一份库存超卖。
- **无膨胀聚合**：订单详情与批次追溯均在子查询中按 `order_line` 聚合 `serving` 与 `batch_input`，确保多锅次发餐时订单金额不被重复计算。
- **性能与并发实证实验**：
  - **反向索引实验**（`experiments/index_experiment.md`）：100,010 行 `EXPLAIN (ANALYZE, BUFFERS)` 测试，高选择性批次（`0.02%`）加速 **11.9×**（10.28 ms → 0.86 ms，buffer hits −70%），并分析常见批次（`40%`）下优化器自动退回 Hash Join 的代价模型。
  - **并发实验**（`experiments/concurrency_experiment.md`）：`K90` 最后一份库存双方向并发发餐验证（仅 1 单成功、另 1 单返回 HTTP 409、零负库存）。

### 功能清单（官方 Test Set 与进阶功能）
| 角色 | 已实现功能 |
|---|---|
| **学生端** | 登录（`F-U1`）、自助注册、资料修改；浏览菜单与单品/同店多菜品购物车下单（`F-U5*`）；待发餐订单多行编辑（保留历史单价快照）；确认收货（`F-U6`）；状态筛选（`F-U2`、`F-U7`）；**View Order Details** 内提供配送中拒绝修改（`F-U3*`）与未发餐拒绝收货（`F-U4`）状态守卫演示。 |
| **管理员端** | 登录（`F-A1`）；订单状态筛选（`F-A2`）；配送员分派与外键校验（`F-A3` 404 / `F-A4`）；多锅次发餐（`F-A5`）；订单明细与锅次/原料溯源弹窗（`F-A6*`）；**按食材批次反向追溯**（`L17` / `L18`）；门店与配送员增删改查（`RESTRICT` 保护）。 |

## 环境要求与第三方依赖

- **本地环境**：Docker Desktop / Docker Compose v2、Go 1.22+、Node.js 22.12+（含 `npm`）。
- **第三方依赖声明**（见 `compose.yaml`、`api/go.mod`、`web/package.json`）：
  - 数据库：`postgres:17-alpine`（内置 `pgcrypto` 扩展）。
  - 后端：`github.com/lib/pq`（PostgreSQL 驱动）；HTTP 路由与会话基于 Go 标准库。
  - 前端：`react`、`react-dom`、`vite`、`typescript`、`@types/react`、`@types/react-dom`。

## 本地部署与验证流程

### 1. 分进程启动（推荐）

1. **启动 PostgreSQL**（监听 `127.0.0.1:15432`，自动建表并导入官方 Test Set `demo` 数据）：
   ```sh
   docker compose up -d --wait
   ```
2. **启动 Go 后端服务**（终端 1；可选设置 `TRACELAB_LOG_SQL=1` 开启终端实时高亮 SQL 日志）：
   ```sh
   cd api
   go run .
   ```
   *（PowerShell 开启 SQL 日志：`$env:TRACELAB_LOG_SQL="1"; go run .` · macOS/Linux：`TRACELAB_LOG_SQL=1 go run .`）*
3. **启动 React/Vite 前端**（终端 2）：
   ```sh
   npm --prefix web ci
   npm --prefix web run dev
   ```
4. 浏览器打开 **<http://127.0.0.1:5173>**。

> **一键启动**：Windows PowerShell 运行 `.\scripts\dev.ps1` · macOS/Linux 运行 `make dev`。  
> **停止并清理数据卷**：`docker compose down -v`。

### 2. 默认演示账号（对应官方 Test Set）

| 角色 | 账号 | 密码 | 初始数据状态 |
|---|---|---|---|
| **学生** | `zhen001` | `Zhen12345` | `O501`（`M11 × 1`、配送中、`D11`、`K30`/`L18`），`O502`（`M12 × 1`、待发餐） |
| **管理员** | `jia001` | `Jia12345` | 建议无痕窗口登录以便双角色同时测试；锅次 `K31`/`K32`（`L17`）可供发餐 |

### 3. 重置数据集与自动化测试 / 实验复现

- **重置数据集**（`demo` 默认、`example`、`k90`）：
  - Windows：`.\scripts\reset-db.ps1`（可选 `-Dataset example` / `-Dataset k90`）
  - macOS/Linux：`make reset-demo` / `make reset-example` / `make reset-k90`
- **运行全部 9 组 Go 集成与并发测试**（自动创建并销毁独立临时库，不影响演示数据；覆盖 `F-U1`–`F-A6*`、Example Set `F01–F25` + `F-E1–F-E4`、RBAC、多菜品购物车、CRUD、迁移与 `K90` 并发）：
  ```sh
  cd api
  go test -v -count=1 ./...
  ```
- **复现 10 万行反向索引实验**（报告见 `experiments/index_experiment.md`）：
  - Windows：`.\scripts\run-index-exp.ps1` · macOS/Linux：`make exp-index`
