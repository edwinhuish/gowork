# 接口契约（前后端公共约定）

**这份文件是接口协议与错误码的唯一正本。** 它是框架侧的评审与对照基准：
形状、码表、字段名先在这里定稿，看 diff 只看这一份。

契约以 GoodJob CRM 既有前端（`apps/web/src`，一行不改地为消费方）与其原后端
（Express + TS）的行为为准。后端（Go / Fuego）照此实现，**不反过来要求前端适配**。

两端各自的 `AGENTS.md` 会**内联一份必要摘要**——不是抄，而是因为端级文档必须自包含
（不得外链到本文件，详见 [`../../AGENTS.md`](../../AGENTS.md) 第 2 节）。所以这类信息一共三处：

- `docs/contracts/api.md`（本文件，正本）
- `apps/server/AGENTS.md`（后端要实现的那份）
- `apps/web/AGENTS.md`（前端要消费的那份）

三处冲突时**以本文件为准**，并视为文档 bug：当次改动顺手修正端级摘要里的那一句。

## 1. 传输层

| 项 | 约定 |
|---|---|
| 前缀 | 业务接口直接挂在 `/api` 下（无版本段），如 `/api/auth/login`、`/api/customers` |
| 方法 | `GET/POST/PUT/PATCH/DELETE`；前端以 `fetch` 直接发相对路径 |
| 请求体 | `application/json`（`FormData` 上传由前端跳过 `Content-Type` 注入） |
| 成功响应 | **裸 JSON**：接口约定的对象直接作为响应体顶层，**没有 `code`/`message`/`data` 信封** |
| 失败响应 | `{"message": "...", "code?": "..."}`；`code` 是可省略的字符串机器码，没有 request_id |
| 鉴权 | 会话 cookie + 可选 Bearer；详见第 3 节 |
| 请求 ID | `X-Request-ID` 仅写进响应头与日志，供排查；**响应体里没有**，前端不消费 |
| 开发期代理 | Vite 把 `/api` 代理到 `127.0.0.1:8080`，前端代码里永远用相对路径 |

## 2. 响应体

### 2.1 成功：裸 JSON

接口自己的形状直接作为顶层，没有外层包装：

```json
// GET /api/auth/me
{ "user": { "id": "u-1", "name": "张三", "email": "a@b.com", "role": "admin", ... } }

// GET /api/customers
{ "customers": [], "mineCount": 0, "publicCount": 0 }

// POST /api/auth/login
{ "token": "...", "csrfToken": "...", "user": { ... } }
```

字段命名线上**一律 `camelCase`**（原 GoodJob 即如此），与 Go 侧 `dto` 的 json tag 逐字段对应。

### 2.2 失败：`{message, code?}`

```json
{ "message": "邮箱或密码错误", "code": "INVALID_CREDENTIALS" }
```

| 字段 | 说明 |
|---|---|
| `message` | 给人看的文案，前端可直接展示（`api()` 把它放进 `Error.message`） |
| `code` | 可省略的字符串机器码；前端按它在 `loginWithPassword` 等场景分支 |

没有 `data`、没有数字业务码、没有 `request_id`。HTTP 状态码直接表达类别（见第 4 节）。

## 3. 鉴权与会话

### 3.1 登录

`POST /api/auth/login`，入参 `{"email","password"}`（无数用户名；`email` 先 `trim + 小写`比对）。

成功返回 `{token, csrfToken, user}`，并下发两枚 cookie。前端 `loginWithPassword` 只读其中的
`user`（`token` 与 `csrfToken` 主要供 Bearer 客户端与调试使用，多出的字段会被忽略）：

| cookie | HttpOnly | 用途 |
|---|---|---|
| `gj_session` | 是 | 会话令牌（JWT），浏览器自动随请求携带，JS 读不到 |
| `gj_csrf` | 否 | CSRF 令牌，前端 `cookieValue("gj_csrf")` 读出后写进 `x-csrf-token` 头 |

两枚 cookie 均：`Path=/`、`SameSite=Strict`、`Max-Age=8h`；`Secure` 由部署环境决定
（生产 HTTPS 为 true，本地 http 为 false）。

### 3.2 JWT

`HS256`；`iss=goodjob-crm`、`aud=goodjob-crm-web`、`sub=用户ID`、`jti=会话ID`、
`ver=用户 authVersion`。有效期内每次请求校验 `ver` 是否与库中一致——改密码 / 停用即失效。

### 3.3 令牌来源与 CSRF

- 来源：`Authorization: Bearer <token>` 优先，`gj_session` cookie 兜底。
- **CSRF**：令牌来自 cookie 且方法是写方法（非 `GET/HEAD/OPTIONS`）时，要求
  `x-csrf-token` 头与 `gj_csrf` cookie 相等（常数时间比较）。失败返回 `403`
  `{"message":"安全校验失败，请刷新页面后重试"}`，并重新下发 `gj_session`。
- Bearer 来源不做 CSRF 校验（非浏览器客户端不会自动带 cookie）。

### 3.4 身份相关接口

| 接口 | 返回形状 |
|---|---|
| `GET /api/auth/me` | `{user: publicUser}`，前端启动判断登录态 |
| `GET /api/profile` | `{user: accountUser}`，多出 `status/expiresAt/expired/daysLeft` |
| `GET /api/accounts` | `{accounts: accountUser[]}` |
| `GET /api/iam/capabilities` | `{snapshot: IamCapabilitySnapshot}` |
| `POST /api/auth/logout` | `{ok: true}`，清 cookie 并失效会话（需登录） |

`publicUser` 字段：`id`（字符串）、`name`、`email`、`role`、`teamId`、`avatar`、
`authVersion`，以及账号/邮箱配置类字段（`outboundEmail` 等，见 `dto.UserResponse`）。
`password_hash` 永不出现在任何响应里。`role` 取
`super_admin/admin/manager/sales`，`status` 取 `active/disabled`。

## 4. HTTP 状态码

| HTTP | 语义 | 典型场景 |
|---|---|---|
| 200 | 成功 | 所有成功响应 |
| 400 | 参数错误 | 绑定失败、业务校验不通过 |
| 401 | 未登录 / 凭据错 / 账号过期 | 缺令牌、令牌失效、密码错、账号过期 |
| 403 | 无权限 / CSRF 失败 | 角色不够、`x-csrf-token` 不匹配 |
| 404 | 资源不存在 | 按 id 查不到 |
| 413 | 请求体过大 | 超过上限，中间件直接拒绝 |
| 429 | 登录过于频繁 | 同一邮箱连续失败超过阈值后锁定 |
| 500 | 服务内部错误 | 非业务错误统一折叠为「服务器内部错误」，真实原因只进日志 |
| 504 | 超时 | ctx 截止时间到 |

### 4.1 机器码 `code`

| code | HTTP | 语义 | 前端处理 |
|---|---|---|---|
| `TEAM_EXPIRED` | 401 | 团队/账号已过有效期 | 原样展示 `message`，提示续期 |
| `INVALID_CREDENTIALS` | 401 | 邮箱或密码错误 / 账号停用 | 展示「邮箱或密码错误」 |
| `CUSTOMER_DUPLICATE` | 409 | 团队内「公司名+国家」重复（客户创建查重） | 原样展示 `message`（含重复客户名与国家） |
| `SUPPLIER_DUPLICATE` | 409 | 团队内「公司名+国家」重复（供应商创建查重） | 原样展示 `message`（含重复供应商名与国家） |
| `SUPPLIER_CODE_DUPLICATE` | 409 | 团队内供应商编码已被占用 | 原样展示 `message`，提示换编码 |
| `LEAD_DUPLICATE` | 409 | 团队内「公司名+国家」重复（线索创建查重） | 原样展示 `message`（含重复线索名与国家） |

除上述外不新增机器码：其余失败单凭 HTTP 状态码 + `message` 即可区分。

### 4.2 数据库约束错误的通用映射

数据库层的约束冲突由后端统一翻译，**前端拿到的永远是业务错误体**，不会出现原始驱动
错误折成的 500：

- 唯一键冲突（MySQL 1062 / SQLite `UNIQUE constraint failed`）→
  `409 {"message":"…唯一字段与已有记录重复…","code":可选}`；有业务语义的端点自带
  专属文案与机器码（如 `CUSTOMER_DUPLICATE`），没有的用通用文案。
- 外键失败（MySQL 1452 / SQLite `FOREIGN KEY constraint failed`）→
  `400 {"message":"关联数据不存在或已被引用，请检查关联的记录"}`（删除被引用记录时
  文案为「数据仍被其它记录引用，请先解除关联后再删除」，状态码同为 400）。
- 该映射是兜底规则：端点章节写明的专属 409/400（查重、终态冲突等）优先于本节。

### 4.3 登录锁定

同一邮箱连续失败达到阈值（5 次）后，下一次尝试返回 `429`
`{"message":"登录尝试过于频繁，请稍后再试"}`，期间不比对密码；登录成功清零。
语义是「已记满 N 次之后的下一次拦截」，因此前 5 次如实返回 401，第 6 次才 429。

### 4.4 写端点幂等重放（后端通用机制）

所有需登录的写端点支持 `Idempotency-Key` 请求头（TODO B6 引入；Go 后端独有，
原 GoodJob 没有该头，前端不传时行为与从前完全一致）：

- 键由客户端生成（UUID 等），**同一次操作内不变**；服务端按键 + 用户 + 方法 + 路径
  判重，键按用户隔离，不同用户同键互不影响。
- 首次执行后缓存响应（含状态码）24 小时；TTL 内带同键重放，**回放首次响应且不再
  执行**——即使请求体改过。适用于网络超时后的自动重试场景。
- 同键请求**正在处理中**的并发重放返回 `409`
  `{"message":"相同幂等键的请求正在处理中，请稍后重试"}`。
- 键超过 200 字符返回 `400 {"message":"幂等键无效：长度须在 1-200 之间"}`。
- 不带键的请求原样穿过；缓存故障时放行执行（fail-open），只是失去重放保护。
- 端点自身的业务幂等（如待办 `triggerKey`）与本机制相互独立：前者键在请求体里、
  语义按业务定义，键在请求头里、语义永远是「同一次 HTTP 操作」。

## 5. 客户列表（已接真实查询）

`GET /api/customers?scope=mine|public|team`

| 项 | 约定 |
|---|---|
| `scope` | 缺省 `mine`（空串也按 `mine`）；`mine` 与 `team` 语义相同（见下方可见性） |
| 非法 `scope` | `400 {"message":"客户范围参数无效"}` |
| 成功响应 | `{"customers":[Customer...],"mineCount":n,"publicCount":n}`；`customers` 永远是数组 |

可见性规则（照搬 GoodJob `server-core.ts` 的 legacy 角色口径）：

- 平台运营身份（`iamSource == "platform"`，或 `iamSource` 为空且 `role == "super_admin"`）：
  `customers` 为 `[]`，两个计数均为 0。
- 其余身份：`mine` / `team` = 团队内、不属于公池、且 `canSeeOwner` 通过；
  `public` = 团队内的公池客户。
  `canSeeOwner`：`super_admin` 全可见；`admin` / `manager` 限同团队；其余只看本人名下。
- `mineCount` / `publicCount` **与 `scope` 无关**，永远是「我的」与「公池」两份口径的条数。

`Customer` 顶层字段与前端 `apps/web/src/modules/models.ts` 的 `Customer` 一一对应（camelCase），
含派生字段：`pipelineStage` / `pipelineAmount` / `activeDealCount` / `activities` /
`lastActivityAt` / `pendingIntelligence` / `pendingIntelligenceCount` / `wonDealCount` /
`wonDealAmount` / `lastWonAt` / `hasWonDeal` / `lifecycleStatus` / `grade` / `ownerName` /
`whatsappPhone` / `previousOwnerName` / `releasedByName` / `poolStatus`（`"owned"|"public"`）。
时间字段为 UTC 毫秒 ISO 串（`2006-01-02T15:04:05.000Z`），可缺省的时间为 `null`。

已知差异：`pendingIntelligence[]` 目前只透出库表已有的列（`id` / `teamId` / `ownerId` /
`customerId` / `status` / `createdAt`），Node 侧的 `sourceLabel`、`suggestedFields`、
`evidenceRefs` 等展示字段本服务库表暂无对应列，属待补项（登记在 `.ai/memory/03-execution-log.md`）。

## 5b. 客户写端点（已接真实查询）

`Customer` 形状与第 5 节完全一致（含全部派生字段）。

### 5b.1 `POST /api/customers` 创建客户

| 字段 | 约束 | 缺省 |
|---|---|---|
| `company` | 必填，min1 | — |
| `country` | min1 | `"未知"` |
| `contact` | min1 | `"待维护"` |
| `whatsapp` | trim 后须匹配 `^\+[1-9]\d{6,14}$` 或空串 | `""` |
| `wechat` | trim，max100 | `""` |
| `otherNotes` | trim，max2000 | `""` |
| `stage` | min1 | `"询盘"` |
| `amount` | 非负整数 | `0` |
| `health` | 0–100 整数 | `72` |
| `source` | trim，max120 | `"手动新增"` |
| `companyFullName` | trim，max200 | `""` |
| `grade` | `A/B/C/D` | `"C"` |
| `lifecycleStatus` | `open/won` | `"open"` |
| `billingName` / `billingAddress` / `documentContact` | 字符串 | `""` |
| `contactRemark` | max500 | `""` |
| `nextReminder` | trim，max100 | `"明天 10:00"` |
| `phone` / `email` / `website` / `defaultPortDischarge` / `defaultIncoterm` / `defaultPaymentTerm` | 字符串 | `""` |

- 服务端补齐：`companyFullName` 缺省时依次回退 `billingName` → `company`；`billingName` 缺省时回退 `companyFullName`。
- `lifecycleStatus = "won"` 时补 `wonAt = now`；`ownerId` / `teamId` 取登录身份；`wecomBound` 固定 `false`。
- 成功响应 `{"customer": Customer}`。
- 查重：`company` trim 非空时按**团队**口径比对「公司名 + 国家」（各 trim、压平空白、忽略大小写）。
  重复 → `409 {"message":"客户已存在：「X」（Y）已在客户列表中，不能重复添加","code":"CUSTOMER_DUPLICATE"}`，
  其中 `Y = country || "国家未知"`。Node 参考实现还会回 `existingId`，但前端从未消费，
  Go 侧不透出该字段（机器码字段名按本项目错误体约定为 `code`，Node 是 `errorCode`）。

### 5b.2 `PATCH /api/customers/{id}` 更新客户

全部字段同 5b.1 但**全部可选**，另加 `wecomBound`（布尔，可选）。语义：

- `companyFullName` / `billingName` 互推：传了 `companyFullName` → `billingName = companyFullName || 旧billingName || company`；
  只传 `billingName` → `companyFullName = billingName || 旧companyFullName || company`。
- `lifecycleStatus = "won"` → `wonAt` 已有则保留、没有则补 now；`= "open"` → 清 `wonAt` 与 `wonByDealId`。
- 可见性：客户不存在、公池且非同团队（或平台身份）、或 `canSeeOwner` 不通过 → 一律 `404 {"message":"客户不存在"}`；
  公池且同团队非平台身份 → `409 {"message":"公池客户为只读，请先领取后再操作"}`。
- 成功响应 `{"customer": Customer}`。不查重（Node 亦不查）。

### 5b.3 `POST /api/customers/bulk-delete` 批量删除

- 入参 `{"ids": string[]}`，min1 max200；服务端先去重。
- 删除口径：命中 ids 且**非公池**且 `canSeeOwner` 通过的客户；一条都删不了 → `404 {"message":"未找到可删除的客户"}`。
- 级联删除：跟进记录（customer_activities）、智能建议（customer_intelligence_suggestions）、
  商机（deals）及这些商机的全部事件（deal_events）。
- 待办清理：仅清理**当前用户本人**的待办中，`related` 或 `title` 含已删客户名的记录。
- 成功响应 `{"deleted": Customer[], "customers": Customer[]}`（`deleted` 是被删客户的完整派生形状，
  `customers` 是删除后「我的」可见客户的完整派生列表，与 `GET /api/customers?scope=mine` 同口径）。

### 5b.4 `POST /api/customers/{id}/activities` 新增跟进

| 字段 | 约束 | 缺省 |
|---|---|---|
| `type` | `call/email/whatsapp/wechat/meeting/note` | 必填 |
| `content` | trim，min1 max2000 | 必填 |
| `nextReminder` | trim，max100 | `""` |

- 客户可见性同 5b.2（404/409 语义一致）。
- `operatorId` 取登录身份；`nextReminder` 非空时**同步更新客户**的 `nextReminder`。
- 成功响应 `{"activity": CustomerActivity, "customer": Customer}`；
  `CustomerActivity`：`id`/`customerId`/`type`/`content`/`operatorId`/`operatorName`/`nextReminder`/
  `createdAt`，`updatedAt`/`editedBy` 编辑过才出现（与第 5 节的活动形状一致）。

## 5c. 供应商（已接真实查询）

`Customer`| `Supplier` 形状与前端 `apps/web/src/modules/models.ts` 的 `Supplier` 一一对应
（camelCase）：`id`/`ownerId`/`teamId`/`code`/`company`/`companyFullName`/`country`/`category`/
`contact`/`phone`/`email`/`wechat`/`website`/`address`/`paymentTerm`/`leadTimeDays`/
`grade`/`status`/`source`/`remark`/`createdAt`/`updatedAt`。时间字段为 UTC 毫秒 ISO 串。

**归属口径（与客户的关键差异）**：供应商是公司共享的团队资产——全部读写只按 `teamId`
过滤，**不做** ownerId / canSeeOwner / 公池那套归属流转；`ownerId` 只是录入人（创建人
离职停用后供应商不消失）。

### 5c.1 `GET /api/suppliers` 列表

- 按登录身份的团队取全量，`ORDER BY updated_at DESC`。
- 成功响应 `{"suppliers": Supplier[]}`；空时为数组 `[]`。

### 5c.2 `POST /api/suppliers` 创建

| 字段 | 约束 | 缺省/清洗 |
|---|---|---|
| `code` | max40，字符集 `A-Z a-z 0-9 . _ -`（清洗后允许） | trim→大写→剔非法字符→截40；空串 =「没填」→ 自动生成 `SUP-0001` 顺延（团队内，只认 `^SUP-\d{1,9}$` 参与顺延，人工码不参与） |
| `company` | 必填 min1 max200 | trim |
| `companyFullName` | max200 | 留空回落 `company`（单据抬头不能是空白） |
| `country` / `contact` / `phone` / `wechat` / `paymentTerm` / `source` | 分别 max80/120/80/80/200/120 | trim；`source` 创建缺省 `"手动新增"` |
| `category` / `email` / `website` / `address` / `remark` | 分别 max300/160/255/500/2000 | trim（`remark` 不 trim，只截长） |
| `leadTimeDays` | 整数 0–3650 | 负数/NaN → 0（floor） |
| `grade` | `A/B/C/D` | 清洗大写，非法值 → `"C"` |
| `status` | `active/evaluating/paused` | 清洗小写，非法值 → `"active"` |

- `id` 形如 `sup_<uuid>`；`ownerId` / `teamId` 取登录身份。
- 查重：按**团队**口径比对「公司名 + 国家」（key：company trim 后**整段删除空白** +
  小写，与客户域「压平成单空格」的归一化不同）；重复 →
  `409 {"message":"供应商已存在：「X」（Y）已在供应商库里","code":"SUPPLIER_DUPLICATE"}`，
  其中 `Y = country || "国家未登记"`（Node 回 `existingId`，前端未消费，Go 不透出）。
- 撞码：人工编码团队内已存在 →
  `409 {"message":"供应商编码「X」已被占用，请换一个","code":"SUPPLIER_CODE_DUPLICATE"}`；
  自动码并发撞号顺延重试一次。
- 成功响应 `{"supplier": Supplier}`。

### 5c.3 `PATCH /api/suppliers/{id}` 更新

全部字段同 5c.2 但全部可选；语义：

