# GoodJob 移植工作手册

把 Node 版 GoodJob（`packages/backend/src/routes/*.ts`）的端点移植成 Go 端点时的工作规范。
本文自包含；Node 正本不在本仓库内，文中只写行为口径与落点，不依赖外部文件。

范围：一次移植一个业务域（客户、线索、商机……），按「批次」推进——每个批次是一个
功能点、一个提交（`feat(server)` 前缀、中文说明、只 commit 不 push）。

## 1. 一次移植的固定九步（一个批次 = 一个提交）

按顺序闭环，顺序错了最容易漏第三处（摘要没有编译盯着）：

1. **契约**：`docs/contracts/api.md` 加简节。只写端点、响应体形状、错误码、
   分页、鉴权头这类公共约定；**端点级细则（字段缺省、事件文案、校验顺序）不进契约**，
   进本端 AGENTS.md 第 1 节摘要。
2. **dto**：`internal/dto`。请求体用 binding 标签做基础校验（`binding:"required,min=1"`）；
   指针 + `omitempty` 区分「没传」与「空串」（对齐 zod 的 `.optional()` vs `.default("")`）。
   正则类自定义校验放 service 手写。
3. **repository**：`internal/repository`。接口 + gorm 实现；查询原样对齐 Node 的排序
   （无 ORDER BY 就不排序）。ID 由调用方（service）生成后填进 model，repo 不发号。
4. **service**：`internal/service`。业务规则、可见性过滤、事务边界都在这层。
   写端点用 `s.txs.Transaction(ctx, fn)` 包事务（单表写也包），闭包外带出变量。
5. **handler**：`internal/handler`。固定三行：`ctxs.ActorFrom` → `c.Body()` → service。
6. **router**：`internal/server/router.go`。fuego 注册：
   `fuego.Post(s, "/api/xxx", h.X.X, slices.Concat(doc("opId", "中文名", "tag"), secured, errorResponses(http.StatusX...))...)`。
   静态段（`closed`、`bulk-assign`）必须注册在 `{id}` 段之前。
7. **bootstrap**：`internal/bootstrap/app.go` 接线服务构造器；若新加注入依赖，改对应
   `New*Service` 签名并同步测试里的构造调用。
8. **测试**：`internal/service/*_test.go`。用 fake repo + `fakeTxManager`
   （见 `customer_test.go`）走 service 层；对齐 Node 的响应文案与状态码断言。
9. **文档摘要**：`apps/server/AGENTS.md` 第 1 节加端点摘要行；
   `apps/web/AGENTS.md` 第 2 节加消费摘要；`docs/TODO.md` 对应行更新。

收尾：`task -d apps/server test` 与 `task lint` 过了才 commit。

## 2. 复用工具清单（不要再 grep 一遍）

| 工具 | 位置 | 语义 |
|---|---|---|
| `findWritableCustomer` | `internal/service/customer.go`（方法） | 客户可写校验：不存在 → 404「客户不存在」；同团队公池 → 409「公池客户为只读，请先领取后再操作」；canSeeOwner 不过 → 404。基于 `teamCustomers` 全集遍历 |
| `teamCustomers` | `internal/service/customer.go` | 当前身份团队全部客户；平台身份/无团队返回空集 |
| `IsPublicCustomer` | `internal/service/customer_scope.go` | 公池判定（转发 model.IsPublic） |
| `canSeeOwner` | `internal/service`（可见性） | owner/team 可见性，列表与写端点共用口径 |
| `randomSuffix6` | `internal/service/customer.go` | 6 位随机后缀（对齐 `Math.random().toString(36).slice(2,8)`） |
| `ptr[T]` / `ptrS` | `internal/service/lead.go` | 取地址小工具 |
| `dealStageInquiry` | `internal/service/lead.go` | 商机初始阶段「询盘」 |
| `dealToResponse` / `dealEventToResponse` / `decodeDealItems` / `optionalNonEmpty` / `firstTime` / `dealAmountType` | `internal/service/deal.go` | 商机响应映射与 items 解析 |
| `TxManager` | `internal/repository/tx.go` | `Transaction(ctx, fn)`；事务连接放 ctx；嵌套不开新事务 |
| `fakeTxManager` | `internal/service/customer_test.go` | 测试里包事务用 |
| `errs.BadRequest` / `errs.ErrNotFound.WithMsg` / `errs.ErrConflict.WithMsg` / `errs.New(errs.ErrForbidden.Status, msg)` | `internal/pkg/errs` | 错误映射：zod 失败 → 400、find 失败 → 404 带原文案、写冲突 → 409、越权 → 403 |
| `IsPlatformIdentity` | `internal/service` | 平台身份判定（列表/可写一律空集或 404） |

缺的别新造平行实现：先看上表有没有能改造成纯函数共用的
（例如把方法 `findWritableCustomer` 提取成 `findWritableCustomerIn(actor, team, id)` 纯函数，
供其它 service 复用）。

## 3. 横切口径（多文件协作的语义，一次记牢）

### 3.1 权限判定

- 一般写权限：`canManageProspectAssignments`（`internal/service/prospect_assignee.go`）——
  IAM 快照优先（`actor.HasIamPermissions()` 且 `IamPermissions["lead.assign"]` 非空），
  `super_admin` 不放行，legacy `admin`/`manager` 放行。
- scope 类判定仿 `commission.go` 的 `commissionPermissionScope`：IAM 快照带权限时
  看快照 scope 是否含目标值；无快照时按 legacy 角色放宽（admin 全放、manager 看
  org_subtree/tenant、sales 拒绝）；IAM 带权限但当前无 dataScope 解析时**收紧为 false**。

### 3.2 客户成交同步（商机域专用）

成交时写客户：`lifecycle_status="won"`、`won_at` 为空则补 now、`won_by_deal_id`
为空则补 deal.id。用 `CustomerRepository.Update`（整行覆盖，先查后改）。

### 3.3 ID 与时间格式

| 对象 | 格式 | 示例 |
|---|---|---|
| 商机 | `d_%d_%s`（UnixMilli + randomSuffix6） | `d_1796526233000_a1b2c3` |
| 商机事件 | `de_%d_%s` | `de_1796526233000_a1b2c3` |
| deal item | `deal_item_${ts}_${idx}`（idx 从 1 起） | `deal_item_1796526233000_1` |
| 客户 | `c_%d`（UnixMilli） | `c_1796526233000` |
| 时间 | `time.Now().UTC()` | 事件 CreatedAt、StageChangedAt 均如此 |

### 3.4 登记差异（不实现，记 docs/TODO.md）

移植时遇到 Node 有、本仓库明确拆到后面做的能力（如成交副作用反馈、customs-export
生成、商机建议推荐引擎），**当批不实现**，在 `docs/TODO.md` 对应域下拆 F 项登记，
并在执行日志（`.ai/memory/03-execution-log.md`）写一句原因。提交说明里也要带一句。

## 4. 过程记录放哪

每个移植任务在 `.ai/plan/<topic>.md` 建一份过程文件，存放：

- Node 端点逐条 distilled 口径（zod schema 精确规则、事件文案模板、字段赋值顺序）；
- 已核实的 Go 落点（哪个函数、哪一行，供下个批次直接引用）；
- 批次清单与状态。

目的：跨会话续作时只读这一份即可，**不要回读 Node 源码重新核实**。
它是过程记录不是规范，随任务结束归档，不进 AGENTS.md 的文档地图。
