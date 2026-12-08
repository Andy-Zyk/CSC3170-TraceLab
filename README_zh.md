# TraceLab · 校园配餐台

CSC3170 校园点餐与食材批次追溯原型。例如：学生下单两份时蔬面，管理员从两口不同锅次各发一份后，查询食材批次 `L17` 即可看到同一订单对应的两条用料路径。

## 启动

需要 Docker Compose v2、Go 1.22+、Node.js 22.12+ 与 npm（英文主文档见 `README.md`）。

- **Windows (PowerShell)**：
  ```powershell
  .\scripts\dev.ps1
  ```
- **macOS / Linux**：
  ```sh
  make dev
  ```
- **跨平台手动分进程启动**（分别启动 DB、Go 后端、Vite 前端）：
  ```sh
  docker compose up -d --wait
  # 终端 1
  cd api && go run .
  # 终端 2
  npm --prefix web ci && npm --prefix web run dev
  ```

浏览器打开 <http://127.0.0.1:5173>：

- 首次启动会自动安装前端依赖并初始化 PostgreSQL（内置与官方英文 Test Set 一致的演示种子）。
- Vite 提供前端热更新，并将 `/api` 请求转发至 Go 后端。
- 修改 Go 代码后，请按 `Ctrl+C` 停止并重新启动。
- 数据库数据保存在本项目的 Compose 卷中；如需重置为初始演示数据，Windows 运行 `.\scripts\reset-db.ps1`，其他平台运行 `docker compose down -v && docker compose up -d --wait`。

## 演示

1. 选择学生账户并登录（`zhen001` / `Zhen12345`）。在 `Campus Noodle Shop (S11)` 选择 `Vegetable Noodles (M11)` 并将数量设为 `2`（实时显示 `2 × CNY 16.00 = CNY 32.00`）点击下单，并记下返回的订单编号；也可将同店两道菜（`M11` + `M13`）加入购物车多菜品结账。
2. 在无痕窗口中选择管理员账户并登录（`jia001` / `Jia12345`）。找到刚才的待配送订单，分派配送员 `D11`，在锅次 `K31`、`K32` 各填 1 份并发餐。
3. 在管理员的“批次追溯”栏查询 `L17`，结果应显示 1 张订单、2 份、2 条路径；查询 `L18` 可看到历史订单 `O501`。查看订单的“配餐来源”可反向核对所用食材。
4. 刷新学生页面，确认收货。

> 注：两个账号使用各自窗口的登录 Cookie；API 重启后需重新登录。

演示种子数据中的 `K31`、`K32` 各仅有 1 份。如需重新演示，请先停止开发进程，再运行以下命令（会清空**本项目的本地数据库卷**，并按 SQL 种子重新初始化）：

```sh
docker compose down -v
make dev
```

## 修改入口

| 文件 | 内容 |
|---|---|
| `web/src/main.tsx`、`web/src/style.css` | 登录、菜单、订单履约、追溯视图与样式 |
| `web/src/api.ts` | 请求封装、前后端字段与状态名称 |
| `api/main.go`、`api/orders.go` | 登录会话、角色权限、订单接口、发餐事务与追溯 SQL |
| `db/01_schema.sql`、`db/02_seed.sql` | 表结构、可用锅次视图与课程演示数据 |
| `compose.yaml`、`web/vite.config.ts` | PostgreSQL 与本地 API 代理 |
| `Design.md` | 完整课程项目设计与评分要求 |

## 当前实现范围

已完成课程完整设计功能：支持同门店多菜品购物车与立即下单（含实时单价/总额预览）、待配送订单多行编辑（保留原有成交单价快照、新增菜品取当前价）、学生自助注册与个人资料修改、管理员门店增删改查与配送员管理（外键 `RESTRICT` 保护）、多行按 `batch_id` 升序加锁防死锁发餐、双向批次追溯、三套可重置数据集（`demo`/`example`/`k90`）、隔离的 10 万行反向索引 `EXPLAIN (ANALYZE, BUFFERS)` 实验与第 18 讲 `K90` 并发实验，以及浅/深色切换界面。详情与测试命令请见主文档 `README.md`。