- 未提交的字段保留原值（指针区分「没传」与「传了零值」）。
- `code` 提交空串或清洗后为空 → **保留原编码**，绝不把编码改成空。
- `companyFullName` 提交空串 → 回落 `company`。
- 不存在 → `404 {"message":"供应商不存在或无权访问"}`（只按团队过滤，无可见性判断）。
- 改码撞号 → 409 `SUPPLIER_CODE_DUPLICATE`（同 5c.2）。
- 成功响应 `{"supplier": Supplier}`。不查重（Node 亦不查）。

### 5c.4 `POST /api/suppliers/bulk-delete` 批量删除

- 入参 `{"ids": string[]}`，min1 max200；服务端先去重。
- 删除口径：命中 ids 且**属于本团队**的供应商（无 owner / 公池过滤）；一条都删不了 →
  `404 {"message":"未找到可删除的供应商"}`。
- 附件引用清理：Node 删除后调 `files.removeReferencesForEntity("supplier", id)` 清文件引用；
  本服务暂无文件引用体系，该级联暂缺（引入文件引用时补）。
- 成功响应 `{"deleted": string[], "suppliers": Supplier[]}`——注意与客户域不同：
  `deleted` 是**被删 id 数组**，`suppliers` 是删除后本团队全量列表（同 5c.1 口径）。

## 6. 线索列表（已接真实查询）

`GET /api/leads`（回收站：`GET /api/leads?trash=true`）

| 项 | 约定 |
|---|---|
| `trash` | 只认字符串 `"true"`（其它取值、缺省都按未回收处理） |
| 成功响应 | `{"leads":[Lead...]}`；`leads` 永远是数组；回收站复用同一形状 |
| 排序 | 未排序保证由库 `ORDER BY created_at DESC` 给出（与 Node 一致） |

可见性（照搬 GoodJob `routes/leads.ts`）：非平台身份按团队取全集，再按 `canSeeOwner` 过滤
（与客户列表同一规则：`super_admin` 全可见；`admin`/`manager` 限同团队；其余只看本人名下）。
平台身份（`iamSource == "platform"`，或 `iamSource` 为空且 `role == "super_admin"`）返回 `{"leads":[]}`。
过滤后按 `trash` 二选一：`trash=true` 取 `deletedAt` 非空的，否则取未回收的。

`Lead` 字段与 Node 的 `Lead` 一一对应（camelCase），**无派生字段、不补姓名**：
`id`/`company`/`contact`/`country`/`email`/`phone`/`wechat`/`source`/`sourceType`/
`sourceChannel`/`sourceCampaign`/`externalId`/`sourceUrl`/`intent`/`stage`/`status`/
`ownerId`/`teamId`/`estimatedAmount`/`nextFollowAt`/`lastActivityAt`/`remark`/
`inquiryContent`/`convertedCustomerId`/`convertedDealId`/`lastEmailReplyAt`/
`deletedAt`/`deletedReason`/`deletedBy`/`purgeAt`/`statusBeforeDelete`/`assignedBy`/
`assignedAt`/`assignmentFrom`/`assignmentNote`/`createdAt`。
空串兜底与 Node 读库一致：`intent` 空→`"中"`、`stage` 空→`"新线索"`、`status` 空→`"new"`、
`sourceType` 空→`"outbound"`、`sourceChannel` 空→`"manual"`。
`deletedAt`/`purgeAt`/`assignedAt` 无值为 `null`，有值为 UTC 毫秒 ISO 串；
`lastEmailReplyAt`/`statusBeforeDelete` 无值时**不出现该键**。

## 6b.1 商机列表（已接真实查询）

`GET /api/deals`

| 项 | 约定 |
|---|---|
| 成功响应 | `{"deals": [Deal...], "events": [DealEvent...]}`；两段永远是数组 |
| deals 顺序 | **不排序**（对齐 Node 的 `SELECT * FROM deals`，原样返回） |
| events 顺序 | 按 `createdAt` 倒序；只包含「可见商机」的事件 |
| 可见性 | 同线索/客户：非平台身份按团队取，`canSeeOwner` 过滤；平台身份两段都为空 |

`Deal` 与 Node 的 `Deal` 一一对应（camelCase），不裁剪字段：
`id`/`customerId`/`title`/`stage`/`product`/`quantity`/`unitPrice`/`items`/`amount`/`currency`/
`amountType`/`ownerId`/`teamId`/`nextAction`/`nextActionAt`/`expectedCloseAt`/`stageChangedAt`/
`closedAt`/`archivedAt`/`wonReason`/`lostReason`/`lostReasonCategory`/`revisitAt`/`orderId`/
`packagingPlanId`/`updatedAt`。派生兜底与 Node 读库一致：`currency` 空→`"USD"`、
`nextAction` 空→`"安排下一步跟进"`、`amountType` 空→按阶段推导（成交→`won`、已报价/样品/谈判→`quoted`、否则 `estimate`）、
`stageChangedAt` 空→服务端当前时间；`items` 由 `items_json` 解析，逐项过滤空 `product`、缺 `id` 补 `deal_item_<序号>`。
`closedAt`/`archivedAt`/`revisitAt`/`wonReason`/`lostReason`/`lostReasonCategory`/`orderId`/`packagingPlanId`
无值时**不出现该键**。

`DealEvent`：`id`/`dealId`/`type`（库列 `event_type`）/`content`/`operatorId`/`operatorName`/
`fromStage`/`toStage`/`nextAction`/`nextActionAt`/`relatedDocumentId`/`createdAt`。
`operatorName` = 用户姓名，查不到时回退 `"未知操作人"`；`fromStage`/`toStage`/`nextAction`/
`nextActionAt`/`relatedDocumentId` 无值时不出现该键。

## 6b.2 商机创建与编辑（已接真实写入）

`POST /api/deals`、`PATCH /api/deals/{id}`

| 项 | 约定 |
|---|---|
| 请求体 | 必填 `customerId`/`title`/`product(1..200)`/`nextAction`/`nextActionAt`；可选 `items(1..50 行，行内 product 必填、quantity>0)`、`amount`、`currency(^[A-Z]{3}$，缺省 USD)`、`expectedCloseAt(缺省 "")`、`packagingPlanId(max80)`；PATCH 同形状但不收 `recommendationId` |
| 派生口径 | `product`=去重名称汇总（≤2 个 join「、」，>2 个取前 2 加「 等 N 项」）；`quantity`=Σitems；`unitPrice`=单条取该条否则 0；`amount` 有 items 用 Σq*p 否则提交值否则 q*p（round2）；`stage`=询盘；`amountType`=estimate；`ownerId`/`teamId` 取所选客户 |
| 成功响应 | POST `{"deal": Deal, "recommendation": null}`；PATCH `{"deal": Deal}` |
| 错误 | 客户不可写 404「客户不存在」/409「公池客户为只读，请先领取后再操作」；PATCH 商机查不到或不可见 404「商机不存在」、已归档 400「已归档商机不能编辑」、currency 非法 400 |
| 事件流 | POST 建 `type=created`（`创建商机并关联客户 <company>`）；PATCH 有变化才建 `type=updated`（客户/金额/下一动作三段文案 join「；」） |
| 事务 | 写路径整体包事务（deal + event 原子落库） |

`packagingPlanId` PATCH 时只有明确传了才改（不传保持原值，传空串清空）；
`recommendationId` 当前透传忽略（商机建议引擎未移植，恒返回 `recommendation: null`）。

## 6b.3 商机阶段流转与丢单（已接真实写入）

`PATCH /api/deals/{id}/stage`、`POST /api/deals/{id}/lost`

| 项 | 约定 |
|---|---|
| stage 请求体 | 必填 `stage(1..200)`/`result(1..2000)`；可选 `nextAction(1..200)`/`nextActionAt(1..200)`/`expectedCloseAt`/`transitionReason(1..2000)`/`wonReason(1..2000)` |
| stage 校验顺序 | 404「商机不存在」（不可见同 404）→ 客户不可写 404/409 → 400 已归档 → 400 目标为「成交/丢单」用 lost 语义外的路径（丢单目标直接 400；成交走本端点，丢单走 lost）→ `distance == 0` 400「请选择不同的目标阶段」→ `distance > 1` 且无 override 权限或缺 `transitionReason` 400「默认只能相邻推进，请填写变更原因或联系管理员」→ `distance < 0` 且缺 reason 400 → 目标 index ≥ 2（已报价及以后）且缺 `expectedCloseAt` 400「…预计成交日期…」→ 目标为成交且缺 `wonReason` 400「确认成交必须填写客户确认依据」 |
| stage 距离口径 | 活跃阶段序 `询盘,已联系,已报价,样品,谈判,成交`（丢单不在此列）；**样品(3)→成交(5) 距离为 2，必须先过谈判**。override 权限：IAM 快照 scope 含 `org_subtree`/`tenant` → 有；无快照 → admin/manager 有、sales 无；带快照但无该权限 → 无 |
| stage 更新 | `stage`/`stageChangedAt=now`/`nextAction`/`nextActionAt`；`expectedCloseAt` 仅非空时覆盖；index ≥ 2 → `amountType=quoted`；成交 → `amountType=won`/`closedAt=now`/`wonReason`；**成交副作用（`recordAcquisitionOutcomeFeedback`/`ensureOrderForWonDeal`）与客户 `lifecycle=won` 同步：本提交完成客户同步，前两者拆到批次 F** |
| stage 成功响应 | `{"deal": Deal, "customer": Customer 或 null}`——**不论是否成交都带 customer**（成交时含 `lifecycleStatus=won`/`wonAt`/`wonByDealId` 同步结果），由完整派生视图组装 |
| stage 事件 | `type` 按 `dealEventTypeForStage`：已报价→`quote`、样品→`sample`、谈判→`negotiation`、成交→`won`、其余→`stage`；`content = result +（transitionReason ? `；变更原因：${r}` : ""）+（wonReason ? `；成交依据：${w}` : ""）` |
| lost 请求体 | 必填 `category(1..80)`/`reason(1..2000)`；可选 `revisitAt` |
| lost 校验 | 404 → 400 已归档 → 400 已成交「已成交商机不能标记丢单」；**已丢单可重复丢单（不拦）**；不校验客户可写 |
| lost 更新 | `stage=丢单`/`stageChangedAt=now`/`closedAt=now`/`lostReasonCategory`/`lostReason`/`revisitAt`（空→不动）/`nextAction = revisitAt ? 按复访日期重新评估需求 : 完成丢单复盘`/`nextActionAt = revisitAt`（空→不动） |
| lost 事件 | `type=lost`，`content = ${category}：${reason}` +（revisitAt ? `；计划 ${revisitAt} 复访` : ""） |
| lost 成功响应 | `{"deal": Deal}` |
| 事务 | 两条端点的 deal/customer 更新与事件同事务 |

## 6b.4 商机进展记录与胜率（已接真实实现）

`POST /api/deals/{id}/events`、`GET /api/deals/{id}/win-probability`

| 项 | 约定 |
|---|---|
| events 请求体 | 必填 `type`（oneof `follow_up/quote/sample/negotiation/payment`）、`content(1..2000)`、`nextAction(1..200)`、`nextActionAt`；记录进展必须同步下一动作 |
| events 校验 | 404「商机不存在」→ 客户不可写 404/409 → 400「已归档商机不能记录新进展」 |
| events 更新 | deal.nextAction/nextActionAt/updatedAt；`type=payment` 时事件 content 追加「（销售记录，未经财务核销）」；事件 `fromStage=toStage=当前阶段`（不推进阶段） |
| events 响应 | `{deal, event}` |
| win-probability | 只读；404（不可见同）；五因子：阶段基准（询盘5/已联系15/已报价30/样品50/谈判75/成交100/丢单0，未知10）×0.35、客户历史成交率（同客户其它商机，排除自身）×0.20、近7天跟进次数×20 封顶100 ×0.20、金额与同币种已成交均价比（0.5-2→80/0.3-3→60/否则30，无均价→50）×0.10、当前阶段停留 100-5×天数 夹[10,100] ×0.15；总分 round 后夹 [1,99] |
| win-probability 响应 | `{winProbability, factors[5]{name,score,description}, advice, isClosed}`；isClosed = 成交或丢单；advice 按 Node 顺序拼接（阶段建议 + 低频跟进 + 高/低成交率 + 停留超14天） |

## 6b.5 商机归档 / 恢复 / 复制 / 关闭列表（已接真实实现）

`POST /api/deals/{id}/archive`、`POST /api/deals/{id}/restore`、`POST /api/deals/{id}/duplicate`、`GET /api/deals/closed`

| 项 | 约定 |
|---|---|
| archive | 404 → 400「只有成交商机可以归档」；只改 `archivedAt=now` 并记 `archived` 事件（content「成交商机已归档」）；响应 `{deal}` |
| restore | 404 → 400「该商机不在归档状态」；只取消归档标记，**阶段不变（仍是成交/丢单）**，佣金/客户成交状态/报表一律不动；记 `restored` 事件「归档商机已恢复（仅取消归档，阶段与关联数据未变更）」；响应 `{deal}` |
| duplicate | 404 → 400「已归档商机不能复制，请先在关闭商机列表恢复」→ 客户可写 404/409；明细重发新 `deal_item_` id、标题加「（副本）」按 rune 截 200、阶段回询盘、`amountType=estimate`、closedAt/wonReason/lostReason/revisitAt/archivedAt 清空、nextAction 缺省「跟进商机」/nextActionAt 缺省今天；记 `created` 事件「复制自商机「X」，从询盘重新开始；原商机的时间线与单据不随复制」；响应 `{deal}`（副本） |
| closed 查询 | `page`(≥1)/`pageSize`(5..50)/`keyword`/`status`(all|成交|丢单|archived)/`stage`(all|成交|丢单)/`month`(YYYY-MM)；范围=可见且 stage∈{成交,丢单}；keyword 匹配标题+产品+客户公司+客户国家+丢单分类（小写包含）；month 匹配 `closedAt||archivedAt` 前 7 位 |
| closed 排序分页 | 按 `closedAt||archivedAt` 倒序（RFC3339 字符串比较，对齐 Node localeCompare）；分页切片 |
| closed 响应 | `{deals[], total, page, pageSize, counts{won,lost,revisit,archived}}`；counts 基于过滤后全集（revisit=丢单且有 revisitAt） |

## 6b.6 商机删除（已接真实实现）

`DELETE /api/deals/{id}`

| 项 | 约定 |
|---|---|
| 校验 | 404「商机不存在」→ 有关联单据 400「该商机关联了 N 份单据（PI xxx、CI yyy[、zzz][ 等]），请先处理关联单据再删除商机」（列前 3 份 type+编号） |
| 级联 | 删除商机本体 + 事件流 + 挂在该商机上的待办，同一事务 |
| 响应 | `{ok: true, removed: {events, todos, quoteHistory}}`；quoteHistory 本库无对应表恒为 0（登记差异），events 计数当前恒 0（前端事件流随商机消失，计数展示可忽略） |

## 6b.7 商机包装方案关联与报关资料预生成（已接真实实现）

`PATCH /api/deals/{id}/packaging-plan`、`POST /api/deals/{id}/generate-customs`

| 项 | 约定 |
|---|---|
| packaging-plan 请求体 | `{planId}`（trim 后 max 80；空串=解除关联） |
| packaging-plan 校验 | 404「商机不存在」→ 400 已归档 → 客户可写 404/409 → planId 非空时查方案库：**本库无包装方案库，恒 503「包装方案库不可用」**（与 Node 仓储缺失同口径）；方案存在性 404 分支待方案库落地后启用 |
| packaging-plan 事件 | 关联值变化才记 `updated` 事件：关联=「关联包装方案「名称」」、解除=「解除包装方案关联」 |
| packaging-plan 响应 | `{deal}` |
| generate-customs | 只读预生成；404「商机不存在」→ 客户缺失 404「请先关联客户」；单据源=关联 PI/CI 里 approved/exported 优先、再按 updatedAt 倒序取第一份，无则回退 `{type:"deal", label:"商机资料（未找到关联 PI/CI）"}` |
| generate-customs 响应 | `{customsDocument, customer, deal, source}`；customsDocument 为报关要素摘要（客户公司/国家、商机标题/产品/数量/金额/币种、来源标注、生成时间）；完整报关单据生成属单据域，端点只提供商机侧取数骨架（登记差异） |

## 6c. 待办列表（已接真实查询）

`GET /api/todos`

| 项 | 约定 |
|---|---|
| 成功响应 | `{"todos":[Todo...]}`；永远是数组 |
| 可见性 | **只看本人**（`canSeePersonalData`：`todo.ownerId === 当前用户 id`），与角色/团队无关；平台身份返回空列表 |
| 排序 | `done ASC, created_at DESC`（未完成在前，同序内新创建的在前） |

`Todo` 字段与 Node 的 `Todo` 一一对应（camelCase），不裁剪：
`id`/`title`/`type`/`priority`/`status`/`pinState`/`sortOrder`/`dueAt`/`ownerId`/`teamId`/
`related`/`done`/`impactAmount`/`createdAt`/`historyAt`/`customerId`/`dealId`/`reminderRuleId`/
`triggerKey`/`snoozedFrom`/`snoozeReason`/`snoozeCount`/`snoozedBy`/`completedBy`/`completionResult`/
`leadId`/`prospectCandidateId`/`tenantProspectId`/`outreachChannel`/`touchpointId`/
`cancellationReason`/`completedAt`/`cancelledAt`。
兜底与 Node 读库一致：`status` 空→`"pending"`；`pinState`/`sortOrder`/`snoozeCount` 恒有值。
`impactAmount` 为 NULL、以及上述字符串外键（`customerId` 等）空值、时间列
（`historyAt`/`completedAt`/`cancelledAt`）无值时**不出现该键**。
`dueAt` 是字符串（Node 列为 varchar，可为自然语言文本），不是时间戳。

已知差异（已消除）：Node 同一请求会顺带跑 `archiveExpiredTodos`（把过期未处理的待办
标 `historyAt`/`status`），Go 的 List 也在同一请求内联执行该归档并落库。

### 6c.1 待办写端点（已接真实写入）

`POST /api/todos`

| 项 | 约定 |
|---|---|
| 入参 | `{title 必填, type?, priority?, dueAt?, related?, customerId?, triggerKey?}`；type ∈ customer/knowledge/exam/ocr/other（缺省 other）；priority ∈ high/medium/normal（缺省 normal）；triggerKey 1..256 |
| 幂等 | `triggerKey` 非空且本人已有同键待办 → 返回 `{todo: 已有那条, deduplicated: true}`，不新建；无键命中时响应只有 `{todo}`（无 `deduplicated` 键） |
| 派生 | id=`t_<UnixMilli>`；ownerId/teamId 取当前身份；done=false、status="pending"、pinState=""、sortOrder=`min(0, 本人全部 sort_order)-1`（**恒为负数递减**）、createdAt=now；新建后过期（`dueAt` 解析早于今天，见下）直接标 `historyAt=now` |
| 失败 | 400「待办类型无效」/「优先级无效」；未登录/平台身份/无团队 403 |

`PATCH /api/todos/{id}` —— 全字段可选（`done` 是布尔、`false` 也是有效输入）：

| 分支（按序） | 语义 |
|---|---|
| 404 | 待办不存在或非本人（个人数据，同团队他人待办也 404） |
| 已取消守卫 | `cancelledAt` 非空且（`done=false` 或 `historyAt=""`）→ 409「该待办已取消：${cancellationReason}」，无原因时「该待办已取消，不能重新启用」 |
| done 分支 | `done=true` 且挂提醒（`reminderRuleId`）且未传 `completionResult` → 400「请填写本次跟进处理结果」；`done=true` → status="pending"、completedAt=now、completedBy=当前用户、completionResult=传入值或 ""；`done=false` → 三个完成字段清空 |
| status | ∈ pending/in_progress；**done 时恒回 pending**（Node：`todo.done ? "pending" : body.status`） |
| title/type/priority | 真值才更新；type/priority 枚举非法 400 |
| dueAt | 传了才更新；挂提醒且值变化需 `snoozeReason` → 否则 400「延期提醒请填写原因」；变更时记 snoozedFrom/snoozeReason/snoozeCount+1/snoozedBy |
| related/pinState/sortOrder/historyAt | 传了才更新（`historyAt=""` 也是有效输入，表示拉回当前列表） |
| 自动归档 | 未显式传 `historyAt` 时跑 `shouldArchiveTodo`：已归档→否；挂提醒未完成→否；`dueAt` 解析早于本地今天→`historyAt=now`、status="pending"、pinState="" |

