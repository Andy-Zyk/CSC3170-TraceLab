# TraceLab 项目进度、优化计划与验收任务书

> **最后更新**：2026-12-08  
> **当前分支**：`feat/initial-prototype`（基准分支 `main`）  
> **课程截止时间**：**2026-12-09 23:59**（Blackboard 单一压缩包提交：源码 + 启动/初始化材料 + 基于同一提交录制的 5–6 分钟英文口述视频）  
> **评分权重**：可复现性 30% ｜ Test Set 20% ｜ SQL 分析 20% ｜ 后端设计 20% ｜ 反思 10%

---

## 1. 当前项目进度与跨设备接续指南

### 1.1 当前进度总览

已完成 **端到端最小可行原型（MVP）** 的开发与基本闭环验证，当前处于“**原型已通、待补齐完整需求与实验验收**”阶段：

- **已完成**：系统设计定稿（`Design.md`）、PostgreSQL 核心表结构与演示种子（`db/01_schema.sql`、`db/02_seed.sql`）、Docker Compose 编排（`compose.yaml`）、Go 后端核心接口与发餐加锁事务（`api/`）、React/TS 前端基础界面（`web/`）、一键本地启动脚本（`Makefile`）。
- **核心演示已跑通**：学生下单 2 份时蔬面 → 管理员分派 `D11` 并从 `K31`/`K32` 各发 1 份 → 查询 `L17` 返回 1 单/2 份/2 条路径、查询 `L18` 返回 `O501` → 学生确认收货。
- **待处理仓库小问题**：
  - 当前 `feat/initial-prototype` 顶部多出一条重复空提交 `61cd4d8 chore(main): initialize repository`（合并 PR 时建议 Squash 或清理）。
  - 仓库目前只有中文 `README_zh.md`，缺少面向英文评审/助教复现的 `README.md`。

### 1.2 在另一台电脑上接续工作

```sh
git fetch origin
git checkout feat/initial-prototype
git pull --ff-only

# 如首次拉取 postgres:17-alpine 遇到 Docker Hub EOF，可先配置代理或镜像源拉取并 tag 为 postgres:17-alpine
make dev
# 访问 http://127.0.0.1:5173
```

---

## 2. 已实现 / 未实现功能清单（对照 `Design.md` 与实际代码）

### 2.1 数据库层（`db/`、`compose.yaml`）

| 模块/需求 | 状态 | 当前实现情况 / 差距说明 |
|---|---|---|
| 核心 10 张关系表与基础约束 | ✅ 已实现 | `account`、`store`、`menu_item`、`courier`、`food_order`、`order_line`、`ingredient_lot`、`kitchen_batch`、`batch_input`、`serving` 已建表 |
| `pgcrypto` 密码加盐哈希 | ✅ 已实现 | 使用 `crypt(..., gen_salt('bf'))` |
| `available_batch` 余量视图 | ✅ 已实现 | `produced - COALESCE(sum(s.qty), 0)` |
| 正式演示种子 `demo` | ✅ 已实现 | `02_seed.sql` 含 `zhen001`/`jia001`、`S11`/`S12`、`M11`/`M12`、`D11`、`O501`/`O502`、`L17`–`L19`、`K30`–`K33` |
| **一单多菜品结构** | ❌ 未实现 | `db/01_schema.sql` 中 `order_line` 目前是 `UNIQUE(order_id)`，**需改为 `UNIQUE(order_id, item_id)`** |
| **缺失业务字段** | ✅ 已实现 | 已补齐 `account.phone`、`courier.name`、`food_order.created_at`、`kitchen_batch.cooked_at`、`ingredient_lot.supplier_label`，并统一外键为 `ON DELETE RESTRICT` |
| **状态命名与英文指南对齐** | ✅ 已实现 | 数据库保留简洁枚举，前端与文档统一映射为 `Awaiting dispatch` / `In delivery` / `Completed` |
| **三套独立可重置数据集** | ❌ 未实现 | 目前仅有 `demo`；缺少 `example`（`F01–F25` + `F-E1–F-E4`）、`perf`（约 10 万条订单行生成器）、并发实验种子（`K90` 仅余 1 份） |
| **反向索引实验拆分** | ⚠️ 需调整 | `01_schema.sql` 已默认创建两个反向索引；需拆分出“无反向索引基线”与“添加反向索引”的独立迁移/脚本用于对比实验 |

