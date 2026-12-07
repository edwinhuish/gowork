# GoWork 移植工作手册（GoodJob → GoWork）

把 Node 版 GoodJob（`packages/backend/src/routes/*.ts`）的端点移植成 GoWork（`apps/server`）端点时的工作规范。
本文自包含；Node 正本不在本仓库内，文中只写行为口径与落点，不依赖外部文件。

范围：一次移植一个业务域（客户、线索、商机……），按「批次」推进——每个批次是一个
功能点、一个提交（`feat(server)` 前缀、中文说明、只 commit 不 push）。

## 1. 一次移植的固定十步（一个批次 = 一个提交）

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
10. **过程文件**：`.ai/plan/<topic>.md` 落 Node 口径 distilled（见第 4 节）。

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

## 2.5 固定代码模式速查（不用回翻现有实现）

### handler 形状（三件套就这三种）

```go
// GET（含 query）：ContextNoBody
func (h *LeadHandler) List(c fuego.ContextNoBody) (dto.LeadListResponse, error) {
    actor, ok := ctxs.ActorFrom(c.Request().Context())
    if !ok {
        return dto.LeadListResponse{}, errs.ErrUnauthorized
    }
    trash := c.QueryParam("trash") == "true"
    leads, err := h.leads.List(c.Request().Context(), actor, trash)
    if err != nil {
        return dto.LeadListResponse{}, err
    }
    return dto.LeadListResponse{Leads: leads}, nil
}

// POST/PATCH（有请求体）：ContextWithBody[dto.XxxRequest]，body 经 c.Body()，
// 解析失败直接返回 err（框架翻 400），不要再自己校验一遍 binding
func (h *LeadHandler) Create(c fuego.ContextWithBody[dto.LeadCreateRequest]) (dto.LeadCreateResponse, error) {
    actor, ok := ctxs.ActorFrom(c.Request().Context())
    if !ok {
        return dto.LeadCreateResponse{}, errs.ErrUnauthorized
    }
    body, err := c.Body()
    if err != nil {
        return dto.LeadCreateResponse{}, err
    }
    result, err := h.leads.Create(c.Request().Context(), actor, body)
    if err != nil {
        return dto.LeadCreateResponse{}, err
    }
    return *result, nil
}

// 路径参数：c.PathParam("id")，与 Body 组合用 ContextWithBody
// 请求体可能缺失的 DELETE：ContextWithBody + 解析失败按空请求处理（见 handler/lead.go Delete）
```

要点：handler 返回 `(业务 dto, error)`，不出现 `response.*`；service 已返回 `*dto.XxxItem`
时解引用回值；错误**原样 return**，不挑状态码。

### dto 形状

- 响应：`XxxListResponse{ Items []XxxItem }` / `XxxItem` 全部显式 json tag（camelCase）。
- 入参：binding 标签做基础校验（`binding:"required,min=1,max=200"`）；「没传」与「空串」
  用 `*string` + `omitempty` 区分（对齐 zod `.optional()` vs `.default("")`）。
- 查询：`XxxListQuery`；**分页 dto 没有公共 `PageQuery`**（模板遗留已删），按契约形状
  在本域 dto 里定义 page/pageSize 或 offset/limit。
- 正则类校验（whatsapp 号码、供应商编码）是自定义 binding 标签，注册在
  `handler/handler.go` 的 `Validator()`；不要在 service 里重复写正则。

### errs 形状（错误只造不映射）

```go
errs.ErrNotFound.WithMsg("线索不存在或无权访问")          // 404 + 文案
errs.ErrConflict.WithMsg("...")                           // 409
errs.New(http.StatusForbidden, "没有指派线索的权限")       // 非常用状态码现造
errs.New(http.StatusBadRequest, "...").WithCode("LEAD_DUPLICATE") // 需要前端分支才带机器码
```

常用值：`ErrNotFound`/`ErrUnauthorized`/`ErrForbidden`/`ErrConflict`/`ErrInternal`；
机器码只有 `INVALID_CREDENTIALS`/`TEAM_EXPIRED` 是全局常量，其余按域内字符串。
400 的参数校验错误不用手造——binding 失败由框架翻；service 里手造 400 用
`errs.BadRequest(msg)`。驱动约束冲突（唯一/外键）已由 gorm 回调统一翻译成 409/400，
service 不再判驱动错误码。

### 测试 helper（internal/server/helpers_test.go，全部现成）

| helper | 签名 | 用途 |
|---|---|---|
| `call` | `internal/server/envelope_test.go`：`(t, srv, method, path, body, token) → (status, header, map[string]any)` | 裸 JSON 响应解析成 map |
| `newTestApp` | `(t, cfgYAML) → (*httptest.Server, *bootstrap.App)` | 真实装配（SQLite+内存缓存）；**标配账号是 `admin@example.com` / `admin123`，role=admin** |
| `newTestServer` | `(t) → *httptest.Server` | 只要 HTTP 服务 |
| `login` | `(t, srv, email, password) → (token, userID)` | 登录拿 Bearer token |
| `createAccount` | `(t, app, email, password, role)` | 直接写库造账号（造 manager/sales/平台身份用） |
| `callWithIdemKey` | 同 call + 幂等 key | 幂等重放用例 |
| `fakeTxManager` | `internal/service/customer_test.go` | service 层单测包事务 |

标准流程：`newTestApp` → `login` → `call`（带 token）→ 断言 status 与 map 字段；
造非 admin 身份用 `createAccount` 再 `login`。service 层单测走 fake repo +
`fakeTxManager`（见 `customer_test.go`），断言文案与状态码对齐 Node。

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
生成、商机建议推荐引擎），**当批不实现**，在 `docs/TODO.md` 对应域下登记一条
（一条一行，带验收），提交说明里也要带一句。

## 4. 过程记录放哪

每个移植任务在 `.ai/plan/<topic>.md` 建一份过程文件（`.ai/` 是本地过程记录目录，被
`.gitignore` 忽略，不是规范文档），存放：

- Node 端点逐条 distilled 口径（zod schema 精确规则、事件文案模板、字段赋值顺序）；
- 已核实的 Go 落点（哪个函数、哪一行，供下个批次直接引用）；
- 批次清单与状态。

目的：跨会话续作时只读这一份即可，**不要回读 Node 源码重新核实**。
它是过程记录不是规范，随任务结束归档，不进文档地图。

## 5. 省上下文纪律（不重复读文件）

会话内反复读同一批实现文件是最常见的超时原因。固定三条：

1. **签名够用就不读实现**：`.ai/doc/<pkg>.txt` 是 `go doc -all` 生成的包级签名摘要
   （errs/ctxs/authz/repository/dto/service），查某个函数签名、错误构造器、repo 方法时
   先看这里；只有要**改**该实现本身才打开源文件。重新生成：`scripts/gen-ai-doc.sh`。
2. **Node 口径只核实一次**：每批次的 Node distilled 写进该批次的 `.ai/plan/<topic>.md`
   （见第 4 节），后续批次引用时只读过程文件，不回读 Node 源码。
3. **模式速查优先**：handler/dto/errs/测试的现成形状在 §2.5，写代码前先对照它，
   不要打开现有 handler/service 逐个「参考风格」。