`dueAt` 解析规则（Node `parseDueDate`）：`YYYY-M-D` 前缀按日期取；「昨天/前天/今天/明天」
与 `HH:mm` 相对 `createdAt` 计算；空串回今天；其余无法识别时也按今天（有 fallback）。

`POST /api/todos/{id}/complete` —— body `{completionResult?}`（trim，max 255）：
挂提醒未填 → 400「请填写本次跟进处理结果」；否则 done=true、status="pending"、
completedAt/completedBy=now/当前用户、completionResult=传入值（未传保留旧值）。

`POST /api/todos/archive-due` —— 把本人过期未处理的待办归档，响应
`{archived: [整条 Todo...]}`（数组，不是计数）。

`POST /api/todos/{id}/restore` —— 已取消 409（无原因时「该待办已取消，不能恢复」）；
否则 historyAt 清空、`dueAt` 回当前分钟文本「YYYY-MM-DD HH:mm」（本地时区）、
sortOrder 取新的最小-1、pinState=""；status=in_progress 且 done 时回 pending。

`POST /api/todos/reorder` —— body `{ids 非空, mode?, targetId?}`，mode ∈
manual/top/bottom（缺省 manual）。可见集按 ids 逐个找，任一缺失 → 404「待办不存在」；
逐个写 `sortOrder=index+1`；manual 清全部 pinState，top/bottom 给 `targetId` 那条打标。
响应 `{todos: [按新顺序的整条]}`。

`DELETE /api/todos/{id}` —— 挂提醒规则 → 400「跟进提醒需完成或标记无需处理，
不能直接删除」；否则物理删除，响应 `{ok: true, id}`。

登记：Node 在 complete / restore / PATCH(done) 后调 `synchronizeWhatsAppFollowup`
同步企微跟进；Go 侧无企微域，**登记不实现**（透传忽略），不影响响应形状。
写响应里 `historyAt`/`completedAt` 等时间键的空值口径与列表一致（无值缺键）。

## 6d. 备忘列表（已接真实查询）

`GET /api/memos`（回收站：`GET /api/memos?trash=true`）

| 项 | 约定 |
|---|---|
| `trash` | 只认字符串 `"true"`，其它取值与缺省都按未回收处理 |
| 成功响应 | `{"memos":[Memo...]}`；永远是数组；回收站复用同一形状 |
| 可见性 | **只看本人**（`canSeePersonalData`：`memo.ownerId === 当前用户 id`），与角色/团队无关；平台身份返回空列表 |
| 排序 | `pinned DESC, archived ASC, updated_at DESC`（置顶在前，未归档先于归档，同组内新的在前） |

`Memo` 字段与 Node 的 `Memo` 一一对应（camelCase）：
`id`/`title`/`content`/`category`/`tags`/`customerId`/`dealId`/`ownerId`/`teamId`/
`pinned`/`archived`/`deletedAt`/`updatedAt`。

与待办不同，备忘的序列化**每个键恒存在**（无 `omitempty`）：
`content`/`category`/`tags`/`customerId`/`dealId` 空值为 `""`；`pinned`/`archived` 为布尔；
`deletedAt`/`updatedAt` 无值为 **空串 `""`**（Node 侧 `row.deleted_at || ""`，不是 `null`、也不是缺键）。

## 6e. 计划任务列表（已接真实查询）

`GET /api/plan-tasks`

| 项 | 约定 |
|---|---|
| 成功响应 | `{"tasks":[PlanTask...]}`；永远是数组 |
| 可见性 | **只看本人**（`canSeePersonalData`：`task.ownerId === 当前用户 id`），与角色/团队无关；平台身份返回空列表 |
| 排序 | `status` 权重 `active(0) < planned(1) < done(2) < cancelled(3)` → `priority` 权重 `high(0) < medium(1) < normal(2)` → `updatedAt` 倒序 |

`PlanTask` 字段与 Node 的 `PlanTask` 一一对应（camelCase），不裁剪：
`id`/`title`/`phase`/`category`/`priority`/`status`/`dueAt`/`target`/`description`/
`customerId`/`leadId`/`dealId`/`completionResult`/`completedAt`/`cancellationReason`/
`cancelledAt`/`rescheduledFrom`/`rescheduledAt`/`rescheduleReason`/`ownerId`/`teamId`/
`createdAt`/`updatedAt`。

与备忘一致，序列化**每个键恒存在**（无 `omitempty`）。兜底与 Node 读库一致：
`phase` 空→`"计划任务"`、`category` 空→`"客户开发"`、`priority` 空→`"normal"`、`status` 空→`"planned"`；
`dueAt` 是 varchar 字符串（可为自然语言），原样透出；其余字符串列空值为 `""`；
`completedAt`/`cancelledAt`/`rescheduledAt` 无值为 **空串 `""`**。

## 6f. 计划模板列表（已接真实查询）

`GET /api/plan-templates`

| 项 | 约定 |
|---|---|
| 成功响应 | `{"templates":[PlanTemplate...]}`；永远是数组 |
| 可见性 | **只看本人**（`canSeePersonalData`：`template.ownerId === 当前用户 id`），在团队全集上过滤；平台身份返回空列表 |
| 排序 | `sortOrder ASC`，同序内 `updatedAt` 倒序（对齐 Node 的 `ORDER BY sort_order ASC, updated_at DESC`） |

`PlanTemplate` 字段与前端 `models.ts` 的 `PlanTemplate` 一一对应（camelCase），不裁剪：
`id`/`section`/`title`/`summary`/`output`/`badge`/`badgeTone`/`phase`/`category`/
`priority`/`target`/`description`/`sortOrder`/`updatedAt`。
库列名与线上字段不同：`section_name → section`、`output_text → output`。

与备忘/计划任务一致，序列化**每个键恒存在**（无 `omitempty`）。兜底与 Node 读库一致：
`section` 空→`"knowledge"`、`phase` 空→`"计划任务"`、`category` 空→`"客户开发"`、`priority` 空→`"normal"`；
其余字符串列空值为 `""`；`sortOrder` 恒为数字；`updatedAt` 无值为 **空串 `""`**。

## 6e.1 计划任务写端点（已接真实写入）

| 端点 | 语义 |
|---|---|
| `POST /api/plan-tasks` | 新建，返回 `{task}` |
| `PATCH /api/plan-tasks/{id}` | 编辑（部分更新，传了才改），返回 `{task}` |
| `POST /api/plan-tasks/{id}/complete` | 完成，body `{result}`（必填 1-2000），返回 `{task}` |
| `POST /api/plan-tasks/{id}/cancel` | 取消，body `{reason}`（必填 1-1000），返回 `{task}` |
| `POST /api/plan-tasks/{id}/reschedule` | 改期，body `{dueAt, reason?}`（dueAt 必填且格式合法），返回 `{task}` |
| `DELETE /api/plan-tasks/{id}` | 物理删除，返回 `{ok, id}` |

约定（对齐 Node routes/workspace.ts:609-755）：

- **创建入参**：`title` 必填；`phase` 缺省「计划任务」、`category` 缺省「客户开发」（min 1）；
  `priority ∈ high/medium/normal` 缺省 `normal`；`status ∈ planned/active` 缺省 `planned`
  （终态 `done/cancelled` 只能走 complete/cancel 端点）；`dueAt` 可选，非空时必须是
  「`YYYY-MM-DDTHH:mm`」（无秒无时区），格式非法 400「计划时间格式无效」。
- **编辑入参**：与创建同形状全可选（`planTaskSchema.partial()`）；`priority/status/dueAt`
  传了值就校验（空串跳过）；`dueAt` 变更后 `rescheduledFrom/rescheduledAt` 不在此端点维护。
- **引用校验（全部 400）**：`leadId` 不能与 `customerId`/`dealId` 同时关联；
  `leadId`→须存在未删除且 `canSeeOwner`；`dealId`→须存在且 `canSeeOwner`，且
  `customerId` 与 `deal.customerId` 不一致时 400；商机/客户须 `canSeeOwner` 且
  客户非公池（公池 400「公池客户请先领取后再创建计划任务」）。挂商机时
  `customerId` 归一为 `deal.customerId`。校验做两轮：显式传入值 → 归一化后再校验；
  编辑时未传的字段沿用库里现值组成 requestedRefs。
- **终态流转**：cancelled 上 complete → 409「已取消任务不能标记完成」；done 上 cancel →
  409「已完成任务不能取消」；done/cancelled 上 reschedule → 409「已结束任务不能改期」。
  complete 置 `status=done`、`completionResult`、`completedAt=now` 并清空取消字段；
  cancel 置 `status=cancelled`、`cancellationReason`、`cancelledAt=now` 并清空完成字段；
  reschedule 记 `rescheduledFrom=旧 dueAt || ""`、`rescheduledAt=now`、`rescheduleReason`。
- **可见性**：个人数据，查不到或非本人一律 404「计划任务不存在」。
- 错误码：校验 400 / 非本人与不存在 404 / 终态冲突 409 / 未登录 401。

## 6f.1 计划模板写端点（已接真实写入）

| 端点 | 语义 |
|---|---|
| `POST /api/plan-templates` | 新建，返回 `{template}` |
| `PATCH /api/plan-templates/{id}` | 编辑（传了才改），返回 `{template}` |
| `DELETE /api/plan-templates/{id}` | 物理删除，返回 `{ok, id}` |

约定（对齐 Node routes/workspace.ts:181-194、762-801）：

- **创建入参**：`title` 必填；`section ∈ knowledge/persona/execution` 缺省 `knowledge`；
  `summary/output/badge/badgeTone/target/description` 缺省 `""`；`phase` 缺省「计划任务」、
  `category` 缺省「客户开发」（min 1，空串 400）；`priority` 同计划任务缺省 `normal`；
  `sortOrder` 缺省 0。
- **编辑入参**：全可选，传了才改（Object.assign 语义），`updatedAt` 恒刷新。
- **可见性**：个人数据，查不到或非本人一律 404「模板不存在」。
- 已知差距（登记不实现）：Node 在 GET 列表时有 `ensurePlanTemplatesForUser`
  种子逻辑（缺 execution 段时补种子模板），Go 未实现，属初始化数据而非契约行为。
- 响应字段 `ownerId`/`teamId` 随写端点返回（列表正本仍见 6f 节字段表）。

## 6g.1 问题写端点（已接真实写入）

| 端点 | 语义 |
|---|---|
| `POST /api/problems` | 新建，返回 `{problem}` |
| `PATCH /api/problems/{id}` | 编辑，返回 `{problem}` |
| `PATCH /api/problems/{id}/status` | 专用状态端点，返回 `{problem}` |
| `DELETE /api/problems/{id}` | 物理删除，返回 `{ok, id}` |

约定（对齐 Node routes/workspace.ts:997-1076）：

- **创建入参**：`title` 必填；`category` 缺省「其它」（min 1）；`severity ∈ high/medium/low`
  缺省 `medium`；`status ∈ open/solving/resolved` 缺省 `open`；
  `relatedCustomer/rootCause/solution/nextAction/dueAt` 缺省 `""`（响应里为 null/空串，
  同 6g 节不兜底口径）。创建即 resolved 时 `resolvedAt=now`。`id` 形如 `p_<UnixMilli>`。
- **编辑入参**：全可选但**至少改一个字段**（空 body 400「至少需要修改一个字段」）；
  `status` 变更时维护 `resolvedAt`（→resolved 保留已有否则记 now；离开 resolved 清空）。
- **专用状态端点**：`status` 必填且枚举合法，404 文案是「问题不存在」（其余端点
  「问题不存在或无权访问」）；`resolvedAt` 维护同上。
- **可见性**：业务数据 `canSeeOwner`（本人或同团队可看），查不到或不可见一律 404。
- 错误码：校验 400 / 不可见与不存在 404 / 未登录 401。

## 6g.2 案例写端点（已接真实写入）

| 端点 | 语义 |
|---|---|
| `POST /api/case-studies` | 新建，返回 `{caseStudy}` |
| `PATCH /api/case-studies/{id}/publish` | 发布，返回 `{caseStudy}` |

约定（对齐 Node routes/workspace.ts:1575-1612）：

- **创建入参**：`title` 必填；`customer/country/product/industry/result/story/reusablePoints`
  缺省 `""`（响应 null，同 6g 节）；`status ∈ draft/published` 缺省 `draft`。
  `id` 形如 `cs_<UnixMilli>`，`updatedAt=now`。
- **发布**：`status=published`、`updatedAt=now`，幂等可重复调用；非本人或不存在
  一律 404「成功案例不存在」。
- 可见性同 6g.1（`canSeeOwner`）。错误码：校验 400 / 404 / 未登录 401。

## 6i.1 备忘写端点（已接真实写入）

| 端点 | 语义 |
|---|---|
| `POST /api/memos` | 新建，返回 `{memo}` |
| `PATCH /api/memos/{id}` | 编辑（含置顶 pinned / 归档 archived），返回 `{memo}` |
| `DELETE /api/memos/{id}` | **软删除**（进回收站，幂等），返回 `{ok, id}` |
| `POST /api/memos/{id}/restore` | 从回收站恢复，返回 `{memo}` |
| `DELETE /api/memos/{id}/permanent` | 物理删除回收站备忘，返回 `{ok, id}` |

约定（对齐 Node routes/workspace.ts:1085-1219）：

- **创建入参**：`title` 必填；`content/tags` 缺省 `""`；`category` min1 缺省「客户备忘」；
  `pinned` 缺省 false；`archived` 恒 false。`id` 形如 `m_<UnixMilli>`。
- **编辑入参**：全可选（含 `archived`）；引用字段传了才组成 requestedRefs 校验；
  `updatedAt` 恒刷新。
- **引用校验（全部 400，无公池检查、无 leadId）**：`dealId` 须存在且 `canSeeOwner`
  「关联商机不存在或无权访问」；`customerId` 与 `deal.customerId` 不一致
  「关联客户与商机不一致」，挂商机时归一；单独 `customerId` 须存在且 `canSeeOwner`
  「关联客户不存在或无权访问」。
- **回收站语义**：软删除置 `deletedAt=updatedAt=now`（幂等，重复删除返回 ok）；
  PATCH/restore/permanent 对**已删除行**的处理不同——PATCH 回收站行 404「备忘录不存在」、
  restore/permanent 对未删除行 404「已删除备忘录不存在」（requireTrashed 反向约束）；
  GET `?trash=true` 取回收站。
- **可见性**：个人数据，非本人一律 404。响应含 `ownerId`/`teamId`。
- 错误码：校验 400 / 非本人与回收站边界 404 / 未登录 401。

## 6i.2 订单域（已接真实查询 + 真实写入）

对齐 Node routes/orders.ts 与 order-service.ts。读端点权限 `order.read`、写端点 `order.manage`、
回退与已发货取消需 `order.status.override`（403「该操作需要主管权限（订单状态回退/强推）」）。

| 端点 | 语义 |
|---|---|
| `GET /api/orders/summary` | 状态汇总 `{byStatus, amounts, total}` |
| `GET /api/orders` | 列表 `{orders, summary}`；canSeeOwner 可见性过滤 |
| `GET /api/orders/{id}` | 详情 `{order, events, files}`；不可见 404「订单不存在或无权查看」 |
| `POST /api/orders` | 创建，返回 `{order}`；明细求和金额、lineNo=(i+1)*10、缺省 status=pending / currency=USD / source=manual |
| `PATCH /api/orders/{id}` | 编辑，返回 `{order}`；非 pre-shipment 改 items → 409「已发货及之后的订单只能修改单号与备注」，明细有发货记录 → 409「已有发货记录，不能修改明细数量」 |
| `POST /api/orders/{id}/status` | 推进/回退，返回 `{order, event}` |
| `POST /api/orders/{id}/notes` | 追加备注事件，返回 `{event}`；空内容 400「备注内容不能为空」 |
| `POST /api/orders/{id}/files` | 关联知识库素材，返回 `{file}`；素材不存在 404「文件不存在」、重复关联 409「该文件已关联到本订单」；file 引擎路径分支 503「文件存储未就绪」 |
| `PATCH /api/orders/{id}/files/{fileId}` | 改分类/备注，返回 `{file}`；关联不存在 404「文件关联不存在」 |
| `DELETE /api/orders/{id}/files/{fileId}` | 取消关联，返回 `{ok:true}`；关联不存在 404「文件关联不存在」 |
| `POST /api/orders/{id}/recalc` | 按发货单重算 shippedQty，返回 `{changed}`；无发货单幂等 changed=false |
| `POST /api/orders/backfill` | 为已成交未建单商机补单，返回 `{dryRun, total, created, skipped, preview?}`；dryRun 缺省 true，preview 最多 50 行 |

状态机（`ORDER_STATUS_FLOW`）：`pending → confirmed → in_production → ready_to_ship →
shipped → delivered → completed`，各段（除 completed 外）均可转 `cancelled`。
- **状态端点规则**：同状态 409「订单已处于该状态」；终态（completed/cancelled）409
  「终态订单不能再变更状态」；`shipped` 不能手工设置 400「「已发货」由发货单回写，
  不能手工设置；请先创建发货单」；confirmed 需 incoterm+paymentTerm+明细+金额>0
  （400「确认前必须补全 Incoterm 与付款条件」/「订单没有明细，不能确认」/「订单金额必须大于 0」）；
  in_production 仅在 productionRequired 时可用 400「该订单未标记需要生产，无需进入生产中」；
  completed 缺商业发票/装箱单 → 422「完成前需补齐 CI / PL，或填写豁免原因」，带
  `docsWaiver` 时需 reason 400「豁免单证必须填写原因」；回退（backward）需 reason
  400「状态回退必须填写原因」且需 override 权限（校验顺序：状态机错误先回，之后才查权限）；
  已发货后取消需 `secondConfirm:true` 409「已发货订单取消需要二次确认」且需 override 权限；
  cancelled 落 `cancelReason`。回退清掉目标阶段之后的时间戳（confirmed/shipped/delivered/
  completed），cancelled 保留。status 端点事件 content 形如「已确认 → 生产中；原因：…」。
- **单号**：`GJ-SO-YYMM-NNNN`（月内自增）；splitSeq 同 deal 最大+1；订单/明细/事件/文件
  id 前缀分别为 `ord_` / `oi_` / `oe_` / `ordf_`。
- **错误码**：校验 400 / 不存在或不可见 404 / 状态冲突 409 / 单证缺失 422 / 权限 403 /
  素材文件引擎 503 / 未登录 401。

## 6g.3 同行 / 竞品写端点（已接真实写入）

竞品（对齐 Node routes/workspace.ts:1227-1266，业务数据 `canSeeOwner`）：

| 端点 | 语义 |
|---|---|
| `POST /api/competitors` | 新建，返回 `{competitor}` |
| `PATCH /api/competitors/{id}/threat` | 只改威胁等级，返回 `{competitor}` |

- 创建入参：`company` 必填；`threatLevel ∈ high/medium/low` 缺省 `medium`（非法 400）；
  其余字段缺省 `""`；`id` 形如 `cp_<UnixMilli>`。查不到或不可见 404「竞争公司不存在」。
- 专有错误：threat 端点非法枚举 400「threatLevel 无效」。

同行（对齐 Node routes/workspace.ts:1274-1568，业务数据 `canSeeOwner`；共享池跨团队可见）：