### 2.2 Go 后端层（`api/main.go`、`api/orders.go`）

| 模块/需求 | 状态 | 当前实现情况 / 差距说明 |
|---|---|---|
| 登录/登出/会话鉴权与 RBAC | ✅ 已实现 | Cookie（`HttpOnly`, `SameSite=Strict`）+ `sync.Map` 会话；区分 `student` 与 `admin` 权限 |
| 学生单品下单 / 改量 / 确认收货 | ✅ 已实现 | `POST /api/orders`、`/{id}/edit`、`/{id}/receive`，含状态与归属校验 |
| 管理员分派配送员与防超发发餐事务 | ✅ 已实现 | `POST /api/orders/{id}/assign`、`/{id}/dispatch`；先锁订单，再按 `batch_id` 排序 `FOR UPDATE` 锁锅并重算余量 |
| 双向追溯查询（Q2 / Q3） | ✅ 已实现 | `GET /api/trace/{lot}` 与 `GET /api/orders` 内嵌 `sources`（聚合 `lots` 避免重复计份） |
| **多菜品下单与编辑** | ❌ 未实现 | 需支持同门店多菜品数组下单（拦截跨店菜品、非正整数份数）；编辑待配送订单时原有行保留成交单价、新增行取当前菜单价 |
| **学生注册与联系方式更新** | ❌ 未实现 | 缺少 `POST /api/register`（仅创建学生、拒绝重名与缺必填项）及个人资料更新接口（姓名/电话） |
| **门店与配送员维护（CRUD）** | ❌ 未实现 | 缺少管理员增删改门店与配送员接口（被订单引用时由外键 `RESTRICT` 拒绝删除，未引用临时记录允许删除） |
| **独立订单详情接口与 SQL 日志** | ✅ 已实现 | 已实现 `GET /api/orders/{id}`（Q1 / `F-A6★`）及可选 `TRACELAB_LOG_SQL=1` 参数化 SQL 日志开关 |
| **Q4 按 `cooked_at` 排序** | ✅ 已实现 | `GET /api/batches` 已按 `ORDER BY cooked_at, id` 排序 |

### 2.3 React 前端层（`web/src/`）

| 模块/需求 | 状态 | 当前实现情况 / 差距说明 |
|---|---|---|
| 双角色登录与快捷切换 | ✅ 已实现 | 支持一键填入 `zhen001` / `jia001` |
| 学生菜单、单品下单、订单列表与收货 | ✅ 已实现 | 支持改量、确认收货、展开“配餐来源” |
| 管理员状态筛选、分派、多锅发餐与批次追溯 | ✅ 已实现 | 支持按锅次填份数发餐、按 `lot` 查受影响订单 |
| **英文界面（适配英文视频演示）** | ✅ 已实现 | 界面文案与报错提示已统一为英文，与官方 Test Set 术语一致 |
| **多菜品购物车与多行编辑** | ❌ 未实现 | 留待下一迭代：支持按门店加入多道菜品、展示小计与总价，以及待配送订单增删改菜品 |
| **注册与个人资料页面** | ❌ 未实现 | 留待下一迭代：学生自助注册入口 + 登录后修改姓名/电话 |
| **门店与配送员管理工作区** | ❌ 未实现 | 留待下一迭代：管理员增删门店、配送员（演示 `F01–F25` 的临时门店/配送员增删与删除拦截） |
| **追溯与订单双向互链** | ✅ 已实现 | 追溯结果支持点击 `Details` 调 `GET /api/orders/{id}`；订单来源支持点击批次号一键追溯 |
| **前端小缺陷修复** | ✅ 已实现 | 已修复 `OrderCard` 的 `qty`/`courier`/`allocation` 状态同步、取消默认硬编码 `"D11"`，并暴露 `Update Qty`/`Confirm Receipt` 便于演示 `F-U3★`/`F-U4` |