| 端点 | 语义 |
|---|---|
| `POST /api/peers` | 新建，返回 `{peer}` |
| `POST /api/peers/import` | 批量导入（1..500 行），返回 `{created, skipped, peers}` |
| `POST /api/peers/{id}/share` | 单条推送共享池，返回 `{peer, mineCount, sharedCount, sharedByMeCount}` |
| `POST /api/peers/share-bulk` | 批量 / 整池推送（`ids` 或 `all=true`），返回 `{pushedCount, pushedIds, skipped, ...计数}` |
| `POST /api/peers/{id}/adopt` | 收录共享池同行到自己名下（复制新行），返回 `{peer, peers, ...计数}` |
| `PATCH /api/peers/{id}` | 编辑（仅归属人），返回 `{peer}` |
| `DELETE /api/peers/{id}` | 删除（仅归属人，物理删除），返回 `{deleted, peers}` |

- 查重：团队口径「公司名+国家」（`entityDuplicateKey`，大小写/空白不敏感）→
  `409 code=PEER_DUPLICATE`「同行已存在：「X」（Y）已在同行列表中，不能重复添加」；
  国家空兜底「国家未知」。编辑时 `company`/`country` 传了任一个就重查重（排除自身）。
- 创建入参：`company` 必填 max200；`relations` 枚举 `互补/竞争/互相推荐`（非法 400），
  去重落库；`source` 缺省「手动新增」；导入行 `source` 缺省「批量导入」。
  `id` 形如 `peer_<UnixMilli>_<随机6位>`。
- 推送：不改归属，只打共享标记（`poolStatus=shared`、`sharedBy`、`sharedAt`、
  `shareReason`、`sharedFromTeamId`）。自己名下人人可推；推别人的需 `peer.pool.share`
  权限（主管及以上），否则 403「只能推送自己名下的同行，或由主管推送团队成员名下的同行」；
  已共享 409「该同行已在共享池中」；不可见 404「同行不存在或无权访问」。
  share-bulk 空 `ids` 且非 `all` → 400；逐条处理，不可见/已共享/无权进 `skipped`。
- 收录：只允许共享池行（否则 404「共享池里没有这条同行，可能已被原主人撤回」）；
  团队查重撞车 409「你的同行列表里已有「X」…，无需重复收录」；落**新行**，
  `adoptedFromPeerId` 指向源行，原行保留。
- 编辑与删除仅归属人本人：他人行 403「只有归属人可以修改/删除同行」；跨团队不可见 404。
- 错误码：校验 400 / 查重与已共享 409 / 不可见 404 / 无权 403 / 未登录 401。

## 6h. 提醒列表（已接真实查询）

`GET /api/reminders`

| 项 | 约定 |
|---|---|
| 成功响应 | `{"reminders":[Reminder...]}`；永远是数组 |
| 可见性 | **业务数据**，走 `canSeeOwner`：`sales` 只看本人、`admin`/`manager` 看同团队、`super_admin`（带 IAM）全量；平台身份不可见 |
| 排序 | 不排序，保持库返回顺序（对齐 Node `loadReminders` 的 `SELECT * FROM reminders`） |

`Reminder` 字段与前端 `models.ts` 的 `Reminder` 一一对应（camelCase），库列名不同：
`rule_text → rule`、`due_at → dueAt`、`days_count → days`、`target_customer_ids_json → targetCustomerIds`。

序列化**混合**兜底，与 Node `loadReminders` 完全一致（`||` 与 `|| undefined` 的差别）：

- 恒存在、空值给 `""`：`id`/`title`/`rule`/`dueAt`/`channel`/`status`/`ownerId`/`teamId`/`targetCustomerIds`/`lastSkipReasons`。
- 恒存在、无 `omitempty`：`channel` 恒为 `"站内"`；`timeUnit` 空/非法回 `"day"`；`priority` 空回 `"normal"`；
  计数（`generatedCount`/`lastMatchedCount`/`lastCreatedCount`/`lastSkippedCount`/`lastFailedCount`）恒为数字（NULL→0）；
  `enabled`/`generateTodo` 恒为布尔（NULL 视为启用，`status` 随之 `enabled`/`disabled`）。
- 可省略（空值**不出现该键**）：`ruleType`/`targetStage`/`days`/`targetOwnerId`/`lastRunBy`/`lastRunAt`/`lastError`。
  `targetOwnerId` 空时落回 `ownerId`。
- 数组字段：`targetCustomerIds` 解析 `target_customer_ids_json`，`lastSkipReasons` 解析 `last_skip_reasons`；
  空值或非法 JSON 都回空数组 `[]`。

## 6h.1 提醒写端点（已接真实写入）

对齐 Node `routes/workspace.ts:1620-1761`（rule 推导文案在 `:237-261`）。

| 端点 | 行为 | 关键约定 |
|---|---|---|
| `POST /api/reminders` | 新建规则 | `title`/`rule` 缺省时按 `ruleType` 推导（如 inactive_customer → 「长期未联系提醒」）；`ruleType` 缺省 `quote_no_reply`（非法 400）、`targetStage` 缺省「已报价」、`days` 缺省 3（0-365）、`timeUnit` 缺省 `day`（非法 400）、`priority` 缺省 `medium`（非法 400）、`generateTodo` 缺省 `false`、`enabled` 缺省 `true`、`dueAt` 缺省「今天 17:00」；`targetOwnerId` 只能指派给自己，指派他人 → 400「提醒规则目标负责人无效」；`generatedCount` 创建时按当前数据算一次；成功响应顶层即 `Reminder` 对象 |
| `PATCH /api/reminders/{id}` | 编辑规则 | 全字段可选；`targetOwnerId` 传了且不是本人 → 400；`generatedCount` 编辑后重算；找不到/不可见 → 404「提醒规则不存在」 |
| `GET /api/reminders/{id}/preview` | 预检不落库 | 需 `reminder.manage`（403「当前账号没有维护提醒规则的权限」）；响应 `{matchedCount, creatableCount, skippedCount, preview:[≤5 条 {customerId,customer,dealId,deal,dueAt}]}` |
| `POST /api/reminders/{id}/run` | 手工运行 | 需 `reminder.manage`；停用规则 → 400「提醒规则已停用」；响应 `{reminder, createdCount, matchedCount, skippedCount, failedCount, todos:[本次新建待办...]}`；待办 id 形如 `t_rem_<ts36>_<rand6>`、title「<规则名>：<公司>」；无论是否建待办都回写统计（`lastRunBy`/`lastRunAt`/四个计数/`lastError`/`lastSkipReasons`，且 `status` 恒回 `enabled`） |
| `POST /api/reminders/{id}/toggle` | 启用/停用 | `enabled` 取反；找不到/不可见 → 404「提醒不存在」（文案与其它端点不同） |

匹配口径（与 Node `server-core.ts:6591-6647` 对齐）：商机类规则（`sample_feedback`/`quote_no_reply`/`custom_due`）按本人未归档商机 + `stageChangedAt`/`nextActionAt` + `days×timeUnit` 算逾期；其它规则按客户最新活动算，**无活动的客户视为已逾期立即生成**（`triggerKey` 带 `:never:`）；`high_value_revisit` 跳过 `amount < 30000 && health >= 65` 的客户。去重跳过：同 `triggerKey` 活待办存在 → `active-todo`；完结后冷却期内（`< days×timeUnit`）→ `cooldown`；`generateTodo=false` → `generate-disabled`。Node 的定时调度器不移植，Go 侧只有手工 run。

## 6i. 公海负责人下拉（已接真实查询）

`GET /api/prospect-list/assignees`

| 项 | 约定 |
|---|---|
| 成功响应 | `{"assignees":[ProspectAssignee...]}`；永远是数组 |
| 权限 | `hasIamPermission(user,"lead.assign")`；legacy 口径下仅 `admin`/`manager` 具备（`sales` 与无 IAM 权限的 `super_admin` 都不具备） |
| 无权限 | 返回 `{"assignees":[]}`（200，不报错，前端据此隐藏分配入口） |
| 过滤 | 只取 `teamId === 当前用户 teamId` 且 `status === "active"` 的账号 |
| 排序 | 不排序，保持库返回顺序 |

`ProspectAssignee` 只透出四个字段（camelCase，恒存在）：`id`/`name`/`role`/`teamId`。
不是整份 `UserResponse`。

## 6g. 同行池 / 竞争对手 / 案例（已接真实查询）

三个只读列表端点，均为 `GET`、均需登录。可见性统一走 `canSeeOwner`（团队全集上过滤）：
平台身份（`iamSource=platform`，或 `iamSource` 为空且 `role=super_admin`）不可见任何业务数据。

前端 `apps/web` 目前尚未真实消费这三个端点（仅原型代码有同名 state），因此这里只约定契约形状。

| 端点 | 成功响应 | 排序 |
|---|---|---|
| `GET /api/peers` | `{"peers":[...],"scope":"mine"\|"shared","mineCount":n,"sharedCount":n,"sharedByMeCount":n}` | `updatedAt` 倒序 |
| `GET /api/competitors` | `{"competitors":[...]}` | `threatLevel='high'` 优先，同组 `updatedAt` 倒序 |
| `GET /api/case-studies` | `{"caseStudies":[...]}` | `status='published'` 优先，同组 `updatedAt` 倒序 |

### 6g.1 `GET /api/peers` 的 scope 与计数

- `scope` 缺省为 `mine`；只接受 `mine` / `shared`，其它值回 `400`（`code=BAD_REQUEST`，`message="同行范围参数无效"`）。
- `mine`：团队全集按 `canSeeOwner` 过滤后的可见同行。
- `shared`：**全公司共享池，不按团队过滤**（`poolStatus === "shared"`）；平台身份为空。
- 三个计数与列表取自同一批过滤结果，不会漂移：
  - `mineCount` = 可见同行数（**不是** `ownerId === 我` 的数量）；
  - `sharedCount` = 共享池总数（平台身份为 `0`）；
  - `sharedByMeCount` = 可见同行中 `poolStatus="shared"` 且 `sharedBy === 我` 的数量。
- 空列表必须是 `[]`，不能是 `null`。

### 6g.2 字段与序列化

`Peer` 字段与前端 `models.ts` 一一对应（camelCase）：`id`/`company`/`country`/`industry`/
`relations`/`contact`/`phone`/`email`/`wechat`/`website`/`remark`/`source`/`ownerId`/`teamId`/
`createdAt`/`updatedAt`/`poolStatus`/`sharedBy`/`sharedAt`/`shareReason`/`sharedFromTeamId`/
`adoptedFromPeerId`。

`Competitor`：`id`/`company`/`country`/`segment`/`threatLevel`/`website`/`strengths`/
`weaknesses`/`competingProducts`/`ourStrategy`/`ownerId`/`teamId`/`updatedAt`。
库列名映射：`threat_level → threatLevel`、`competing_products → competingProducts`、
`our_strategy → ourStrategy`。

`CaseStudy`：`id`/`title`/`customer`/`country`/`product`/`industry`/`result`/`story`/
`reusablePoints`/`status`/`ownerId`/`teamId`/`updatedAt`。
库列名映射：`result_text → result`、`reusable_points → reusablePoints`。

兜底口径与 Node 读库一致，**两类列要分清**：

- **`relations` 恒为数组**：库里是逗号分隔字符串，按 `split(",")` 去掉空串后输出；空/NULL → `[]`。
- **`poolStatus` 恒为字符串**：只认 `"shared"`，其余（含 NULL / 空串）一律 `"private"`。
- **`sharedBy` / `shareReason` / `sharedFromTeamId` / `adoptedFromPeerId` / `sharedAt` 恒为字符串**：
  NULL → `""`（对齐 Node 的 `row.x || ""`），`sharedAt` 无值同样是 `""`。
- **其余可空字符串列**（`Peer` 的 `country`/`industry`/`contact`/`phone`/`email`/`wechat`/`website`/
  `remark`/`source`，以及 `Competitor` / `CaseStudy` 除主键与 `company`/`title` 外的所有字符串列）
  Node **不做兜底**，NULL 原样输出为 `null`，Go 侧用 `*string` 保持一致。
- **时间**：有值输出 `2006-01-02T15:04:05.000Z`（Node `toISOString` 同形）；空值为 `null`。

## 6m. 提成（已接真实查询）

三个只读查询端点，均为 `GET`、均需登录。语义与 Node `routes/commission.ts` 一致：
**管理者/审核人**（`commission.manage` 且作用域含 `org_subtree` / `tenant`，legacy 对应
`role=manager|admin`）可跨人查看本团队数据并选择归属人；**其余人**（如 `sales`）只能看到本人数据。

| 端点 | 成功响应 |
|---|---|
| `GET /api/commission/products` | `{"products":[...],"rules":[...],"canManage":bool,"canSelectOwner":bool,"owners":[...]}` |
| `GET /api/commission/sales-records?month=&ownerId=` | `{"records":[...],"owners":[...],"canSelectOwner":bool,"selectedOwnerId":"all"\|id}` |
| `GET /api/commission/calculations?month=&ownerId=` | `{"calculations":[...],"historyCalculations":[...],"items":[...],"canReview":bool,"canSelectOwner":bool,"owners":[...],"selectedOwnerId":...}` |

- `month` 缺省为当月 `YYYY-MM`；`ownerId` 缺省 / `"all"` 表示全团队（仅审核人可这样请求）；
  非审核人传他人 `ownerId`、或审核人传团队外 `ownerId`，回 `403`：
  销售记录 `message="无权查看该人员的提成数据"`，计算单 `message="无权查看该人员的提成计算单"`。
- `owners`：审核人为本团队全部在职账号 `{id,name,email,role,teamId}`；其余人只有自己。
- 产品可见性：`team_id = 本团队` 或 `team_id = "all"`（全公司通用）。
- `canManage` 只看 `commission.manage`（能否改规则）；`canSelectOwner` / `canReview` 看上面的审核条件。
- 计算单 `is_current=0` 的行为历史版本，落在 `historyCalculations`；`items` 只取当前版本的明细。
- 空列表必须是 `[]`，不能是 `null`。
- 问题列表 `GET /api/problems` 已接真实查询（不再是兼容层空数据）：`{problems:[...]}`。
  可见性按 `canSeeOwner`（sales 只看本人、admin/manager 看同团队、带 IAM 权限或平台身份不可见）。
  排序 `status='resolved' ASC, created_at DESC`（未解决在前，同组内新→旧）。
  序列化：`category`/`severity`/`status`/`relatedCustomer`/`rootCause`/`solution`/`nextAction`
  可空列 NULL 输出 `null`；`dueAt` 是 VARCHAR 原样透出；`createdAt` 有值为 ISO、无值为 `null`；
  `resolvedAt` **恒为字符串**（有值为 ISO、无值为 `""`）。库列改名：
  `related_customer → relatedCustomer`、`root_cause → rootCause`、`next_action → nextAction`、`due_at → dueAt`。
- 产品列表 `GET /api/tools/products` 已接真实查询：`{products:[...], categories:[...]}`。
  可见性用 `canSeeOwner`；排序 `updated_at DESC`。序列化：`nameZh/nameEn/model/category/
  hsCode/descriptionZh/descriptionEn/imageUrl/sku/material/color/sizeSpec` 空值 `""`；
  `unit` 缺省 `pcs`、`currency` 缺省 `USD`、`price` 恒数字（NULL→0）；`netWeight/packWeight/
  packLength/packWidth/packHeight/unitsPerCarton` 是 `number|undefined`——未填时**键缺失**
  （不是 0）；`hasBattery` 恒 bool；`tags` 恒数组（JSON 列或逗号分隔串都解析）；`updatedAt`
  有值为 ISO。库列改名：`name_zh→nameZh`、`hs_code→hsCode`、`size_spec→sizeSpec`、
  `net_weight→netWeight` 等。`categories` = `team_system_settings.product_categories_json`
  ∪ 可见产品 `category`，`trim`+压缩空白后按小写去重、排序（Go 用字节序近似 Node `localeCompare("zh-CN")`）。
- 发货单列表 `GET /api/tools/shipments` 已接真实查询：`{shipments:[...]}`。**可见性不同于 `canSeeOwner`**：
  平台身份不可见；`super_admin`/`admin`/`manager` 看本团队全部，其余角色（含 sales）只看 `ownerId` 为自己；
  按 `updatedAt` 倒序。序列化：字符串列空值 `""`；`status` 缺省 `draft`、`statusSource` 缺省 `local`；
  `lastSyncedAt` 空串时**键缺失**（`|| undefined`，Go 用指针+`omitempty`）；`trackingEvents`/`items`
  恒为数组（JSON 列解析，空/非法回 `[]`）；`updatedAt` 为 ISO。库列改名：`shipment_no→shipmentNo`、
  `customer_name→customerName`、`tracking_code→trackingCode`、`last_synced_at→lastSyncedAt`、
  `order_id→orderId` 等。
- 可空列兜底（对齐 Node `row.x || 默认值`）：`currency="USD"`、`exchangeRateSource="pending"`、
  `settlementCurrency="CNY"`、`basisType="deal_amount"`、`sourceType="manual"`、`status` 记录为 `"draft"` /
  计算单为 `"pending"`、`exchangeRate` 为 `1`、`enabled` 为 `true`；计算单 `version` 对应库列 `version_no`。

## 6j. 考试列表（已接真实查询）

`GET /api/exams` 已接真实查询（不再是兼容层空数据），响应
`{"exams":[Exam...], "report":ExamReport, "canManage":bool, "candidates":[ExamCandidate...]}`，
四段永远存在（`exams` / `candidates` 空为 `[]`，`report` 是对象不是 `null`）。
语义照搬 Node `routes/knowledge-exams.ts` 与 `server-core.ts` 的 `examWithRuntimeStats` / `examReport`。

可见性（`canAccessExam`，逐条判定）：

- 非本团队（`team_id` 非空、非 `"all"`、非本人团队）先排除；
- `training.manage` 的持有者可见全部；
- 其余只认 `status="published"`：该考试有任何指派时，仅当「指派给自己且同团队」可见，否则不可见；
  没有任何指派时，带自定义 IAM 权限的身份看 `training.read`，否则看 `target_role`
  （空值按 `"sales"` 兜底，等于 `"all"` 或本人角色即可见）。

统计口径（`Exam` 运行时字段）：

| 字段 | 口径 |
|---|---|
| `runtimeStatus` | `closed`；未发布 `draft`；`startAt` 未到 `upcoming`；`endAt` 已过 `expired`；否则 `open` |
| `passRate` | 有已提交作答时按「通过数 / 提交数」四舍五入为整数百分比；否则主管或无身份取 `exam.pass_rate` 取整，普通用户为 0 |
| `questionCount` | 优先用发布快照的题目数；为 0 时回落到 `exam.question_count` |
| `assignedCount` / `completedCount` | 本考试的指派数 / `attemptCount>0` 的指派数 |
| `attemptsUsed` / `bestScore` | 本人有指派且已作答则取指派的 `attemptCount`/`bestScore`，否则按本人的已提交作答计数 / 最高分 |
| `inProgressAttemptId` | 本人（主管为可见范围）最近一条未提交作答的 id，无则为 `""` |
| `assignment` | 本人对应的指派对象，无则 `null`（键恒存在） |

`report`（`examReport`）汇总可见考试的已提交作答：`totalAttempts`/`passedAttempts`/`retakeAttempts`
（= 未通过数）、`averageScore`（**原始分** `Math.round(sum/total)`，不是百分比）、`questionCount`
（主管或无身份按题库计、其余按可见考试题目累加）、`categoryRows`（每场考试的参与人数 / 通过率 / 平均分，
平均分同为原始分取整）、`difficultyRows`（`easy`/`medium`/`hard` 的题数与占比）、`latestAttempts`
（最近 6 条、倒序，补 `examTitle`/`category`/`userName`，查不到分别回退「未知考试」「未分类」「未知用户」）。

题目按团队过滤：考试题目 / 题库 / 发布快照三处题目集合，只有在带身份请求时才按
`team_id 为空 / "all" / 本团队` 过滤；平台或无身份分支不过滤。