### 2.4 测试、性能实验与交付材料

| 模块/需求 | 状态 | 说明 |
|---|---|---|
| 自动化集成测试（Test Set + 并发 + 异常边界） | ⚠️ 部分实现 | `api/api_test.go` 已覆盖正式 Test Set 13 步、批次追溯、RBAC/输入边界、成交价快照、多原料防重计数与并发最后一锅防超发；待补 Example Set |
| 第 18 讲并发发餐实验脚本与结果留存 | ⚠️ 部分实现 | `TestConcurrentDispatchLastPortion` 已验证双并发争抢 `K31` 最后 1 份；待补独立 `K90` 正反两向（提交/回滚）演示脚本 |
| 第 6 节反向索引性能实验与 `EXPLAIN` 报告 | ❌ 未实现 | 需在 ~10 万行 `perf` 数据上保存建索引前后的 `EXPLAIN (ANALYZE, BUFFERS)` 对比 |
| 英文 `README.md` 与跨平台启动脚本 | ✅ 已实现 | 已补齐英文 `README.md`、Windows `scripts/dev.ps1` 与 `scripts/reset-db.ps1`，并将默认 DB 端口调整为 `15432` 避开 Windows 动态端口段 |

---

## 3. 冲刺满分：按评分维度拆解改进细节

### 3.1 可复现性（30% — 权重最高，绝不能丢分）
- **零门槛一键启动**：提供清晰的英文 `README.md`，给出从解包开始的每一步命令（依赖版本、`make dev`、重置数据库、切换 `demo`/`example`/`perf` 数据集、运行测试）。
- **锁定依赖**：确保 `api/go.sum`、`web/package-lock.json` 完整且与代码一致；`compose.yaml` 保持官方 `postgres:17-alpine`（不要写死国内镜像前缀）。
- **干净环境自测**：最终打包前务必执行 `docker compose down -v` 并清空 `web/node_modules`，从头按 `README.md` 完整跑一遍，确认无隐藏前提。
- **提交包整洁**：排除 `web/node_modules`、`web/dist`、`.DS_Store`、IDE 临时文件；确认录屏使用的代码与提交包为**完全一致的同一个提交**。

### 3.2 Test Set 与功能完整性（20%）
- **正式 13 步零失误**：`F-U1`–`F-U7` 与 `F-A1`–`F-A6` 必须严格符合预期，**三个星标题（`F-U3★`、`F-U5★`、`F-A6★`）** 必须能清晰展示真实执行的 SQL、参数绑定与数据库终态。
- **Example Set 全覆盖**：支持 `example` 数据集完整跑通 `F01–F25`（包括 24→36 元改量、同一配送员派两单、临时门店/配送员增删）以及 `F-E1–F-E4` 异常拦截。
- **关键边界显性化**：跨店点餐拒绝、删除有订单引用的门店被 `RESTRICT` 拒绝、重复用户名拒绝、越权访问他人订单拒绝、未配餐订单显示 `Not dispatched yet`（而非空着或报错）。

### 3.3 SQL 分析与实验深度（20%）
- **核心 SQL 经得起逐行推敲**：
  - Q1（订单详情）：按订单行计算 `SUM(qty * unit_cents)`，**不**直接 `JOIN serving` 后 `SUM` 导致金额翻倍（验证 `O1` 展开两锅后仍为 32 元）。
  - Q2（批次 → 订单）：按 `order_id` 聚合份数，展示 `1 order, 2 servings, 2 paths`。
  - Q3（订单 → 来源）：用 `LEFT JOIN` 保留未配餐订单（`O502`）；一锅含多种原料时不重复累计出餐份数。
  - Q4（可用锅次）：`LEFT JOIN` + `GROUP BY` + `HAVING produced > COALESCE(SUM(qty), 0)` + `ORDER BY cooked_at`。
- **反向索引实验（§6）要有真实数据支撑**：
  - 在约 10 万条 `order_line` 的 `perf` 数据上，分别针对**低频（高选择性）**与**高频（低选择性）**食材批次，先 `ANALYZE` 跑无反向索引基线，再加 `batch_input(lot_id, batch_id)` 与 `serving(batch_id, line_id)` 后 `ANALYZE` 复测。
  - 保存原始 `EXPLAIN (ANALYZE, BUFFERS)` 输出，记录估计行数 vs. 实际行数、扫描/连接/聚合算子、`shared hit/read`、耗时，并核对前后查询结果集 100% 一致。
  - **高分亮点**：解释高频批次下优化器为何仍可能选 Seq Scan / Hash Join，以及为何 `shared read` 不等于物理磁盘 I/O（操作系统页缓存）。
- **并发控制实验（第 18 讲）**：
  - 用独立脚本稳定复现两个事务同时争抢 `K90` 最后 1 份（用 `pg_sleep` 或交互控制提交顺序），展示 **T1 提交→T2 读到 0 份回滚** 与 **T1 回滚→T2 读到 1 份成功** 两个方向，并点明 `READ COMMITTED` + 锅次行锁能防超发但本身不是全库 Serializable。

### 3.4 后端设计（20%）
- **清晰的进程与职责边界**：前端（Vite/React）↔ Go HTTP API ↔ PostgreSQL 严格分层，前端不直连数据库、不计算权威金额。
- **安全与健壮性**：全参数化查询防 SQL 注入；bcrypt 加盐哈希；`HttpOnly` Cookie 会话；学生查询强制绑定会话 `buyer`；明确的 HTTP 状态码（`400`/`401`/`403`/`404`/`409`/`500`）与可读错误提示；异常一律事务回滚。
- **防死锁锁序**：多锅发餐按 `batch_id` 升序加 `FOR UPDATE` 锁，代码中保留清晰注释说明设计意图。

### 3.5 反思（10%）
- 在视频结尾与文档中给出**具体、扎根业务与数据库原理的反思**（避免空泛套话）：
  1. **业务建模反思**：若按菜名（`M11`）而非批次筛选，会误把用了 `L18` 的 `O501` 纳入召回；若直接按溯源路径计数或宽表求和，会把 `O1` 的 32 元算成 64 元。
  2. **一致性与并发反思**：仅靠 `serving(line_id, batch_id)` 主键无法防止两张不同订单超发同一口锅，必须通过统一的锅次行锁协议把跨行不变量串行化。
  3. **性能与权衡反思**：行存 OLTP 适合短事务下单/发餐，反向大范围追溯成本高；复合索引对低频批次收益巨大，但对高频批次可能被优化器放弃。

---

## 4. 具体优化方向与分阶段执行计划

结合 **2026-12-09 23:59** 截止时间，建议按以下优先级推进：

### 阶段 1（P0｜核心功能补齐，预计 3–4 小时）
1. **合并当前原型 PR 到 `main`**（清理多余空提交 `61cd4d8`），从 `main` 切新分支 `feat/full-ordering-and-admin`。
2. **升级 Schema（`db/01_schema.sql`）**：
   - `order_line` 改为 `UNIQUE(order_id, item_id)`；
   - 补齐 `account.phone`、`courier.name`、`food_order.created_at`、`kitchen_batch.cooked_at`、`ingredient_lot.supplier_label`；
   - 确认所有历史外键均为 `ON DELETE RESTRICT`。
3. **补齐后端接口（`api/`）**：
   - 多菜品下单与编辑（同店校验、成交单价快照保留、新增菜品取当前价）；
   - `POST /api/register`、`PATCH /api/me`（注册与改联系方式）；
   - 门店与配送员增删改查接口（`/api/stores`、`/api/couriers`）；
   - `GET /api/orders/{id}`（Q1 订单详情）+ 控制台 SQL 日志开关（如 `TRACELAB_LOG_SQL=1`）；
   - 适配多订单行的 `dispatch` 事务与 `available_batch` 按 `cooked_at` 排序。