空值兜底与 Node 读库一致：`durationMinutes→20`、`passScore→80`、`targetRole→"sales"`、
`maxAttempts→1`、`teamId→"all"`。可空时间列无值时**键缺失**（`omitempty`）；
`candidates` 只在 `canManage` 时非空，含本团队其它在职账号的 `{id,name,role,avatar}`。

## 6k. 仪表盘摘要（已接真实查询）

`GET /api/dashboard/summary` 已接真实聚合（不再是兼容层全零）。响应形状以
`apps/web/src/modules/models.ts` 的 `DashboardSummary` 为准，语义照搬 Node
`packages/backend/src/routes/reports.ts`。**没有查询参数**（Node 侧 `period` 未使用）。

作用域（逐条，均先取本团队全集再过滤）：

| 数据 | 规则 |
|---|---|
| 客户 / 商机 / 线索 / 提醒 / 企微消息 | `canSeeOwner`（平台身份不可见；super_admin 全部；admin/manager 同团队；其余只看本人；带自定义 IAM 权限但未解析 dataScope 时收紧为不可见） |
| 待办 | `canSeePersonalData`：仅 `ownerId == 本人` |
| 知识库 | `canSeeKnowledgeAsset`：团队不符或平台身份不可见；`published` 直接可见，否则按 `canSeeOwner`。摘要侧**不反查归属人团队**：`team_id` 为空或 `"all"` 时按当前登录人团队处理（列表端点 6q 会反查，见该节） |
| 考试 | `canAccessExam`（与 `GET /api/exams` 同一判定） |

派生口径：

- `scopedDeals` 只含 `!archivedAt && stage ∉ {成交, 丢单}`；`activeTodos` 只含 `!historyAt`，
  `pendingTodos` 为 `activeTodos` 中 `!done`；`overdueTodos` 为 `pendingTodos` 中 `priority=="high"`。
- 日期一律用 `Asia/Shanghai` 的 `YYYY-MM-DD`（`en-CA`）：`todayKey`、`weekStartKey`（周一）/
  `weekEndKey`（+6）、`monthStartKey`（当月 01）/ `monthEndKey`（当月末）。
- `periods` 固定三个键 `today`/`week`/`month`，每项 `{label,start,end,expectedDeals,expectedAmounts,
  pendingTodos,highPriorityTodos,newLeads,briefing}`：`expectedDeals` 取 `expectedCloseAt` 落在区间的
  商机；`periodTodos` 按 `todoDueDateKey(dueAt)` 落区间（见下）；`newLeads` 取 `createdAt` 落区间的
  活跃线索；`expectedAmounts` 按 `currency`（空串记 `"未设置"`）累加并四舍五入，金额倒序、同额按币种升序。
- `todoDueDateKey`：`dueAt` 以 `YYYY-MM-DD` 开头取该日期；含「后天」+2 天、含「明天」+1 天、
  含「今天」或形如 `HH:mm` 取今天；`本周[一二三四五六日天]` 取 `weekStart` 加序号（上限 6）；否则空串。
- `briefing.riskAmount` = 风险客户金额和；`riskCustomers` = `nextReminder` 含「逾期」或 `health<60`；
  `closableDeals`/`closableAmount` = 阶段为 `已报价`/`样品`/`谈判` 的商机数与金额和。
- `priorityTasks`：`score = min(100, 金额权重 + 阶段权重 + 风险权重 + 待办权重)`，金额权重
  `round(amount/maxAmount*35)`（`maxAmount` 至少 1），阶段权重 谈判30/样品24/已报价20/已联系12/询盘8/其它6，
  风险权重 逾期25 / `health<60` 18 / 否则 0，关联待办 10；`tone` 阈值 80/60 对应 `red`/`amber`/`brand`；
  按 `score` 降序、金额降序取前 3。`reason` 为四段「·」拼接；`action` 与 `badge`（逾期优先，否则阶段）
  按同一套文案函数。`subtitle = "{country|未知国家} · {stage} · {moneyText} · {nextAction}"`，
  `moneyText(v) = "$" + round(v/1000) + "k"`。
- `pipelineHealth` 固定 5 阶段 `询盘/已联系/已报价/样品/谈判`：`width = count ? max(8, round(count/maxCount*100)) : 0`，
  `tone = riskCount ? "amber" : "aqua"`，`riskCount` 按「逾期或 `health<60`」计。
- `metrics`：`wecomBoundRate`、`customerCompleteness`（`contact/country/stage/nextReminder` 各 25 分均值取整）、
  `examPassRate`（已提交作答通过率，无作答为 0）分母为 0 时取 0；`unfinishedExams`：`training.manage`
  看未发布数，否则看「已发布且本人无通过记录」数；`forecastAmount` = `scopedDeals` 金额和。
- `quality.avgResponseHours = round((max(1, pendingMessages + 启用提醒数) * 1.6), 1)`。
- `leadFunnel`：阶段 `entered/pending/valid/customer/deal`，`conversionRate` 首项 100、其余
  `round(count/首项count*100)`（首项 0 时 0）；`filteredOut` 为已删除或 `invalid`；`dealConversionRate`
  = 已建商机 / 活跃线索。
- `todoInsights.weekLoad` 按「待办序号 % 7」分桶、前 7 条各补 1（对齐 Node 实现，不是按真实星期）；
  `historyCount/historyAmount` 取已归档待办。
- `scope`/`scopeLabels.business` 依据 IAM 数据范围：Go 侧尚未解析 `iamDataScope`，故**恒为
  「本人业务数据，本人待办」/「本人业务」**，`scopeLabels.todos` 恒为「本人待办」，
  `briefing.riskLabel` 恒为「本人名下风险」。`updatedAt` 为当前时间的 ISO 字符串。

## 6l. 导入导出任务（已接真实查询）

`GET /api/import-export/jobs` 已接真实查询：响应 `{jobs:[ImportExportJob...]}`，空为 `[]`（不为 `null`）。
字段（前端 `ImportExportJob`，库列 → JSON）：

| 库列 | JSON | 说明 |
|---|---|---|
| `id` | `id` | |
| `name` | `name` | |
| `type` | `type` | `import` / `export` |
| `rows_count` | `rows` | 整数，`NULL` 记 0 |
| `status` | `status` | `done` / `review` / `failed` |
| `operator_id` | — | 仅用于可见性，不返回 |
| `created_at` | `createdAt` | 库中为字符串，原样返回 |

可见性：取本团队可见操作人集合（`users` 中 `canSeeOwner` 命中的 id），只返回 `operator_id` 在其中
的任务；顺序沿用 Node `loadImportExportJobs` 的 `SELECT *`，Go 侧按 `created_at DESC, id DESC` 稳定输出。

## 6n. 企微消息列表（已接真实查询）

`GET /api/wecom/messages`

| 项 | 约定 |
|---|---|
| 成功响应 | `{"messages":[WecomMessage...]}`；永远是数组，空表为 `[]` |
| 可见性 | **业务数据**，走 `canSeeOwner`：`sales` 只看本人、`admin`/`manager` 看同团队、`super_admin` 全量；平台身份不可见 |
| 排序 | 不排序，保持库返回顺序（对齐 Node `loadWecomMessages` 的 `SELECT *`）；前端不依赖顺序 |
| 分页 | 不分页，全量返回 |
| 未登录 | `401`（走 `secured`），不返回空数组 |

`WecomMessage` 只透出三个字段（前端 `apps/web/src/modules/models.ts` 的 `WecomMessage`，
恒存在、无 `omitempty`）：

| 库列 | JSON | 说明 |
|---|---|---|
| `id` | `id` | |
| `summary` | `summary` | 可空列，`NULL` 兜底为 `""` |
| `status` | `status` | 可空列，`NULL` 兜底为 `""`；仪表盘按 `pending` 计未归档 |
| `customer_id` | — | 不返回 |
| `owner_id` | — | 仅用于可见性，不返回 |
| `team_id` | — | 仅用于可见性，不返回 |
| `created_at` | — | 不返回 |

字段裁剪的依据是前端只读这三个字段，多返回会改变响应形状。Go 侧没有可对拍的 Node 源
（`loadWecomMessages` 不在仓库内），以上口径以本文档为准。

## 6o. AI 模型配置（已接真实查询）

`GET /api/tools/ai-config` 只读，不提供新建 / 修改 / 测试（这些仍是 Node 侧能力）。

| 项 | 约定 |
|---|---|
| 成功响应 | `{"config": AiModelConfig \| null, "configs": [AiModelConfig...]}`；`configs` 空表为 `[]`，`config` 无可用配置为 `null` |
| 归属 | 只返回 `owner_id = 当前用户 id` 的配置（**不是** `canSeeOwner`，是本人私人配置）。他人配置即使同团队也不可见 |
| 排序 | `enabled DESC, updated_at DESC`（启用的在前，同组内新→旧） |
| `config` 选取 | ① `configs` 中第一条同时 `enabled` 且 `apiKey` 非空者；② 否则 `configs[0]`（排序后首条）；③ `configs` 为空则 `null`。本端点不传 `useCase`，故不按 `use*` 匹配 |
| 未登录 | `401`（走 `secured`） |
| 分页 | 不分页，全量返回 |

`AiModelConfig` 字段（前端 `apps/web/src/modules/models.ts` 的同名类型，**每个键恒存在**）：

| 库列 | JSON | 兜底 |
|---|---|---|
| `id` | `id` | — |
| `provider` | `provider` | 空 → `openai` |
| `protocol` | `protocol` | 空 → `openai-compatible` |
| `name` | `name` | — |
| `base_url` | `baseUrl` | — |
| `model` | `model` | — |
| `api_key` | `apiKey` | 打码：有值 `****` + 后 4 位，空为 `""` |
| `api_key` | `hasApiKey` | 布尔，`api_key` 非空即 `true` |
| `enabled` | `enabled` | `NULL` → `false` |
| `temperature` | `temperature` | `NULL` → `0.1` |
| `use_lead_finder` | `useLeadFinder` | `NULL` → `true` |
| `use_website_parse` | `useWebsiteParse` | `NULL` → `true` |
| `use_scoring` | `useScoring` | `NULL` → `true` |
| `use_email_draft` | `useEmailDraft` | `NULL` → `true` |
| `use_exam` | `useExam` | `NULL` → `false` |
| `last_test_at` | `lastTestAt` | 无值 → `""` |
| `last_test_status` | `lastTestStatus` | 空 → `untested` |
| `last_test_message` | `lastTestMessage` | 空 → `""` |
| `web_search_status` | `webSearchStatus` | 空 → `untested` |
| `web_search_test_at` | `webSearchTestAt` | 无值 → `""` |
| `web_search_test_message` | `webSearchTestMessage` | 空 → `""` |
| `web_search_citation_count` | `webSearchCitationCount` | `NULL` → `0` |
| `owner_id` | `ownerId` | — |
| `team_id` | `teamId` | — |
| `updated_at` | `updatedAt` | 时间戳或 `""` |

时间字段（`lastTestAt`/`webSearchTestAt`/`updatedAt`）格式为 `2006-01-02T15:04:05.000Z`（UTC），
与 Node `toISOString()` 一致；无值给空串而不是 `null`（前端类型为 `string`）。

**与 Node 的差异（只读实现，不引入密钥管理）：** Node 读库时会把 `api_key` 以 `ai-v1.` 前缀的密文
用 `PROVIDER_CREDENTIAL_KEY` 解密还原明文，并把明文回写加密；本服务**只读**，因此不解密、不回写，
`apiKey` 一律按库中存储值打码末四位。若库中存的是密文，打码结果的后四位是密文尾部，`hasApiKey`
仍为 `true`。需要真实明文做 AI 调用的端点（Node 才有）不在本服务范围。

## 6p. OCR 当前任务（已接真实查询，只读）

`GET /api/tools/ocr/jobs/current` 返回当前账号的名片识别任务。

| 项 | 约定 |
|---|---|
| 成功响应 | `{"job": OcrJob \| null}`；无记录为 `null` |
| 归属 | 只匹配 `owner_id = 当前用户 id` 的任务，`id` 依次为 `ocr_<userId>` → `ocr1`（旧版个人任务）→ 无 |
| 排序 | 不适用（按上述 id 唯一命中一条） |
| 写库 | **不写**。Node 的旧实现在记录缺失时会新建默认任务并落库；本服务 GET 一律只读 |
| 未登录 | `401` |
| 缓存 | `Cache-Control: no-store` |

`OcrJob` 字段（前端 `OcrJob` 同名类型；`fields` 恒为 9 个固定键）：

| 库列 | JSON | 兜底 |
|---|---|---|
| `id` | `id` | — |
| `status` | `status` | 空 → `waiting` |
| `confidence` | `confidence` | `NULL` → `0` |
| `fields_json` | `fields` | 解析为对象；9 个键 `company/contact/title/email/whatsapp/wechat/phone/country/city` 恒存在，缺键或空值 → `""` |
| `batch_id` | `batchId` | 空 → `""` |
| `source_file_name` | `sourceFileName` | 空 → `""` |
| `error_message` | `errorMessage` | 空 → `""` |
| `created_at` | `createdAt` | 无值 → `""` |
| `owner_id` | `ownerId` | 空时回退 `created_by` |
| `team_id` | `teamId` | — |

另有 `hasImage` 与 `imageUrl`：Node 由磁盘上的私有图片文件推导（`hasImage` 为文件存在、
`imageUrl` 为 `/api/tools/ocr/jobs/<id>/image`）。本服务没有名片图片存储，**恒为
`hasImage=false`、`imageUrl=""`**；`status` 也不会因图片存在而被改写。

**与 Node 的差异：** ① 缺失记录时不再新建并落库（GET 只读，无记录返回 `job=null`）；
② 不实现 `/image`、`/recognize`、`/sync-lead` 等写端点，因此 `hasImage`/`imageUrl` 恒为空值。

## 6q. 知识库素材列表（已接真实查询）

`GET /api/knowledge/assets` 返回当前身份可见的知识库素材，每个素材附带**可见**的关联订单。

| 项 | 约定 |
|---|---|
| 成功响应 | `{"assets":[KnowledgeAsset...]}`，空为 `[]` |
| 取数 | 素材全集按 `created_at DESC` 排序后再过滤 |
| 可见性 | 平台运营身份得空列表；其余见下 |
| 关联订单 | `order_files.asset_id = asset.id` → 取其 `orders` 行，只保留订单可见的行 |
| 分页 | 不分页，一次返回全部可见素材 |
| 未登录 | `401` |

**素材可见性**（`canSeeKnowledgeAsset`）：先解析素材归属团队 `teamId`
（`team_id` 非空且不为 `"all"` 用它，否则反查归属人的 `users.team_id`，查不到记 `"all"`）。
`teamId` 与当前用户团队不等即不可见；团队相等时，`status="published"` 可见，否则再走
`canSeeOwner(ownerId)`（`super_admin` 全可见，`admin`/`manager` 同团队，其余仅本人）。

**关联订单**：订单可见性用 `canSeeOwner(order.ownerId, order.teamId)`；被过滤掉的订单不进
`linkedOrders`，也不计入 `linkedOrderCount`。每项形状
`{id, orderNo, companyOrderNo, status, kind}`：`companyOrderNo` 空 → `""`、
`status` 空 → `"pending"`、`kind` 空 → `""`（`order_files.file_kind` 原样透出）。

`KnowledgeAsset` 字段（前端 `KnowledgeAsset` 同名类型）：

| 库列 | JSON | 兜底 |
|---|---|---|
| `id` | `id` | — |
| `title` | `title` | — |
| `category` | `category` | `NULL` → `null` |
| `status` | `status` | `NULL` → `null` |
| `owner_id` | `ownerId` | — |
| `team_id` | `teamId` | 空 → `"all"`（**库值兜底，不输出反查结果**） |
| `version` | `version` | `NULL` → `null` |
| `source_type` | `sourceType` | 空 → `"legacy"` |
| `source_url` | `sourceUrl` | 空 → `""` |
| `share_code` | `shareCode` | 空 → `""` |
| `file_type` | `fileType` | 空 → `"other"` |
| `description` | `description` | 空 → `""` |
| `tags_json` | `tags` | 恒为数组；空/非法 → `[]` |
| `access_count` | `accessCount` | `NULL` → `0` |
| `verified` | `verified` | 恒 bool（`1` 为 `true`） |
| `archived_reason` | `archivedReason` | 空 → `""` |
| `last_accessed_at` | `lastAccessedAt` | 无值 → **键缺失** |
| `created_at` | `createdAt` | 无值 → 键缺失 |
| `updated_at` | `updatedAt` | 无值 → 键缺失 |
| — | `linkedOrders` | 恒为数组 |
| — | `linkedOrderCount` | 恒数字，等于可见关联订单数 |

时间按 `YYYY-MM-DDTHH:mm:ss.sssZ`（UTC）输出，与 Node `toISOString()` 同形。

**实现入口**：`apps/server/internal/handler/knowledge_asset.go` → `service/knowledge_asset.go`
→ `repository/knowledge_asset.go`、`repository/order.go`；模型 `model/order.go`、
`dto/knowledge_asset.go`。

## 6r. 网站商机列表（已接真实查询）

`GET /api/tools/website-opportunities` 返回当前身份可见的网站商机。

| 项 | 约定 |
|---|---|
| 成功响应 | `{"opportunities":[WebsiteOpportunity...]}`，空为 `[]` |
| 取数 | `SELECT * FROM website_opportunities ORDER BY created_at DESC` |
| 可见性 | `canSeeOwner(ownerId, teamId)`；平台运营身份不可见任何行 |
| 分页 | 不分页 |
| 未登录 | `401` |

`ownerId`、`teamId` 原样输出（前端据此判断「是否本人」，与 Node 一致）。`status` 可为 `null`。
其余字段与 Node `loadWebsiteOpportunities` 的映射逐条一致：

- 原样透传：`id`、`company`、`business`、`country`、`website`、`contact`、`contactInfo`、
  `description`、`status`、`ownerId`、`teamId`、`createdAt`。
- 八个 JSON 大块按库文本**原样透传**，Go 不重建 TS 结构：`sourceEvidence`、
  `extractedContacts`、`contactEnrichmentAttempts`、`invalidContactChannels`、
  `websiteProbeAttempts`、`websiteDiscoveryAttempts`、`identityBootstrapAttempts`
  空值 → `[]`；`verificationReport`、`searchReport`、`scorecard` 空值 → **缺键**。
- 默认值：`parseMode` 空 → `"rule"`、`outreachState` 空 → `"uncontacted"`、
  `coverageReasonCode` / `excludedReason` / `nextFollowAt` 空 → `""`、
  `openCount` / `clickCount` 空 → `0`；`customerId` / `dealId` / `leadId` /
  `source` / `sourceLabel` / `confidence` / `shortlistedAt` / `shortlistedBy` /
  `shortlistSourceRunId` / `tenantProspectId` / `organizationId` /
  `coverageClassification` / `coverageQueueState` / `lastTouchpointChannel` /
  `lastReplyClassification` 空值 → **缺键**。
- 时间：`createdAt` 与各 `*At` 一律 `YYYY-MM-DDTHH:mm:ss.sssZ`（UTC）；无值的
  `lastDevelopmentEmailAt` / `lastDevelopmentEmailSubject` / `lastDevelopmentEmailTo` /
  `verifiedAt` / `statusChangedAt` / `lastTouchpointAt` / `lastOpenedAt` / `lastClickedAt`
  输出 `""`（不是缺键）。

派生字段（服务端算好，前端只渲染）：

- `researchRunning` 恒 `false`（降级，见下）。
- `searchReport` 总是存在：库里没有 `search_report_json` 时，按 Node `prospectSearchReport`
  从 `sourceEvidence` / `extractedContacts` 派生（`sourceAuthenticity`、
  `checkedSources`、`contactFinding`、`nextAction`、`summary`）。
- `emailEligibility` 为发信资格灯三态 `{ready,state,label,code,message,recipient}`：
  按「上次发信收件人 → `contactInfo` → `contact` → 抽取邮箱」取第一个邮箱，
  无邮箱为 `missing_email`；`status="synced"` 或 `status="excluded"` /
  `outreachState="suppressed"` 为 `blocked`；其余为 `ready`。