4. **升级前端界面（`web/src/`）**：
   - 界面文案统一改为**英文**（状态显示 `Awaiting dispatch` / `In delivery` / `Completed`）；
   - 增加多菜品购物车、多行订单编辑、学生注册/个人资料、管理员门店与配送员管理；
   - 实现订单与批次追溯的双向跳转链接；修复 `OrderCard` 的 `qty` 同步与默认配送员问题。

### 阶段 2（P0｜三套数据集、自动化测试与实验，预计 2–3 小时）
1. **数据集管理与 Makefile 入口**：
   - `make reset-demo`（正式演示集 `demo`）
   - `make reset-example`（示例集 `example`）
   - `make gen-perf`（生成 ~10 万行 `perf` 数据并校验守恒与外键）
2. **编写自动化验证脚本（`scripts/` 或 `api/*_test.go`）**：
   - 覆盖正式 Test Set 13 步、`F-U3★`/`F-U5★`/`F-A6★`、Example Set `F01–F25` & `F-E1–F-E4`、所有边界/越权用例。
3. **运行并留存两大数据库实验**：
   - 反向索引对比实验：保存 `experiments/index_experiment.md` 与原始 `EXPLAIN (ANALYZE, BUFFERS)` 计划文本。
   - 并发发餐实验（`K90` 最后 1 份）：编写可复现脚本，留存双会话时序、响应与数据库终态。

### 阶段 3（P1｜文档打磨、录屏与最终打包，预计 2 小时）
1. 撰写完整的英文 `README.md`（启动、重置数据集、运行测试、复现实验、API 与架构说明）。
2. 从完全干净的环境按 `README.md` 复验一遍（包括 `docker compose down -v`）。
3. 合并最终分支到 `main`，基于最终提交录制 5–6 分钟英文演示视频。
4. 打包检查并提交 Blackboard。

---

## 5. 全面测试清单

### 5.1 正式 Test Set 13 步（`demo` 数据集）
- [ ] **F-U1 / F-U2**：`zhen001` 登录查看订单 → `O501`（In delivery, `M11` × 1, 16 CNY）、`O502`（Awaiting dispatch, `M12` × 1, 18 CNY）。
- [ ] **F-U3★ / F-U4**：尝试修改 `O501` 为 2 份被拒（留存读取状态并拒绝的 SQL）；提前确认 `O502` 收货被拒；原金额/数量/状态不变。
- [ ] **F-U5★**：在 `S11` 下单 `M11` × 2（留存写入订单与行、单价来源与 32 CNY 计算 SQL），记下返回订单号 `O1`。
- [ ] **F-U6 / F-U7**：确认收取 `O501` → 再次查看时 `O501` 为 Completed，`O502` 与 `O1` 为 Awaiting dispatch。
- [ ] **F-A1 / F-A2**：`jia001` 独立无痕窗口登录，按 `Awaiting dispatch` 筛选仅见 `O502`、`O1`。
- [ ] **F-A3 / F-A4**：给 `O1` 分派 `D99` 失败（配送员仍空）；改派 `D11` 成功（状态仍为 Awaiting dispatch）。
- [ ] **F-A5 / F-A6★**：一次发餐中登记 `K31`、`K32` 各 1 份，`O1` 转为 In delivery；展示订单详情查询（Q1）与连接关系，确认金额仍为 32 CNY。

### 5.2 Example Set（`example` 数据集）
- [ ] `F01–F25` 顺序跑通：学生注册、下单、改量后金额 `24 → 36`、同一配送员派两单、临时门店与配送员增删、最终待配送列表为空。
- [ ] `F-E1` 至 `F-E4` 各自重置到题定前态并验证预期报错与数据未污染。

### 5.3 异常、越权与边界测试
- [ ] 重复用户名注册失败、缺必填名称失败、引用不存在配送员失败。
- [ ] 删除已被订单引用的门店/配送员失败（`RESTRICT`）；删除未引用临时门店/配送员成功。
- [ ] 下单 0 份 / 负数 / 小数 / 跨门店菜品全部被拒。
- [ ] 学生越权查询或修改另一学生的订单被拒（返回 404/403）。
- [ ] 菜单改价后，历史订单金额仍按原成交单价显示，不受影响。
- [ ] 批次追溯边界：未使用批次返回 0 单；`L18` 返回 `O501`（1 单 1 路径）；`L17` 返回 `O1`（1 单 2 路径）；新增第二单也用 `L17` 后扩展为 2 单；一锅含 3 种原料时不重复累加出餐份数。

### 5.4 并发与性能实验验证
- [ ] **并发发餐（`K90` 余 1 份）**：
  - T1 提交 → T2 读到 0 份回滚，仅甲进入配送中、乙保持待配送、`K90` 已发量等于产量。
  - T1 回滚 → T2 读到 1 份成功，乙进入配送中。
- [ ] **反向索引实验（`perf` ~10 万行）**：
  - 低频批次与高频批次各测多次，注明冷/热缓存条件；
  - 加索引前后结果集（订单集合与份数）逐行核对一致；
  - 原始 `EXPLAIN (ANALYZE, BUFFERS)` 已保存至仓库。

---

## 6. 5–6 分钟英文视频演示要求与打包清单

### 6.1 视频录制硬性要求
- **语言与时长**：全英文口述，严格控制在 **5–6 分钟**内。
- **版本一致性**：必须使用与最终 Blackboard 提交包**完全相同的 Git 提交版本**录制。
- **画面清晰度**：展示 SQL、终端日志、浏览器 Network/DevTools 与查询结果时适当放大字体，确保助教能看清每一行 SQL 与数字。

### 6.2 推荐分段脚本（总计 ~5:50）

| 时段 | 展示画面 | 英文讲解要点 |
|---|---|---|
| **0:00–2:15** | 学生端浏览器 + 后端 SQL 日志 | 一句话介绍 TraceLab 场景与双角色；依次演示 `F-U1`–`F-U7`；在 **`F-U3★`** 与 **`F-U5★`** 放大展示实际 SQL、参数、成交价来源与状态校验 |
| **2:15–4:00** | 管理员无痕窗口 + SQL 日志 | 依次演示 `F-A1`–`F-A6`；复用 `F-U5` 生成的真实订单号 `O1`；在 **`F-A6★`** 展示多表连接与行级计价（展开两锅后金额仍为 32 CNY） |
| **4:00–5:00** | 终端进程 + 浏览器 Network 面板 + 代码/事务日志 | 展示独立运行的前端、Go 后端、PostgreSQL 进程；跟踪一次发餐 HTTP 请求如何经过鉴权、事务加锁、余量校验、写入 `serving` 与状态更新并返回 |
| **5:00–5:50** | 批次核查页 + 订单详情双向跳转 | 输入 `L17` 展示“1 order, 2 servings, 2 paths”，再对比同菜品订单 `O501`（`L18`）；简短反思：为何按菜名查会误列 `O501`、为何直接宽表求和会重复计费、以及索引/并发实验的关键收获 |
| **5:50–6:00** | 收尾 / 缓冲 | 预留 10 秒剪辑余量（详细 `EXPLAIN` 计划与测试脚本随源码提交复现） |

### 6.3 最终 Blackboard 提交包检查清单
- [ ] 完整源码（`api/`、`web/`、`db/`、`scripts/`、`experiments/`）
- [ ] `compose.yaml`、`Makefile`、锁定依赖（`api/go.sum`、`web/package-lock.json`）
- [ ] 三套数据集（`demo`、`example`、`perf`）与并发实验的重置/运行入口
- [ ] 英文 `README.md`（从解包、启动到双角色登录、运行测试、复现实验的完整命令）
- [ ] `Design.md` 与实际 `EXPLAIN (ANALYZE, BUFFERS)` 实验输出
- [ ] 5–6 分钟英文演示视频（与提交源码同版本）
- [ ] 助教验收终极自测：干净环境跑通两套用例 + 讲清 3 个星标 SQL + 亲自查出 `L17` 的 2 条路径且 `O1` 金额 32 元只算一次