**四条降级**（与 Node 的差异，均在实现文件头标明）：

1. `researchRunning` 恒 `false`：Go 未接 `engine_jobs` 的 research 运行态查询。
2. 不执行 `expireContactEnrichmentAttempt` 的写库副作用——本端点纯只读。
3. 不执行 `reloadProspectCandidates`（Go 直接读库，无内存 store 需回填）。
4. `refreshProspectScorecard` / `ensureProspectVerificationReport` 不重算：
   `scorecard` / `verificationReport` 库里有的原样透传，没有就缺键；
   `organizationId` 不做 `canonicalOrganizationId` 归一，原值透传。
   发信资格灯也因此只保留**不依赖** `tenantProspects` / 人工批准记录的分支。

`searchReport` 不在此列：它按 Node `prospectSearchReport` 复刻（含 `normalizeWebsite`：
空串原样、缺协议补 `https://`、最多 20 条、`sourceAuthenticity` 四档）。

**实现入口**：`apps/server/internal/handler/website_opportunity.go` →
`service/website_opportunity.go` → `repository/website_opportunity.go`；模型
`model/website_opportunity.go`、DTO `dto/website_opportunity.go`。

## 6s. 成员与组织（IAM 管理端点，已接真实写入）

前端「访问控制」页整页依赖的 8 条端点，全部需登录且仅 `admin` / `super_admin`
可访问（其余身份 `403 {"message":"权限管理仅管理员和超级管理员可访问"}`）。
路径前缀是 `/api/v1/`（仅此域带版本段，与前端访问控制模块一致）；写方法支持
`Idempotency-Key` 幂等重放（第 4.4 节）。

`tenantId` 一律取登录身份的团队（`teamId`）；请求里传了其它值 → `404 {"message":"公司上下文不存在或不可访问"}`。

### 读端点

| 端点 | 响应形状 |
|---|---|
| `GET /api/v1/members?tenantId=` | `{data: Member[], metrics}` |
| `GET /api/v1/organization-units?tenantId=` | `{data: OrgUnit[]}` |

`Member` 字段（camelCase）：`id`（user_id）、`membershipId`、`name`、`email`、`avatar`、
`status`（`active/disabled`）、`roleId`、`roleCode`、`roleName`、`employeeNo`、`title`、
`organizationUnitId`（主组织，缺省 `"未分配组织"`）、`organizationUnitName`、
`organizationUnitIds`、`secondaryOrganizationUnitIds`、`secondaryOrganizationUnitNames`、
`roleIds`、`temporaryGrants[]`（`member_permission_grants` 中 status=active 且未过期的：
`{id, permissionCode, scopeMode, validUntil, reason}`）。
角色来自 `member_role_assignments`（第一条 active）+ `roles`；无绑定时回退 legacy 角色。

`OrgUnit` 字段：`id`、`parentId`（根为空串）、`name`、`type`（`unit_type`）、
`memberCount`（organization_memberships 有效关系去重成员数）、`status`、`code`。

`metrics`：`{memberCount, activeMemberCount, roleCount, organizationUnitCount, unassignedMemberCount}`。

### 写端点（mutation 通用响应）

所有写端点成功返回
`{ok: true, data, auditId, authorizationRevision, requestId}`；写事务内同步提升
租户授权版本（`tenants.authz_revision+1`、`tenant_memberships.membership_auth_version+1`、
`authorization_revisions`）并落一条 `authorization_audit_events` 审计事件。

| 端点 | 语义 | 关键失败 |
|---|---|---|
| `POST /api/v1/members` | 创建成员（`name/email/password(min8)/roleId/reason` 必填校验 400；角色须 active 存在） | 邮箱全局重复 `409 {"message":"邮箱已被使用"}` |
| `PATCH /api/v1/members/{id}` | 更新状态（`active/disabled`，同步 users.status 且 auth_version+1）与主组织（须 active 存在 400） | `404 {"message":"成员不存在或不属于当前公司"}` |
| `DELETE /api/v1/members/{id}` | 删除成员；`confirmName`（请求体）必须与成员姓名一致 | 确认姓名不符 400「删除确认姓名不一致…」；删自己 400「不能删除当前登录账号」；平台运维账号 409；有 pending 审批任务 409；最后一个管理员 409；有业务引用/他租户身份时转 `identity-retained`（email 改写 `deleted+<id>@removed.invalid`），干净则物理删除并级联清 grants/assignments/org 关系/修订行 |
| `POST /api/v1/organization-units` | 创建组织节点（`code` 缺省由 name 归一化；有 parentId 则 depth=父+1） | 层级超 8 层 400「组织层级最多 8 层」；父无效 400 |
| `PATCH /api/v1/organization-units/{id}` | 改名 / 改父（重写自身与子树 path/depth，超 8 层 400）/ 改状态 | `404 {"message":"组织节点不存在"}`；公司根禁停用/移动 400；停用时有成员或 active 子节点 `409 {"message":"请先转移该组织的成员和下级组织，再停用该节点"}` |
| `PUT /api/v1/members/{id}/organization-memberships` | 挂主组织 + 次组织（`secondaryOrganizationUnitIds` 去重、排除主组织、最多 20 个，须 active 存在） | 成员或主组织不属于当前公司 400「成员或组织节点不属于当前公司」 |

**与 Node 的已知差异**（实现入口 `service/iam_mgmt.go`）：① 密码摘要用本服务 scrypt
而非 bcrypt；② 权限门禁简化为角色判断（`admin/super_admin`），不做权限码逐条求值；
③ id 前缀 + 32 位 hex（Node 40 位）；④ 审计 impact 摘要与 session/ip 源取值按本服务
上下文生成。返回形状与错误文案保持一致。

**实现入口**：`apps/server/internal/handler/iam_mgmt.go`、`service/iam_mgmt.go`、
`repository/iam_mgmt.go`、`model/iam_mgmt.go`、`dto/iam_mgmt.go`、
`server/iam_mgmt_test.go`。

## 6t. 角色与权限（IAM 管理端点，已接真实写入）

前端「访问控制」页角色模块依赖的 7 条端点，门禁、tenantId 口径、mutation 通用响应
（`{ok, data, auditId, authorizationRevision, requestId}` + bumpRevision + 审计事件）
与第 6s 节完全一致。角色形状（GET 响应 `data[]`）：
`{id, name, code, description, source, status, isProtected, versionNo, memberCount, permissionCount, moduleCount}`，
`ORDER BY is_protected DESC, name`。GET 响应的 `permissions[]` 来自 `permissions` 表
（status=active，`ORDER BY module_name, code`）：
`{code, module, name, riskLevel, scopeModes[], introducedVersion, grants: {roleId: 最高范围|"none"}, protectedScopes: {roleId: 保护角色基线范围}}`。

| 端点 | 语义 | 关键失败 |
|---|---|---|
| `GET /api/v1/roles` | `{data: Role[], permissions}` | 非 admin 403 |
| `POST /api/v1/roles` | 创建（name 必填，code 缺省 `slug(name)-{时间戳}`） | — |
| `PATCH /api/v1/roles/{id}` | 改名 / 描述 / status（draft\|active），version_no+1 | `404 {"message":"角色不存在"}` |
| `POST /api/v1/roles/{id}/clone` | 克隆源角色与全部权限绑定，name 缺省「{源名} 副本」 | 源角色不存在 404「源角色不存在」 |
| `POST /api/v1/roles/{id}/disable` | 停用 | 保护角色 400「系统保护角色不能停用」；仍有 active 成员 409「该角色仍有成员，请先完成成员角色转移」 |
| `PUT /api/v1/roles/{id}/permissions` | 全量替换权限绑定（bindings ≤200）；保护角色按模板基线校验（admin/manager/sales 最低范围，缺漏 400 文案含「不能取消或缩小」） | 无效权限/范围 400 `权限范围无效：{code}` |
| `PUT /api/v1/members/{id}/role-assignments` | 全量替换成员角色（roleIds 1–20，须 active 且属本租户），旧绑定置 revoked、重插 upsert active | 空列表 400「至少保留一个角色」；角色不属本租户 400「存在不属于当前公司的角色」；成员 404 |

范围偏序（scopeCovers）：`self < org_unit < org_subtree < tenant`，`public_pool` 只等自身。
与 Node 的登记差异同 6s 节（scrypt / 角色门禁简化 / 绑定 id 由 Go 侧 sha256 生成）；
另登记：**assertDelegableBindings 委托校验简化**——三条替换端点不做「不能授予超出当前
账号范围的权限」逐条快照求值（403 分支），沿用 admin/super_admin 门禁。

**实现入口**：`apps/server/internal/handler/iam_mgmt.go`、`service/iam_mgmt.go`
（scopeCovers/scopeRank/protectedRoleTemplate/基线校验）、`repository/iam_mgmt.go`、
`service/iam_catalog.go`（108 条权限目录种子 + `SeedIamPermissions` 幂等播种）、
`server/iam_roles_test.go`。

## 6u. 临时授权与审计（IAM 管理端点，已接真实写入）

4 条端点，门禁、tenantId 口径、mutation 通用响应与第 6s/6t 节一致。

| 端点 | 语义 | 关键失败 |
|---|---|---|
| `POST /api/v1/members/{id}/temporary-grants` | 建临时授权（`permissionCode` + `scopeMode` 须在权限目录 scopeModes 内；`validUntil` 须在未来且距 now ≤90 天；`reason` 必填） | 参数无效 400「临时授权参数无效，截止时间必须在未来 90 天内」；成员 404 |
| `DELETE /api/v1/member-temporary-grants/{id}` | 撤销（status→revoked、revoked_by/revoked_at） | `404 {"message":"临时授权不存在"}`（仅匹配 status=active） |
| `GET /api/v1/access-audit-events?tenantId=&limit=&targetType=` | `{tenantId, events[]}`；limit 夹取 [1,200] 默认 50，`ORDER BY created_at DESC, id DESC`；event：`{id, actorIdentityId, targetType, targetId, actionCode, impactSummary, reason, ticketNo, resultStatus, createdAt}` | 非 admin 403「权限审计仅管理员和超级管理员可访问」 |
| `POST /api/v1/access/evaluate-preview` | `{data: {allowed, permissionCode, requestedScope, matchedScopes, tenantId, reason}}`；**预览与真实求值同一函数**（`service/iam_grants.go` 的 `ResolvePermissionScopes`：角色 active 分配→bindings 按 code 聚合 + 未过期临时授权增量） | reason：`命中当前授权快照` / `默认拒绝：未命中权限或数据范围` |

成员 GET 总览的 `temporaryGrants[]` 即本节授权（active 且未过期）。
与 Node 的登记差异：平台身份快照简化为 tenant 全范围（Node 走 platform_role_permissions）；
validUntil 额外接受无时区 ISO 串按 UTC 解释；写端点沿用角色门禁简化。

**实现入口**：`apps/server/internal/service/iam_grants.go`（求值正本 + 业务）、
`handler/iam_mgmt.go`、`repository/iam_mgmt.go`、`server/iam_grants_test.go`。

### IAM 快照三态一致性（C5）

`GET /api/iam/capabilities` 返回的快照统一由三态 loader 生成
（`service/iam_snapshot.go` + `repository/iam.go`），形状：
`{schemaVersion: "iam-foundation-v1", tenantId, membershipId, revision, source, permissions: {code: scope[]}, roleNames[], generatedAt}`。

| source | 判定 | 权限口径 |
|---|---|---|
| `platform` | platform_operators 有行，或（无快照且 role=super_admin） | 平台权限全 `tenant` 范围；表缺失时用静态平台权限码兜底 |
| `iam` | 有 active tenant_memberships | 复用 `ResolvePermissionScopes` 求值正本（角色绑定 + 未过期临时授权），revision=`<authz_revision>:<membership_auth_version>` |
| `legacy_compatibility` | 无有效 membership | 按 `legacyPermissionScope(role, code)` 逐条展开目录，membershipId=`legacy:<userID>` |

**表缺失仍降级**：platform_operators / 角色 / 绑定 / 授权任一表查询失败时逐级回退
（iam→legacy_compatibility，super_admin→静态平台权限），端点永远 200 + 快照，不 5xx；
鉴权中间件挂载快照失败的「留空」路径已移除。
登记偏差：无 membership 时回 legacy（Node 是 inactive 空 iam 快照）；
iam 分支聚合复用求值正本（Node 是快照内两条 SQL）。
实现入口：`service/iam_snapshot.go`、`repository/iam.go`、`service/iam.go`（门面）、
`server/iam_snapshot_test.go`（三分支 + DROP TABLE 降级 + 401）。

## 6v. 审批流（已接真实写入）

18 条端点，前缀 `/api/v1`，全部需登录。可见性约定：workflow 定义端点无 admin 门禁；
实例详情可见性是「我发起的或我是审批人」（否则 404）；任务列表只看 assignee=我。
成员身份由登录身份经 tenant_memberships 解析，缺失回 `403 {"message":"当前账号没有有效公司成员身份"}`。

| 组 | 端点 | 响应形状 |
|---|---|---|
| workflows | `GET/POST /api/v1/approval-workflows`、`GET/PATCH /api/v1/approval-workflows/{id}`、`POST .../{id}/validate`、`POST .../{id}/publish`、`POST /api/v1/approval-workflows/resolve` | `{workflows}` / `{workflow}` / `{valid, issues, workflow}` / `{matched, workflow}` |
| instances | `GET/POST /api/v1/approval-instances`、`GET /api/v1/approval-instances/{id}`、`POST .../{id}/withdraw`、`POST .../{id}/remind` | `{instances}` / `{instance, tasks, actions}` / `{ok}` |
| tasks | `GET /api/v1/approval-tasks`、`POST /api/v1/approval-tasks/{id}/approve`、`/reject`、`/transfer`、`/add-approver`、`/comment` | `{tasks}` / `{instance, tasks, actions}`（approve/reject/withdraw）/ `{ok}` |

状态机显式建模在 `service/approval.go`：草稿→（校验 `{valid,issues}`）→发布→发起→
`running → approved/rejected/withdrawn`，终态不可流转；single/any 策略通过后取消同节点其余任务；
approved 落 outbox 事件。关键失败文案（逐字对拍 Node）：任务状态已变化 409「审批任务状态已变化，
请刷新后重试」、乐观锁 409「审批任务已被更新，请刷新后重试」、节点无审批人 400「节点“X”未解析到
有效审批人」、重复发起 409「相同审批申请已提交，请勿重复创建」、重复操作 409「该操作已提交，请勿
重复点击」、终态撤回 400「当前审批不可撤回」、终态催办 409「审批已结束，无需催办」、
重复发布 409、无草稿版本 400「当前没有待发布的草稿版本」。

与 Node 的登记差异：① workflow 管理端点不套 admin 门禁（Node 亦无）；② `permission_holder`
审批人策略退化为全部 active 成员（Go 无成员→权限码反查）；③ nodes/edges 持久化为版本
`snapshot_json` + `approval_nodes` 节点副本；④ id 为 `prefix_`+24 位短 id；⑤ 乐观锁 `version`
显式传入且不匹配才冲突（兼容不传）。

**实现入口**：`apps/server/internal/service/approval.go`（状态机）、`service/approval_graph.go`
（图规范化/校验/条件求值）、`repository/approval.go`、`handler/approval.go`、
`model/approval.go`、`dto/approval.go`、`server/approval_test.go`。

## 6w. 平台管理面（已接真实写入）

16 条端点，前缀 `/api/platform/v1`，仅平台运营身份使用。响应为裸 JSON、键为复数集合名
（`{generatedAt, metrics}` / `{tenants}` / `{operators}` / `{requests}` / `{sessions}` /
`{services}` / `{events}`），与 Node 一致（不是统一的 `items`）。

门禁：登录身份必须能解析出平台运营者（`platform_operators` 有行且 status=active），
再按动作查 `platform_operator_role_assignments` → `platform_roles`（active）→
`platform_role_permissions` 是否含对应权限码；无身份 403「当前账号不是平台运营人员」、
无权限码 403「缺少平台权限：<code>」。

| 端点 | 权限码 | 语义与关键失败 |
|---|---|---|
| `GET /overview` | `platform.dashboard.read` | `{generatedAt, metrics}`（tenantCount/activeTenantCount/suspendedTenantCount/activeMemberCount/pendingSupportCount/activeSupportCount/todayAuditCount） |
| `GET /tenants` | `platform.tenant.metadata.read` | `{tenants}`，updatedAt 倒序 |
| `POST /tenants` | `platform.tenant.create` | 建租户（trial/Asia-Shanghai/zh-CN）+ 初始 organization_units/users + 三个模板角色（company_admin/sales_manager/sales_rep，按 legacy 权限目录展开绑定）同事务；code 小写唯一 `409 code=TENANT_CODE_DUPLICATE`「公司编码已存在：X」；seatLimit 钳 [1,10000]、planCode 截 40 字符**不报错**（Node 钳制语义）；`name/code/reason` 2..200/2..64/2..500 字符（校验先于门禁） |
| `POST /tenants/{id}/suspend`、`/restore` | `platform.tenant.suspend` / `platform.tenant.restore` | reason 必填 4..500 字符；closed 409「已关闭公司不能通过该操作恢复」；写 tenant_lifecycle_events（`tle_` 前缀） |
| `POST /tenants/{id}/bootstrap-admin` | `platform.tenant.admin.bootstrap` | 建管理员账号 + membership + company_admin 角色绑定同事务；密码 12..200、email 正则 `409 code=USER_EMAIL_DUPLICATE`「邮箱已被使用：X」；响应含初始密码明文 `{user, membership, roleAssignment, initialPassword}`（与 Node 一致，仅平台运营者可见） |
| `GET /operators` | `platform.operator.read` | `{operators}`，含 roleCodes/permissionCodes 聚合 |
| `GET /support-requests` | `platform.support.request.create`（列表复用申请码） | `{requests}`，createdAt 倒序；顺带把过期 pending 申请标 expired |
| `POST /support-requests` | `platform.support.request.create` | 申请只读支持访问：permissionCodes 限白名单 4 个只读码（customer/lead/deal/daily_report .read）、requestedMinutes 钳 [1,60]、ticketNo 3..120、reason 6..500（校验先于门禁）；`{ok, requestId, status, auditId}` |
| `POST /support-requests/{id}/approve`、`/reject` | `platform.support.request.approve` | reviewNote 3..500 字符（校验先于门禁）；仅 pending 未过期，否则 409「该申请已失效或已处理」；**申请人不能自批** 403「申请人不能审批自己的支持访问申请」；approve 只改申请状态（会话由 start-session 建） |
| `POST /support-requests/{id}/start-session` | `platform.support.session.start` | 仅 approved 申请且申请人本人 403「只有申请人可以启动该支持会话」；同申请已有会话则复用（`reused:true`，不落审计）；新建 `ssn_` 会话 expiresAt=now+requestedMinutes |
| `GET /support-sessions/{id}/resources/{resource}` | `platform.support.session.start` | resource 枚举 customers/leads/deals/daily-reports → 对应只读码；会话须 active 未过期且属于本人 403「支持会话不存在、已结束或已过期」；未含该码 403「该支持会话未申请此读取范围」；返回租户内该资源前 50 条 + access_count+1 + 审计 |
| `POST /support-sessions/{id}/terminate` | `platform.support.session.terminate` | reason 2..500 字符（校验先于门禁）；非 active 会话幂等 OK 不改状态；active → terminated 写 ended 三列 |
| `GET /health` | `platform.health.read` | `{generatedAt, services:[{code,name,status,latencyMs,...}]}`；api + database（含版本与表计数） |
| `GET /audit` | `platform.audit.read` | `{events}`，createdAt 倒序，limit 夹取 [1,500] 默认 100 |

两条横切口径（对齐 Node zod 在路由层先行的语义）：

1. **校验先于权限门禁**：写端点的请求体校验（长度、枚举、正则）在门禁之前执行——
   body 不合法时未授权请求拿 400 而不是 403。
2. **长度按字符数**：所有「字符数」校验用 rune 计数，对齐 JS `.length` 的 UTF-16 语义；
   Go 的 `len()` 按字节会把中文一刀切错（1 汉字 = 3 字节）。

审计：全部写动作写 `platform_audit_events`（action 形如 `platform.tenant.create`，
`result_status` 固定 success，`reason`/`ticketNo` 透传，`ip_hash` 为客户端 IP 的 SHA-256）。
ID 前缀沿用库内 IAM 惯例（`tenant_`/`role_`/`rpb_`/`orgm_`/`mra_`/`mem_`/`user_`/`tle_`/`sar_`/`ssn_`/`paudit_`
+ 24 位短 id）。

**实现入口**：`apps/server/internal/service/platform.go`、`repository/platform.go`、
`handler/platform.go`、`model/platform.go`、`dto/platform.go`、`server/platform_test.go`。

## 6x. 线索发信（已接真实写入）

一条端点：`POST /api/leads/{id}/send-email`，需登录。移植 GoodJob routes/leads.ts:564-661
与 dispatchOutboundEmail（server-core.ts:1225-1312）。处理顺序固定：
**资格校验 → 幂等查重 → 风控限额 → SMTP 派发 → 留痕**。

请求体（camelCase，全部必填除 nextFollowAt）：

| 字段 | 约束 | 说明 |
|---|---|---|
| `to` | email 格式 | 收件人；服务端按 trim+lowercase 归一 |
| `subject` | 1..160 字符 | 主题 |
| `body` | 10..3000 字符 | 正文 |
| `mailboxId` | 必填 | **Go 差异**：指定 D5 邮件中心的发件账号（Node 读 users 表 per-user SMTP 配置） |
| `requestId` | 必填 | 幂等键（同一业务员范围内唯一） |
| `nextFollowAt` | 可选 | 有值才覆盖线索 nextFollowAt |

响应（200，裸 JSON）：`{sent, activity, lead, user}`。
`sent`：`{id, status, simulated:false, messageId, replayed, from, senderName, to, company, subject, sentAt}`；
`activity`：跟进记录（`content="邮件发送：<主题>"`、`type="email"`）；`lead`：发信后的线索现状；
`user`：发件人（`senderName` 优先取用户 emailSenderName，回退账号名）。

失败分支（文案与机器码逐字对拍 Node；**Node 的 errorCode 字段在 Go 错误体里写作 `code`**）：

| 状态 | message | code |
|---|---|---|
| 404 | 账号不存在 | — |
| 404 | 线索不存在、已删除或无权访问（含删除态） | — |
| 403 | 只有对象归属业务员可以发起真实外联 | `PROSPECT_OUTREACH_NOT_OWNED` |
| 409 | 线索已删除或标记为无效，不能发起外联（status=invalid） | `PROSPECT_OUTREACH_DO_NOT_CONTACT` |
| 400 | 外联目标不能为空 | `PROSPECT_OUTREACH_RECIPIENT_MISSING` |
| 409 | CRM 对象带有搜客血缘，但对应候选资格记录不存在 | `PROSPECT_OUTREACH_NOT_RESOLVED` |
| 409 | 搜客血缘与当前 CRM 对象归属不一致 | `PROSPECT_OUTREACH_NOT_RESOLVED` |
| 409 | 该企业已进入永久禁止联系名单 | `PROSPECT_OUTREACH_DO_NOT_CONTACT` |
| 409 | 搜客对象当前处于排除、抑制或不可联系状态 | `PROSPECT_OUTREACH_NOT_ACTIVE` |
| 409 | 候选已转为线索，请通过线索或客户发起外联 | `PROSPECT_OUTREACH_NOT_ACTIVE` |
| 400 | 历史 CRM 对象没有可用的已保存联系方式 | `PROSPECT_OUTREACH_RECIPIENT_MISSING` |
| 400 | 实际收件目标必须与 CRM 中已保存的联系方式一致 | `PROSPECT_OUTREACH_CHANNEL_MISMATCH` |
| 400 | 缺少发信请求编号 | `OUTBOUND_EMAIL_REQUEST_ID_REQUIRED` |
| 409 | 该 requestId 已用于不同邮件内容 | `OUTBOUND_EMAIL_IDEMPOTENCY_CONFLICT` |
| 409 | 上一请求的 SMTP 结果尚不能安全确认，系统已阻止重复发送；请先到已发送邮箱核对 | `OUTBOUND_EMAIL_DISPATCH_UNCERTAIN` |
| 400 | 发信保护：…（三条风控文案，见下） | — |

historical 通过时发信与响应的 to 统一取**归一化后的已存邮箱**（Node 语义，非请求原值）。

managed/historical 分支：线索有 `prospect_conversion` 来源事件即 managed，须在
website_opportunities 定位血缘候选（teamId+ownerId+leadId 命中，或 tenantProspectId
命中来源事件 externalId / rawPayload JSON 的 prospectId）并核对资格状态；无血缘即
historical，收件目标必须与 `lead.email` 归一后一致。搜客候选的
lifecycle_status=do_not_contact / synced 状态检查**未移植**（Go 无 TenantProspect /
ProspectCandidate 模型，见下方差异登记）。

幂等语义：payloadHash = SHA-256(`{entityType, entityId, to(归一), subject, body}`)。
同 requestId：hash 不同 → 409 IDEMPOTENCY_CONFLICT；dispatch_status ∈ {pending,
uncertain} → 409 DISPATCH_UNCERTAIN；sent → 重放（`replayed:true`，回放台账字段，
不发信、不写新留痕）。先落 pending 台账再 SMTP（独立提交，不随业务事务回滚）；
SMTP 失败推 uncertain（dispatchError 截 1000 字符）后原样抛错。

风控三条（`ListSentLogsSince` 一次 7 天查询 + 内存过滤，文案以「发信保护：」开头）：
单业务员单日 50 封（`发信保护：今天已达到每邮箱 50 封上限`）；同收件域名 10 分钟 5 封
（`发信保护：同一收件域名 10 分钟内最多发送 5 封`）；近 7 天样本 ≥20 且退信率 ≥10%
（`发信保护：近 7 天退信率 X%，已暂停外发`）。

留痕：prospect_touchpoints 触点（requestId 带 `send:` 前缀，先查重放）；
outbound_email_logs 台账（`oel_` 前缀，message_id 归一存储：去尖括号、小写）；
跟进记录仅在非重放时落库；线索回写 lastActivityAt=「刚刚」、status new→following。

**与 Node 的登记差异**：① mailboxId 由请求传入，发件地址/显示名/SMTP 连接取 D5
邮件账号（Node 读 users 表 per-user SMTP 配置与 lastDevelopmentEmail* 回写——Go
users 表无这些列，不回写）；② SMTP 错误不再逐码翻译（MailService.Send 已返回中文
业务错误）；③ 追踪像素（buildTrackedEmailHtml）与 SPF/DKIM 预检不移植；
④ message_id 域固定 `goodjob-crm.local`（Node 用 EMAIL_MESSAGE_ID_DOMAIN 配置）；
⑤ 搜客候选 lifecycle_status 检查不移植（无 TenantProspect/ProspectCandidate 模型）。

**实现入口**：`apps/server/internal/service/lead.go`（SendEmail 及风控/血缘 helpers）、
`repository/outbound_email.go`、`model/outbound_email.go`、`dto/lead.go`、
`handler/lead.go`、`server/lead_send_email_test.go`。

## 7. 兼容层：首屏 `refreshAll`

前端启动时用**无 `catch` 的 `Promise.all`** 拉取一整批端点（`apps/web/src/modules/dashboard.ts`
的 `refreshAll`）。任一失败会中断整页首屏，因此这一批端点必须全部返回 `200`。

**阶段 A 已收口：这一批端点全部接真实查询，兼容层 `handler/compat.go`（返回空结构的
`compatGet`）已删除。** 已接真实查询的成员与对应章节：

| 路径 | 契约章节 |
|---|---|
| `GET /api/dashboard/summary` | 6k |
| `GET /api/import-export/jobs` | 6l |
| `POST /api/customs-documents/export` | 8c |
| `/api/files/...`（分块上传与下载） | 8d |
| `GET /api/wecom/messages` | 6n |
| `GET /api/tools/ai-config` | 6o |
| `GET /api/tools/ocr/jobs/current` | 6p |
| `GET /api/knowledge/assets` | 6q |
| `GET /api/tools/website-opportunities` | 6r |

这批端点都需登录（未登录应 401 让前端回登录页，而不是假装成功返回空数据）。
表为空时返回合法空结构（`{assets:[]}`、`{opportunities:[]}` 等），不是 `null`。

## 8. IAM 能力快照

`GET /api/iam/capabilities` 返回 `{snapshot}`，`snapshot.source` 有三态：

- `platform`：平台运营身份（`platform_operators` 等表存在时）；
- `iam`：租户成员身份（`tenant_memberships` 等表存在时）；
- `legacy_compatibility`：以上表缺失时，按 `users.role` 推导的兼容分支（个人版 / legacy 库）。

表缺失不算错误：仓储层把「表不存在」识别为空身份（`isMissingTable`），上层自然回退到
`legacy_compatibility`，接口仍返回 `200`。前端对 capabilities 失败有 `catch`，但正常路径应成功。

## 8b. SSE 事件流（TODO D4，Go 后端改进项）

`GET /api/events/stream`，`text/event-stream` 长连接推送业务事件。需登录
（未登录 401）；鉴权口径与第 3 节一致（Bearer 头优先，`gj_session` cookie 兜底；
GET 不需要 CSRF）。

### 8b.1 wire 格式

与 Node 端 SSE 端点同形：连接建立先发一行 `retry`，之后每个事件是
`id:` / `event:` / `data:` 三行加空行；心跳是 `: ping` 注释行，客户端解析时跳过：

```
retry: 3000

id: 1
event: todo.created
data: {"ruleId":"r1","count":2,"source":"reminder_rule","createdAt":"2026-12-07T10:00:00+08:00"}

: ping
```

- `id` 是进程内单调递增整数（每条事件 +1，被可见性过滤掉的事件**不占流上的编号**）。
- 心跳间隔 15s（与 Node 端 SSE 一致）；`retry: 3000`（断线后浏览器等 3s 重连）。
- 请求超时中间件对这条连接不生效：SSE 的生命周期就是连接本身。

### 8b.2 事件类型与可见性

| event | 负载（data 行 JSON） | 来源 |
|---|---|---|
| `todo.created` | `{ruleId, count, source: "reminder_rule", createdAt}` | 提醒规则调度器生成待办（当前唯一真实来源） |
| `todo.updated` / `reminder.run` | 未定稿（骨架常量已登记） | 接业务时按本节格式补充负载定义并在此登记 |

可见性与列表接口同一口径：**本人可见（`ownerId` 相等）、同团队可见（`teamId` 相等）、
管理员全量**。没有归属信息的事件不投递给任何人。

### 8b.3 与 Node 端的差异（登记在案）

Node 端的 SSE 是「一个业务动作自带一条流」（prospect-runs / website-probe /
agent plan / WhatsApp QR 四个端点，事件写入随动作落库，terminal 事件后关流，
`Last-Event-ID` 游标续传）。GoWork 改为**全局总线 + 按身份过滤**（D5 同款
「允许重设计」）：一处挂载、多事件类别复用。当前不支持 `Last-Event-ID`
续传——`id` 只用于客户端识别断线期间丢了多少事件，重连后由客户端刷新
列表接口兜底。`retry`、心跳间隔、行格式保持与 Node 一致。

## 8c. 报关资料导出（TODO D2，Go 后端改进项）

`POST /api/customs-documents/export`，响应体是 xlsx 字节流（与 SSE 同理不走
裸 JSON 序列化钩子；鉴权口径与第 3 节一致）。Node 端唯一的真实服务端 Excel
生成是同一个端点（`customs-export.ts`，xlsx-js-style 生成 7 个 sheet 的报关
资料包），本节契约与 Node 逐单元格对齐；Node 的 `/api/import-export/*` 客户
导出/导入是 JSON 任务协议（xlsx 由前端拼装），不在服务端文件范围内。

### 8c.1 请求

```
POST /api/customs-documents/export
Content-Type: application/json

{"customsDocument": { ...报关资料, dealId, customerId, items[] }}
```

报关资料字段对齐 Node 的 `CustomsDocument`（只含文件内容用得到的键：shipper/
shipperAddress/shipperTaxNo/consignee/consigneeAddress/manufacturer/
manufacturerTaxNo/transportMode/vesselName/exitPort/exitDate/issueDate/
tradeMode/supervisionMode/tradeCountry/destinationCountry/packageType/
packageCount/grossWeight/netWeight/tradeMethod/contractNo/currency/incoterm/
paymentTerm/items）；items 每行对齐 `TradeDocumentItem` 的导出键（product/
productEnglish/model/hsCode/inspectionCode/brand/brandType/exportBenefit/
quantity/unit/unitPrice/originCountry/weightKg/packageCount）。数值列承接
JSON 弱类型（字符串数字也能解析，对齐 JS `Number()`）。

### 8c.2 校验与错误

| 状态 | 场景 | 响应 |
|---|---|---|
| 400 | 无 `customsDocument` 或无 `dealId` | `{message:"报关资料数据不完整"}` |
| 401 | 未登录 | 第 3 节标准 401 |
| 404 | 商机不存在**或** `canSeeOwner` 不过（含团队外商机） | `{message:"商机不存在"}` |
| 404 | 客户不存在（`customer.id === customsDocument.customerId && === deal.customerId && canSeeOwner` 三条同时成立才算找到） | `{message:"客户不存在"}` |
| 422 | 必填字段缺失（11 个文本字段 + 包装件数/总毛重/总净重 > 0 + items 每行 6 项） | `{message:"请先补齐：〈前 4 项顿号拼接〉[ 等N项]", code:"CUSTOMS_EXPORT_INCOMPLETE"}` |

422 文案与 Node 一致：缺项超 4 项时前 4 项顿号拼接后追加「 等N项」。

### 8c.3 成功响应

- `Content-Type: application/vnd.openxmlformats-officedocument.spreadsheetml.sheet`
- `Content-Disposition: attachment; filename="customs-{issueDate}.xlsx"; filename*=UTF-8''{encodeURIComponent(companyFullName-报关资料-issueDate.xlsx)}`
- 文件内容：7 个 sheet，顺序固定——报关单、申报要素、发票、箱单、合同、
  委托书、填制规范。所有单元格为预计算纯值（无公式），样式（配色/合并/
  列宽/行高/斑马纹/`#,##0.00` 千分位）与 Node `customs-export.ts` 一致；
  验收测试用 excelize 读回逐单元格断言（`server/customs_export_test.go`）。
- 副作用：写一条 `import_export_jobs` 记录（id `io_customs_export_{毫秒时间戳}`、
  name `报关资料导出：{customer.company}`、type `export`、rows = items 数、
  status `done`），第 6l 节的任务列表端点能看到。

### 8c.4 与 Node 端的差异与欠账（登记在案）

- Node 的 7 个 sheet 由 xlsx-js-style 生成，Go 侧用 excelize 复刻内容与呈现
  参数；字体渲染、打印边距等「像素级保真」细节（高级模板 export-xlsx/
  preview-xlsx 的图片与 PDF、trade-document-import 的 xlsx/OCR 解析、
  excel-preview）不在本期范围——这些属独立服务能力，登记为欠账，
  不进宿主子进程（TODO D2 原则）。
- Go 侧**不发明**导入端点：Node 服务端没有真实 xlsx 导入实现
  （analyze 属 OCR 欠账），故不提供对应路由。

## 8d. 文件中心（TODO D3，Go 后端改进项）

`/api/files/...`：分块上传（会话 → 分片 → 合并）与断点续传下载。
需登录（未登录 401），鉴权口径与第 3 节一致（Bearer 头优先，`gj_session`
cookie 兜底；写方法走 cookie CSRF 校验）。与 SSE / 报关导出同理**不走裸 JSON
序列化钩子**：分片上传是二进制请求体、下载是 Range 字节流，端点组在
router.go 的旁路中间件链上（去 RequestTimeout，其余中间件一致）。

### 8d.1 端点

| 方法与路径 | 作用 |
|---|---|
| `POST /api/files/upload-sessions` | 创建分块上传会话 |
| `GET /api/files/upload-sessions/:id` | 查会话（续传前对账） |
| `PUT /api/files/upload-sessions/:id/chunks/:index` | 上传一个分片（二进制请求体） |
| `POST /api/files/upload-sessions/:id/complete` | 合并分片为最终文件 |
| `POST /api/files/upload-sessions/:id/abort` | 作废会话并清理分片 |
| `GET /api/files/:id` | 文件元数据 |
| `GET /api/files/:id/content` | 下载（Range 断点续传） |

### 8d.2 上传协议

- **创建会话**：请求 `{originalName, size, chunkSize, sha256?, clientToken?}`。
  约束：`1 ≤ size ≤ 2 GiB`、`1 ≤ chunkSize ≤ 16 MiB`；`totalChunks = ceil(size/chunkSize)`。
  响应是会话视图 `{id, clientToken, originalName, size, chunkSize, totalChunks,
  received, status, expiresAt}`（status 为 `open`）。
  幂等：同 `clientToken` 的 open 会话直接续用；同 `clientToken` 的成品文件直接
  返回 completed 视图（不再重传）。单人同时 open 会话上限 5，超过 429
  `code=UPLOAD_SESSION_LIMIT`。会话有效期 2 小时，分片上传会滚动续期；
  过期会话由定时任务置 `expired` 并清理分片。
- **传分片**：`PUT .../chunks/:index`，请求体是原始分片字节，`index` 从 0 计；
  分片超过会话登记的 `chunkSize` 回 413。响应 `{received, missing}`（序号升序）。
  分片可重复上传（覆盖写），这是续传的补块路径。
- **合并**：`POST .../complete`，请求体 `{sha256?}`（可选，与创建会话时登记的
  sha256 双向比对，不一致 400）。仍有缺片时 409 `code=UPLOAD_CHUNKS_MISSING`；
  合并后字节数与会话登记不一致时 409 `code=UPLOAD_SIZE_MISMATCH`；
  内容 sha256 与登记不一致时 409 `code=UPLOAD_SHA256_MISMATCH`。
  成功返回会话视图（status `completed`，带 `fileId` 与 `sha256`）。
- **作废**：`POST .../abort` → status `aborted`，分片目录被清理；
  已结束的会话再传分片 / complete 回 409 `code=UPLOAD_SESSION_NOT_OPEN`。

### 8d.3 下载与 Range 语义

- `GET /api/files/:id/content`，响应头固定带 `Accept-Ranges: bytes`、
  `ETag: "<sha256>"`、`Content-Disposition: attachment; filename=...`、
  `X-Content-Type-Options: nosniff`。
- 无 Range 头：200 全量。
- `Range: bytes=A-B` / `bytes=A-` / `bytes=-N`（后缀 N 字节）：206 +
  `Content-Range: bytes A-B/total`。
- 越界（start ≥ size）与多区间（`bytes=0-1,5-6`，不实现 multipart）：
  416 + `Content-Range: bytes */total`，`code=RANGE_NOT_SATISFIABLE`。
- 元数据端点 `GET /api/files/:id` 返回 `{id, originalName, size, mime,
  sha256, createdAt}`。

### 8d.4 错误

401 未登录；404 文件 / 会话不存在**或**越权（可见性为管理员 / 本人 / 同团队，
越权与不存在同样回 404，不泄露存在性）；400 参数非法（size/chunkSize 越界、
sha256 非 64 位十六进制、index 非数字）。

### 8d.5 与 Node 端的差异（登记在案）

- **对外协议对齐**：端点路径、分块协议（会话 / 序号 / received / complete 校验）、
  Range 语义（206 / 416 / Content-Range）均与 Node `routes/files.ts` +
  `file-storage.ts` 的实现一致；`FILE_MAX_BYTES`（2 GiB）、`FILE_CHUNK_BYTES`
  （16 MiB）、会话 TTL（2h）、open 会话上限（5）同值。
- **存储布局重写**（TODO 备注的既定差异）：Node 是
  `files/yyyy/mm/<key>` + `uploads/<sessionId>/<index>.chunk` 两层目录树；
  Go 侧改为内容寻址的更简布局——完整文件 `objects/<sha 前 2 位>/<余 62 位>`
  （同内容天然只存一份），进行中分片 `chunks/<sessionId>/<6 位序号>`。
  布局是服务端内部实现，不对外暴露，客户端协议不受影响。
- **元数据表对齐 Node 表名**：`files`、`upload_sessions` 两表；Node 的
  `tenant_id`/`visibility`/版本组/派生件/回收站/合规锁定列属 M3-M4 阶段能力，
  Go 侧未移植，对应列不建（不发明半截列）。
- **不发明**：Node 没有的多区间 multipart 下载、分享链接（M3）、按租户配额
  （M4）Go 侧同样不提供。

## 8e. 邮件中心（TODO D5，Go 后端改进项）

邮件账号配置、IMAP 收件同步落库、SMTP 发件。前缀 `/api/mail-center`，
鉴权与其它业务接口一致（Bearer 令牌；团队维度可见）。

### 8e.1 端点

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/accounts` | 本团队的邮件账号列表 |
| POST | `/accounts` | 新建账号（`id` 空） |
| PATCH | `/accounts/{id}` | 编辑账号（路径 id 覆盖 body.id；密码空 = 保留旧值） |
| POST | `/accounts/{id}/sync` | 手动触发一次 IMAP 同步 |
| POST | `/accounts/{id}/check` | 检查已保存账号的 IMAP 连通性 |
| POST | `/test-connection` | 检查表单里（未保存）的连接参数 |
| GET | `/accounts/{id}/folders` | 已同步到的文件夹与计数 |
| GET | `/messages?mailboxId=&kind=&direction=&keyword=&limit=&offset=` | 邮件列表（分页，不含正文） |
| GET | `/messages/{id}` | 邮件详情（含截断正文） |
| POST | `/messages/{id}/read` / `/unread` | 标记已读 / 未读 |
| POST | `/send` | SMTP 发件并落库 |

### 8e.2 字段

账号（`MailAccountItem`）：`id`、`name`、`email`、`enabled`、`insecureTLS`、
`hasImap`/`hasSmtp`（连接参数齐备，含全局回退，才为 true）、`lastSyncAt`、
`lastSyncErr`、`createdAt`。密码（`imapPassword`/`smtpPassword`）只写不读。

账号保存请求（`MailSaveAccountReq`）：`name`、`email` 必填；`imapHost/port/
username/password`、`smtpHost/port/username/password` 可空（空 host 回退全局
`mail.imap` / `mail.smtp` 配置段）；`insecureTLS` 为自签证书场景跳过证书校验。

邮件（`MailMessageItem`）：`id`、`mailboxId`、`folder`、`uid`、`kind`
（`inbox|sent|trash|junk|other`）、`direction`（`in|out`）、`subject`、`from`、
`to`、`snippet`（240 字内摘要）、`read`、`hasAttach`、`size`、`entityId`、
`sentAt`。详情（`MailMessageDetail`）另含 `body`（纯文本正文，截断 20 000 字节）。

发件请求（`MailSendReq`）：`mailboxId`、`to`（合法邮箱）、`subject`（≤500）、
`body`（≤100 000）、`entityId` 可选（关联业务实体）。

### 8e.3 同步增量语义（Go 侧方案，与 Node 不做历史兼容）

- 每账号每文件夹一行游标（`mail_sync_state` 表）：`UIDVALIDITY` + `HighestUID`。
- 同步先 STATUS：UIDVALIDITY 与游标一致 → 只拉 UID > HighestUID 的增量；
  变化 → 清空该文件夹已存邮件并全量重拉（UID 在 UIDVALIDITY 变化后不再可比）。
- 落库按唯一键 `(mailbox_id, folder, uid)` 幂等 upsert，重复同步不产生重复行。
- 首次同步回看 7 天（IMAP SINCE），单文件夹单次最多拉 150 封，正文截断 20 000 字节。
- 文件夹归一化：RFC 6154 special-use 属性优先（`\Sent`→sent、`\Trash`→trash、
  `\Junk`→junk），其次按名字常见拼写，都不中归 other；INBOX 恒为 inbox。
  只同步这四类，其余文件夹跳过。

### 8e.4 错误

401 未登录；404 账号不存在**或**跨团队（不泄露存在性）；400 参数非法
（缺 name/email、to 非邮箱、subject/body 超限、账号停用时手动同步）；
502 IMAP/SMTP 连接或协议失败（`MAIL_CONNECT_FAILED` / `MAIL_SEND_FAILED`）；
503 IMAP/SMTP 未配置（账号与全局配置都缺，`MAIL_NOT_CONFIGURED`）。

### 8e.5 与 Node 端的差异（登记在案）

- **增量语义重写**：Node 侧按全量拉取比对；Go 侧改为 UID 游标（见 8e.3），
  表结构、同步行为均不与 Node 历史兼容。
- **表名沿用**：`mail_center_accounts`、`mail_messages`；新增 `mail_sync_state`
  游标表（Node 没有）。
- **新增能力**：`insecureTLS` 账号开关（自签证书）、手动同步 / 连通性检查端点、
  发件落库 + IMAP Sent 回写（best effort）。

## 8f. 报表与团队看板五端点（TODO D1，Go 后端改进项）

### 8f.1 端点

| 方法与路径 | 说明 | 鉴权 |
|---|---|---|
| `GET /api/dashboard/leaderboard?period=week\|month\|quarter\|year` | 业绩排行榜（近7/30/90/365天窗口） | 登录身份 |
| `GET /api/dashboard/badges` | 本人成就徽章（8 项固定顺序） | 登录身份 |
| `POST /api/dashboard/priority-tasks/batch-process` | 批量生成跟进优先级待办（最多 3 条） | 登录身份 |
| `GET /api/reports/executive` | 经营快照（漏斗/市场/成员效率/风险） | 登录身份 |
| `PATCH /api/reports/executive/note` | 保存快照个人备注（`{note}` ≤1000 字符，trim 后返回 `{note}`） | 登录身份 |

排行榜响应 `{scope: "授权范围"|"仅本人", period: "近7天"|…, entries: [...]}`；
entry 形状 `{userId, userName, avatar, wonAmount, wonCount, newCustomers, conversionRate,
followUps, score, prevWonAmount, rank}`；排序 wonAmount desc → newCustomers desc →
score desc。非法 `period` 值回退 7 天窗口（与 Node 一致，不报 400）。

徽章响应 `{badges: [{id, name, icon, desc, earned, progress}], earnedCount, totalCount: 8}`。

批量待办响应 `{created: [todo...], processed, skipped}`；新建待办 id 形如
`t_priority_<dealId>_<millis>_<已创建数>`，标题含「跟进优先级」，查重键为
本人未完成 + related=deal.title + 标题含「跟进优先级」。

经营快照响应顶层字段：`title, scope{key,label}, period{label,start,end,forecastEnd,asOf,timezone},
amountBasis{label,currencies,exchangeRateApplied:false}, dataStatus, headline, note, reportNote,
metrics{...}, conclusions, funnel, market, forecastByStage, performanceTitle, performance,
riskRows, actions, definitions`。备注超长（>1000 字符）返回 400；账号不存在返回 404。

### 8f.2 聚合实现与方言门控

- **聚合下推 SQL（仅 mysql 档）**：排行榜（按 owner 条件聚合 + leads/deal_events 子查询）
  与徽章（一条 SQL 九个子查询，含 `TIMESTAMPDIFF`）在
  `repository/report.go` 用 gorm `Raw()` 下推；经营快照因需逐商机明细派生（风险理由、
  市场归并、按币种分列），与 Node 同为内存派生，在 service 层用同一批行计算。
- **sqlite / postgres 档**：排行榜、徽章、经营快照三个读端点返回
  **501**（`{"message":"报表聚合仅支持 mysql 存储"}`）；批量待办与备注两个写端点不依赖
  方言 SQL，各档可用。
- **可见性不下推**：可见 ownerId 集合在 service 用 `authz.CanSeeOwner` 计算，SQL 只按
  `owner_id IN (...)` 传参；徽章恒按本人（`canSeePersonalData`）。

### 8f.3 与 Node 端的差异（登记在案）

- **时区口径**：Node 的「本月」（徽章 monthWon、快照 period 边界、效率行跟进计数）按
  服务器本地时区；Go 侧统一用 `Asia/Shanghai` 固定时区。部署机时区为上海时两者一致。
- **scopeKey 恒为 `self`**：Node 会按 IAM dataScope 上探 `tenant/organization`；
  Go 侧 IAM 数据范围未解析（与仪表盘摘要的降级一致），恒返回
  `scope={key:"self",label:"本人业务"}`、`performanceTitle="个人经营效率"`。
- **empty currency 计入**：快照 amountBasis.currencies 中空币种按「未设置」计入（Node 同口径）。
- **测试**：真实 mysql 对拍见 `apps/server/internal/server/report_test.go`（`TestReportMySQL`，
  断言 wonAmount/wonCount/followUps/score/rank/funnel 行数/风险行数与 Node 口径一致）；
  容器不在时 `t.Skip`。

## 9. 契约在代码里的锚点

| 契约要素 | 后端 |
|---|---|
| 成功裸 JSON | `apps/server/internal/server/envelope.go`（去掉信封的序列化钩子） |
| 失败 `{message, code?}` | `apps/server/internal/pkg/response/response.go` |
| 机器码定义 | `apps/server/internal/service/auth.go`（`INVALID_CREDENTIALS` / `TEAM_EXPIRED`） |
| 路由表 | `apps/server/internal/server/router.go` |
| 邮件中心（8e） | `apps/server/internal/service/mail.go`、`internal/repository/mail.go`、`internal/model/mail.go`、`internal/handler/mail.go` |
| 知识库素材列表实现 | `apps/server/internal/handler/knowledge_asset.go`、`service/knowledge_asset.go`、`repository/knowledge_asset.go`、`repository/order.go`、`model/order.go`、`dto/knowledge_asset.go` |
| 网站商机列表实现 | `apps/server/internal/handler/website_opportunity.go`、`service/website_opportunity.go`、`repository/website_opportunity.go`、`model/website_opportunity.go`、`dto/website_opportunity.go` |
| 客户列表实现 | `apps/server/internal/handler/customer.go`、`service/customer.go`、`service/customer_scope.go`、`repository/customer.go` |
| 客户写端点实现 | `apps/server/internal/handler/customer.go`、`service/customer.go`、`repository/customer.go`、`dto/customer.go` |
| 供应商端点实现 | `apps/server/internal/handler/supplier.go`、`service/supplier.go`、`repository/supplier.go`、`model/supplier.go`、`dto/supplier.go` |
| 单证三端点实现 | `apps/server/internal/handler/trade_document.go`、`service/trade_document.go`、`service/document_asset.go`、`repository/trade_document.go` |
| 问题列表实现 | `apps/server/internal/handler/problem.go`、`service/problem.go`、`repository/problem.go`、`model/problem.go`、`dto/problem.go` |
| 文件中心端点实现 | `apps/server/internal/server/file.go`（Range 下载）、`service/file.go`、`repository/file.go`、`model/file.go`、`dto/file.go`、`infra/filestorage/store.go` |
| 产品列表实现 | `apps/server/internal/handler/product.go`、`service/product.go`、`repository/product.go`、`model/product.go`、`model/team_system_settings.go`、`dto/product.go` |
| 发货单列表实现 | `apps/server/internal/handler/shipment.go`、`service/shipment.go`、`repository/shipment.go`、`model/shipment.go`、`dto/shipment.go` |
| 线索列表实现 | `apps/server/internal/handler/lead.go`、`service/lead.go`、`repository/lead.go`、`model/lead.go` |
| 商机列表与创建/编辑实现 | `apps/server/internal/handler/deal.go`、`service/deal.go`、`service/deal_write.go`、`repository/deal.go`、`model/customer_activity.go`（Deal/DealEvent） |
| 待办列表实现 | `apps/server/internal/handler/todo.go`、`service/todo.go`、`repository/todo.go`、`model/todo.go` |
| 待办写端点实现 | `apps/server/internal/handler/todo.go`、`service/todo.go`（写端点与 shouldArchiveTodo/parseDueDate/nextTodoSortOrder/currentMinuteText）、`repository/todo.go`、`dto/todo.go`、`server/todo_write_test.go` |
| 备忘列表实现 | `apps/server/internal/handler/memo.go`、`service/memo.go`、`repository/memo.go`、`model/memo.go` |
| 计划任务列表实现 | `apps/server/internal/handler/plan_task.go`、`service/plan_task.go`、`repository/plan_task.go`、`model/plan_task.go` |
| 计划任务写端点实现 | `apps/server/internal/handler/plan_task.go`、`service/plan_task.go`、`service/plan_task_write.go`（resolvePlanTaskRefs/validatePlanTaskRefs）、`repository/plan_task.go`、`dto/plan_task.go`、`server/plan_task_write_test.go` |
| 计划模板列表实现 | `apps/server/internal/handler/plan_template.go`、`service/plan_template.go`、`repository/plan_template.go`、`model/plan_template.go` |
| 计划模板写端点实现 | `apps/server/internal/handler/plan_template.go`、`service/plan_template.go`、`service/plan_template_write.go`、`repository/plan_template.go`、`dto/plan_template.go`、`server/plan_task_write_test.go` |
| 问题列表实现 | `apps/server/internal/handler/problem.go`、`service/problem.go`、`repository/problem.go`、`model/problem.go` |
| 问题写端点实现 | `apps/server/internal/handler/problem.go`、`service/problem.go`、`service/problem_write.go`、`repository/problem.go`、`dto/problem.go`、`server/problem_write_test.go` |
| 案例列表实现 | `apps/server/internal/handler/case_study.go`、`service/case_study.go`、`repository/case_study.go`、`model/case_study.go` |
| 案例写端点实现 | `apps/server/internal/handler/case_study.go`、`service/case_study.go`、`service/case_study_write.go`、`repository/case_study.go`、`dto/case_study.go`、`server/problem_write_test.go` |
| 备忘列表实现 | `apps/server/internal/handler/memo.go`、`service/memo.go`、`repository/memo.go`、`model/memo.go` |
| 备忘写端点实现 | `apps/server/internal/handler/memo.go`、`service/memo.go`、`service/memo_write.go`、`repository/memo.go`、`dto/memo.go`、`server/memo_write_test.go` |
| 同行池 / 竞争对手 / 案例实现 | `apps/server/internal/handler/{peer,competitor,case_study}.go`、`service/{peer,competitor,case_study}.go`、`repository/{peer,competitor,case_study}.go`、`model/{peer,competitor,case_study}.go` |
| 提成实现 | `apps/server/internal/handler/commission.go`、`service/commission.go`、`repository/commission.go`、`model/commission.go`、`dto/commission.go` |
| 考试列表实现 | `apps/server/internal/handler/exam.go`、`service/exam.go`、`repository/exam.go`、`model/exam.go`、`dto/exam.go` |
| 仪表盘摘要实现 | `apps/server/internal/handler/dashboard.go`、`service/dashboard.go`、`repository/knowledge_asset.go`、`repository/import_export.go`、`dto/dashboard.go` |
| 企微消息实现 | `apps/server/internal/handler/wecom_message.go`、`service/wecom_message.go`、`repository/wecom_message.go`、`model/wecom_message.go`、`dto/wecom_message.go` |
| AI 模型配置实现 | `apps/server/internal/handler/ai_config.go`、`service/ai_config.go`、`repository/ai_model_config.go`、`model/ai_model_config.go`、`dto/ai_config.go` |
| OCR 当前任务实现 | `apps/server/internal/handler/ocr_job.go`、`service/ocr_job.go`、`repository/ocr_job.go`、`model/ocr_job.go`、`dto/ocr_job.go` |
| 导入导出任务实现 | `apps/server/internal/handler/dashboard.go`、`service/import_export.go`、`repository/import_export.go`、`model/import_export_job.go` |
| 企微消息列表实现 | `apps/server/internal/handler/wecom_message.go`、`service/wecom_message.go`、`repository/wecom_message.go`、`model/wecom_message.go`、`dto/wecom_message.go` |
| cookie / CSRF / 令牌来源 | `apps/server/internal/server/middleware/auth.go`、`handler/auth.go` |
| 用户形状 | `apps/server/internal/dto/user.go`、`service/user_mapper.go` |
| IAM 快照 | `apps/server/internal/service/iam.go`、`repository/iam.go` |
| 成员与组织端点实现 | `apps/server/internal/handler/iam_mgmt.go`、`service/iam_mgmt.go`、`repository/iam_mgmt.go`、`model/iam_mgmt.go`、`dto/iam_mgmt.go`、`server/iam_mgmt_test.go` |
| 角色与权限端点实现 | 同上文件（C2 追加）+ `service/iam_catalog.go`、`server/iam_roles_test.go` |
| 临时授权与审计实现 | 同上文件（C3 追加）+ `service/iam_grants.go`（求值正本）、`server/iam_grants_test.go` |
| 审批流实现 | `apps/server/internal/service/approval.go`、`service/approval_graph.go`、`repository/approval.go`、`handler/approval.go`、`model/approval.go`、`dto/approval.go`、`server/approval_test.go` |
| IAM 快照三态实现 | `apps/server/internal/service/iam_snapshot.go`、`repository/iam.go`、`service/iam.go`、`server/iam_snapshot_test.go` |
| SSE 事件流实现 | `apps/server/internal/infra/sse/sse.go`（事件总线）、`apps/server/internal/server/sse.go`（流式端点）、`apps/server/internal/server/router.go`（挂载与链路拆分）、`apps/server/internal/service/reminder_write.go`（`todo.created` 事件源）、`apps/server/internal/server/sse_test.go` |
| 报关资料导出实现 | `apps/server/internal/infra/excel/customs_export.go`（excelize 构建器与缺项校验）、`apps/server/internal/service/customs_export.go`（校验/任务记录/文件名）、`apps/server/internal/server/customs_export.go`（文件端点，绕开 JSON 序列化）、`apps/server/internal/server/router.go`（挂载）、`apps/server/internal/model/customs_export.go`（请求体）、`apps/server/internal/repository/import_export.go`（任务写入）、`apps/server/internal/server/customs_export_test.go`（逐单元格对拍） |
| 报表与团队看板五端点实现 | `apps/server/internal/handler/report.go`、`service/report.go`（口径与可见性）、`repository/report.go`（Raw SQL 聚合）、`dto/report.go`、`model/user.go`（ReportNote）、`repository/user.go`（UpdateReportNote）、`server/report_test.go`（sqlite 501 + mysql 对拍） |

前端消费点（只读参考，不修改）：`apps/web/src/modules/ui.ts`（`api()`）、
`apps/web/src/modules/dashboard.ts`（`refreshAll`）、`apps/web/src/modules/auth.ts`、
`apps/web/src/modules/access-control.ts`。

## 10. 变更流程

契约是两端共用的，一次改动要在同一个提交里闭合：

1. **先改本文档**：形状、码表、字段名先在这里定稿。
2. **再改后端**：`dto` / `errs` / `response`，以及对应 handler / service。
3. **同步两端规范里的摘要**：`apps/server/AGENTS.md` 第 1 节、`apps/web/AGENTS.md` 第 2 节。
   摘要与外链无关，是各自文件里的内联副本，**必须手动跟上**——没有测试抓得到它。
4. **自检**：`task lint`（`go vet` + `staticcheck` + 前端 `tsc`）。
   机器码只有两个，三处应当一致：`grep -c 'TEAM_EXPIRED\|INVALID_CREDENTIALS' docs/contracts/api.md apps/*/AGENTS.md`。

前端 `apps/web/src` 是契约的消费方且本轮**一行不改**：后端一律按前端实际读取的字段与路径实现，
不要求前端适配后端。确需变更契约时，先确认前端代码确实消费得到了该变更。
