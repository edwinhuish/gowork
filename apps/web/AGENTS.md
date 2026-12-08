# AGENTS.md — apps/web

包名 `gowork-web`，ESM，React 19 + Vite 6，构建到 `dist/`。GoodJob CRM 的全部网页界面，
从既有工程 `packages/frontend` 整体迁入。纯前端：不直连数据库，也不直连第三方厂商 API。

**本工程是从既有系统整体迁移的**：界面与交互保持原样，接口形状以迁入代码里已有的
调用为准；后端（`apps/server`）负责对齐这份契约，不要为了配合后端现状去改前端交互。

## 结构

| 路径                                                                         | 内容                                                      |
| ---------------------------------------------------------------------------- | --------------------------------------------------------- |
| `src/main.tsx` / `App.tsx`                                                   | 应用入口与根路由                                          |
| `src/modules/`                                                               | 业务模块（57 个 `.ts`），每个业务域一个，含视图与状态逻辑 |
| `src/integrations/`                                                          | 集成中心与本地运行器页面                                  |
| `src/prototype-api.ts`                                                       | 后端 API 客户端封装                                       |
| `src/modules/ui.ts`                                                          | 全局 HTTP 封装（fetch + CSRF）与弹窗等 UI 原语            |
| `src/modules/auth.ts`                                                        | 登录流程与登录态（MFA 分支、storage.user、路由跳转）      |
| `src/modules/models.ts`                                                      | 后端响应的类型定义，前端消费的字段形状以它为准            |
| `src/self-test.ts`、`src/*-test.ts`                                          | 自测脚本（与模块同名并列）                                |
| `src/planet.ts`、`customer-map.ts`、`prospect-radar.ts`、`lead-ai-search.ts` | 可视化与线索工具                                          |
| `tests/*.spec.ts`                                                            | Playwright 端到端用例                                     |
| `vite.config.ts`                                                             | 开发代理配置                                              |
| `Taskfile.yml`                                                               | 统一入口任务（install / dev / build / lint / clean） |

## 取数与认证（契约要点）

这一段是本工程**实际消费**的接口形状，自包含；改动前端调用前先确认后端是否已提供该形状。

- 请求一律走 `modules/ui.ts` 的 `api<T>()`：`credentials: "same-origin"`；非幂等请求
  （非 `GET/HEAD/OPTIONS`）从 `gj_csrf` cookie 读 token 写进 `x-csrf-token` 头；响应非 2xx 时
  抛出带 `code` / `status` / `retryAfter` 的 `Error`，401（登录接口本身除外）会清除
  `localStorage` 登录态——前端不做任何 token 刷新。
- 路径前缀是 **`/api`**（不是 `/api/v1`），dev 由 vite 代理到后端 `127.0.0.1:8080`。
- 成功响应是**裸 JSON**：接口对象直接是顶层，没有 `code/message/data` 信封；失败是
  `{message, code?}`，`code` 为字符串机器码，现有：`TEAM_EXPIRED`（401）、`INVALID_CREDENTIALS`（401）、
  `CUSTOMER_DUPLICATE`（409，客户创建查重，原样展示 `message`）、
  `SUPPLIER_DUPLICATE`（409，供应商创建查重）、`SUPPLIER_CODE_DUPLICATE`
  （409，供应商编码被占用，提示换编码）、
  `LEAD_DUPLICATE`（409，线索创建查重，原样展示 `message`）。
  另有兜底规则：数据库唯一键冲突统一回 409（无专属机器码，直接展示 `message`）、
  外键失败统一回 400「关联数据不存在或已被引用…」——这两类都不会折成 500。
- **写端点幂等重放（Go 后端独有，前端当前未启用）**：写请求可带 `Idempotency-Key` 头
  （客户端生成、同一次操作内不变的 UUID），TTL 内带同键重放会拿到首次响应且不再执行；
  同键请求处理中回 409「相同幂等键的请求正在处理中，请稍后重试」，键超长 400。不带键的
  请求行为完全不变。对接自动重试逻辑时可利用它做到「重试不重复创建」。
- **SSE 事件流（后端已提供，前端暂未消费；对接时按此形状）**：`GET /api/events/stream`，
  `text/event-stream` 长连接，需登录（cookie 自动携带；GET 不需要 CSRF）。连接建立先收
  `retry: 3000`；事件块为 `id:`/`event:`/`data:` 三行加空行，心跳 `: ping` 注释行（15s）解析时跳过。
  当前唯一真实事件 `todo.created`，负载 `{ruleId, count, source:"reminder_rule", createdAt}`，
  语义「提醒规则为你生成了 N 条待办」——收到后刷新待办列表即可，事件不携带完整待办。
  事件按本人/同团队/管理员过滤，前端无需再过滤归属；不支持 `Last-Event-ID` 续传，
  断线重连（浏览器自动按 retry 间隔）后拉列表接口兜底。`todo.updated`/`reminder.run`
  为骨架类别，负载未定稿，消费前先确认后端契约（SSE 一节）是否已登记。
- 登录：`POST /api/auth/login`，入参 `{ email, password }`，响应 `{ token, csrfToken, user }`；
  `mfaRequired` 缺省即视为 false，直接 `completeLogin(user)`。后端同时下发 `gj_session`
  （HttpOnly）与 `gj_csrf`（可读）两枚 cookie，前端只读 `gj_csrf`。
- 登录态存 `localStorage`（`storage.user`）；`GET /api/auth/me` 返回 `{ user }` 用于校验/刷新；
  权限快照来自 `GET /api/iam/capabilities`，取 `{ snapshot }` 的 `snapshot.source`
  （`platform` 时进平台运营台，否则进业务首屏）。
- 客户列表：`GET /api/customers?scope=mine|public|team`（缺省 `mine`，`team` 与 `mine` 同义），
  响应 `{ customers: Customer[], mineCount, publicCount }`；两个计数恒为「我的 / 公池」口径，
  与 `scope` 无关。非法 `scope` 后端回 `400 {"message":"客户范围参数无效"}`。
  `Customer` 形状逐字段对应 `src/modules/models.ts` 的 `Customer`，派生字段
  （`pipelineStage`/`pipelineAmount`/`activeDealCount`/`activities`/`lastActivityAt`/
  `pendingIntelligence`/`pendingIntelligenceCount`/`wonDealCount`/`wonDealAmount`/`lastWonAt`/
  `hasWonDeal`/`lifecycleStatus`/`grade`/`ownerName`/`whatsappPhone`/`previousOwnerName`/
  `releasedByName`/`poolStatus`）都由后端算好，前端不再自行推导。
  已知差异：`pendingIntelligence[]` 目前只有 `id`/`teamId`/`ownerId`/`customerId`/`status`/`createdAt`，
  Node 侧的 `sourceLabel`/`suggestedFields`/`evidenceRefs` 等展示字段尚未提供，渲染时按缺省处理。
- 客户写端点（已接真实查询）：
  - `POST /api/customers` → `{ customer }`。缺省值由后端补（`country`→未知、`contact`→待维护、
    `stage`→询盘、`health`→72、`source`→手动新增、`grade`→C、`nextReminder`→明天 10:00），
    前端 payload 可以只传 `company`。`whatsapp` 必须匹配 `^\+[1-9]\d{6,14}$` 或留空，否则 400。
    团队内「公司名+国家」重复（大小写/空白不敏感）回 `409 {"message":"客户已存在：「X」（Y）已在客户列表中，不能重复添加","code":"CUSTOMER_DUPLICATE"}`。
  - `PATCH /api/customers/{id}` → `{ customer }`。全字段可选；公池客户回 409「公池客户为只读…」，
    不可见/不存在回 404「客户不存在」。
  - `POST /api/customers/bulk-delete`（body `{ids: string[]}`）→ `{ deleted, customers }`；
    `customers` 是删除后「我的」列表，前端用它整体刷新；一条都删不到回 404「未找到可删除的客户」。
  - `POST /api/customers/{id}/activities`（body `{type, content, nextReminder?}`，
    type ∈ call/email/whatsapp/wechat/meeting/note）→ `{ activity, customer }`；
    `nextReminder` 非空时后端同步客户的下一提醒，前端无需再发一次 PATCH。
- 供应商端点（已接真实查询）。**与客户的口径差异：供应商是团队共享资产**，
  后端按 `teamId` 返回本团队全量，前端不做「我的 / 公池」切换，也没有可见性参数：
  - `GET /api/suppliers` → `{ suppliers: Supplier[] }`，按更新时间倒序。
  - `POST /api/suppliers` → `{ supplier }`。`code` 只允许字母/数字/`. _ -`（非法字符直接 400），
    留空由后端自动生成 `SUP-0001` 顺延；`grade`/`status` 非法值后端清洗（→C / →active），
    `companyFullName` 留空回落 `company`。团队内「公司名+国家」重复（空白不敏感）回
    `409 {"message":"供应商已存在：「X」（Y）已在供应商库里","code":"SUPPLIER_DUPLICATE"}`；
    编码被占用回 `409 {"message":"供应商编码「X」已被占用，请换一个","code":"SUPPLIER_CODE_DUPLICATE"}`。
  - `PATCH /api/suppliers/{id}` → `{ supplier }`。全字段可选，未提交保留原值；
    `code` 传空串保留原编码；不存在回 404「供应商不存在或无权访问」。
  - `POST /api/suppliers/bulk-delete`（body `{ids: string[]}`）→ `{ deleted: string[], suppliers }`。
    **注意 `deleted` 是被删 id 数组**（与客户域的完整对象数组不同）；一条都删不到回
    404「未找到可删除的供应商」。
- 线索列表：`GET /api/leads`（回收站 `GET /api/leads?trash=true`，只认字符串 `"true"`），
  响应 `{ leads: Lead[] }`；`Lead` 逐字段对应 `src/modules/models.ts` 的 `Lead`，
  **无派生字段**（不补 `ownerName`），空值兜底由后端按 Node 口径补齐
  （`intent`→`"中"`、`stage`→`"新线索"`、`status`→`"new"`、`sourceType`→`"outbound"`、`sourceChannel`→`"manual"`）。
  `deletedAt`/`purgeAt`/`assignedAt` 无值为 `null`；`lastEmailReplyAt`/`statusBeforeDelete` 无值时该键不出现。
- 线索写端点批次 1（已接，共 6 条）。创建/编辑/删除的 payload 与 Node 一致：
  - `POST /api/leads`（body `{company, contact?, country?, email?, phone?, wechat?, source?, intent?, stage?,
    estimatedAmount?, nextFollowAt?, remark?, inquiryContent?, sourceType?, sourceChannel?, sourceCampaign?,
    externalId?, sourceUrl?}`）→ `{ lead, sourceEvent, duplicate }`。只传 `company` 即可，缺省值由后端补
    （`source`→手动录入、`intent`→中、`stage`→新线索、`sourceType`→outbound、`sourceChannel`→manual）；
    `intent` ∈ 高/中/低、`sourceType` ∈ outbound/inbound/offline/referral/import，非法值 400。
    团队内「公司名+国家」重复（大小写不敏感、空白压平）回
    `409 {"message":"线索已存在：「X」（Y）已在线索列表中，不能重复添加","code":"LEAD_DUPLICATE"}`；
    `externalId` + `sourceChannel` 与本人已有来源事件相同时返回原线索且 `duplicate=true`（幂等回放，不新建）。
  - `PATCH /api/leads/{id}` → `{ lead }`。全字段可选（另加 `status` ∈ new/following/converted/invalid），
    未提交保留原值；阶段变更由后端自动留 stage 活动，前端无需再发活动请求。
  - `DELETE /api/leads/{id}`（body `{reason?}` 可空）→ `{ lead }`：移入回收站（30 天后清除），
    `status` 变 invalid、`statusBeforeDelete` 暂存原状态、`purgeAt` 给出清除时间。
  - `POST /api/leads/{id}/restore` → `{ lead }`：恢复，`status` 回删除前状态。
  - `DELETE /api/leads/{id}/permanent` → `{ ok, id, sourceEventsDeleted }`：**只允许删回收站里的**；
    已转客户的线索回 400「必须保留来源追溯」。
  - `POST /api/leads/{id}/activities`（body `{type?, content, nextFollowAt?}`，
    type ∈ call/wechat/whatsapp/linkedin/email/meeting/note，非法或缺省回 note）→ `{ activity, lead }`；
    `nextFollowAt` 非空时后端同步线索的下次跟进，status 为 new 时自动推进 following。
- 线索写端点批次 2（后端已接，前端暂未消费；对接时按此形状）：
  - `GET /api/leads/assignable-members` → `{ members: {id,name,role,avatar}[] }`：可指派员工
    （同团队在职、排除自己与 super_admin）。无 `lead.assign` 权限回
    403「没有指派线索的权限」。
  - `GET /api/leads/assignments` → `{ assignments: {leadId,company,country,stage,status,ownerId,
    ownerName,fromOwnerId,fromOwnerName,assignedBy,assignedByName,assignedAt,note}[] }`：
    按 `assignedAt` 倒序；姓名查不到为「已删除账号」，`fromOwnerName` 空串表示无原负责人。
    无权限回 403「没有查看线索指派的权限」。
  - `POST /api/leads/{id}/assign`（body `{toOwnerId, note?}`）→ `{ lead, changed, message }`：
    `changed=false` 表示目标已是负责人（message「线索已在 X 名下」），不写库。
    垃圾箱 400「垃圾箱中的线索不能指派」；接收人无效 400「接收人不存在、已停用或不在本团队」。
  - `POST /api/leads/bulk-assign`（body `{ids(1..200 去重), toOwnerId, note?}`）→
    `{ assigned: string[], skipped: {leadId, reason}[], message }`；skip reason 一律
    「线索不存在或无权访问」。
  - `POST /api/leads/{id}/social-touch`（body `{channel ∈ call/wechat/whatsapp/linkedin,
    message, nextFollowAt?}`）→ `{ activity, lead }`；activity.type 存渠道英文值，
    content「<渠道中文>触达：<message>」，status new→following。
  - `GET /api/leads/{id}/conversion-preview` → `{ lead, customerMatches: {customer, score,
    reasons: string[], activeDealCount}[] }`：score 降序，空数组表示无候选。
  - `POST /api/leads/{id}/convert`（body `{customerMode:"existing", customerId, createDeal?,
    deal?: {title?, product?, amount?, quantity?, unitPrice?, nextAction?}}`）→
    `{ lead, customer, deal?, duplicate }`：`duplicate=true` 为已转回放（customer 可 null、
    无商机时 deal 键不出现）；`createDeal=false` 时同样无 deal 键。PROSPECT 渠道线索回
    409「智能获客线索必须通过候选客户转客户接口确认入库」。
  - `POST /api/leads/{id}/send-email` **后端未实现**（依赖出站邮件基础设施），
    登记 `docs/TODO.md`，前端不要调用。
- 商机列表：`GET /api/deals`，响应 `{ deals: Deal[], events: DealEvent[] }`。
  `Deal` 逐字段对应 `src/modules/models.ts` 的 `Deal`，**无派生字段**；后端兜底 `currency`→`"USD"`、
  `nextAction`→`"安排下一步跟进"`、`amountType` 空时按阶段推导、`stageChangedAt` 空时给服务端当前时间；
  `items` 由后端从 `items_json` 解析（过滤空 `product`、缺 `id` 补 `deal_item_<序号>`）。
  `deals` 不保证顺序；`events` 按 `createdAt` 倒序、只含可见商机的事件，`operatorName` 查不到时为 `"未知操作人"`。
  `closedAt`/`archivedAt`/`revisitAt`/`wonReason`/`lostReason`/`lostReasonCategory`/`orderId`/`packagingPlanId`
  以及事件的 `fromStage`/`toStage`/`nextAction`/`nextActionAt`/`relatedDocumentId` 无值时该键不出现。
- 商机写端点（已接真实查询）：
  - `POST /api/deals`（body `{customerId, title, product, quantity?, unitPrice?, items?, amount?,
    currency?, nextAction, nextActionAt, expectedCloseAt?, packagingPlanId?, recommendationId?}`）→
    `{ deal, recommendation }`（`recommendation` 当前恒为 null）。必填 `customerId/title/product/
    nextAction/nextActionAt`；`currency` 须匹配 `^[A-Z]{3}$` 否则 400；`items` 1..50 行、每行
    `product` 必填且 `quantity>0`。派生字段由后端算：`product` 汇总文案、`quantity`=Σ、
    单条时 `unitPrice` 取该条否则 0、`amount` 有 items 用 Σq*p 否则提交值否则 q*p、
    `stage` 固定询盘、`ownerId/teamId` 取所选客户。客户不可写回 404「客户不存在」或
    409「公池客户为只读，请先领取后再操作」。
  - `PATCH /api/deals/{id}`（body 同创建但不含 `recommendationId`）→ `{ deal }`。全量更新：
    `packagingPlanId` 不传保持原值、传空串清空；`ownerId/teamId` 跟随新客户。
    不存在/不可见 404「商机不存在」；已归档 400「已归档商机不能编辑」；事件流自动记
    `updated` 事件（改了客户/金额/下一动作时），前端无需自行补事件。
  - `PATCH /api/deals/{id}/stage`（body `{stage, result, nextAction?, nextActionAt?,
    expectedCloseAt?, transitionReason?, wonReason?}`）→ `{ deal, customer }`。
    必填 `stage(1..200)` 与 `result(1..2000)`。阶段按活跃序 `询盘→已联系→已报价→样品→谈判→成交`
    **相邻推进**（`distance==0` 回 400「请选择不同的目标阶段」；`distance>1` 需管理员 override
    权限并附 `transitionReason`，否则 400「默认只能相邻推进…」；注意样品→成交隔一档，须先过谈判）。
    目标为已报价及以后必须带 `expectedCloseAt`；目标为成交必须带 `wonReason`（400「确认成交
    必须填写客户确认依据」）。成交后端同步客户 `lifecycleStatus=won/wonAt/wonByDealId`；
    **无论是否成交，响应都带完整派生视图 `customer`**。事件由后端按阶段记
    `quote/sample/negotiation/won/stage`，前端无需补事件。
  - `POST /api/deals/{id}/lost`（body `{category(1..80), reason(1..2000), revisitAt?}`）→
    `{ deal }`。已成交回 400「已成交商机不能标记丢单」；已归档 400；已丢单可重复提交。
    后端更新丢单原因/复访日期并自动写下一动作（有 `revisitAt` →「按复访日期重新评估需求」，
    否则「完成丢单复盘」），事件 `type=lost`。
  - `POST /api/deals/{id}/events`（body `{type: follow_up|quote|sample|negotiation|payment,
    content(1..2000), nextAction(必填), nextActionAt(必填)}`）→ `{ deal, event }`。
    记录进展必须同步下一动作；`type=payment` 后端会给事件文案加「（销售记录，未经财务核销）」
    后缀；事件不推进阶段（fromStage=toStage=当前阶段）；已归档 400。
  - `GET /api/deals/{id}/win-probability` → `{ winProbability(1..99), factors[5]
    {name,score,description}, advice, isClosed }`。只读端点；`isClosed` 为 true 时
    （成交/丢单）展示终态提示即可，advice 为纯文本拼接的建议。
  - `POST /api/deals/{id}/archive` / `POST /api/deals/{id}/restore` → `{ deal }`。
    archive 仅成交可调（非成交 400「只有成交商机可以归档」）；restore 仅归档态可调
    （400「该商机不在归档状态」），恢复后阶段保持成交/丢单不变。
  - `POST /api/deals/{id}/duplicate` → `{ deal }`（副本）。归档商机 400；副本阶段回
    「询盘」、标题带「（副本）」、明细重发独立 id、终态字段清空。
  - `GET /api/deals/closed?page&pageSize&keyword&status&stage&month` →
    `{ deals[], total, page, pageSize, counts{won,lost,revisit,archived} }`。
    status ∈ all/成交/丢单/archived；month 格式 YYYY-MM（按 closedAt||archivedAt）；
    pageSize 会被夹到 5..50；counts 基于过滤后的全集。
  - `DELETE /api/deals/{id}` → `{ ok: true, removed: { events, todos, quoteHistory } }`。
    有关联单据回 400（文案列出前 3 份单据 type+编号），需先处理单据；删除成功后商机、
    事件流与挂商机待办一并消失，前端需同步清空本地缓存态。
  - `PATCH /api/deals/{id}/packaging-plan`（body `{planId}`，空串=解除）→ `{ deal }`。
    本库暂无包装方案库，planId 非空恒 503「包装方案库不可用」；解除关联与重复同值不记事件。
  - `POST /api/deals/{id}/generate-customs` → `{ customsDocument, customer, deal, source }`。
    只读预生成；source ∈ trade_document（关联 PI/CI，label「PI · 编号」）| deal（回退）；
    customsDocument 为报关要素摘要对象，前端直接展示即可。
- 待办列表与写端点：`GET /api/todos`，响应 `{ todos: Todo[] }`。`Todo` 逐字段对应 `src/modules/models.ts` 的 `Todo`。
  **只返回当前登录用户本人的待办**（与角色/团队无关）；排序 `done ASC, created_at DESC`；
  `status` 空兜底 `"pending"`；`dueAt` 是字符串（可为自然语言）。`impactAmount` 为 NULL、
  字符串外键（`customerId` 等）空、时间列（`historyAt`/`completedAt`/`cancelledAt`）无值时该键不出现。
  列表请求会内联归档过期待办（`historyAt` 落库），前端无需手动触发。
  写端点（契约 6c.1，响应里的 `todo` 同 `Todo` 形状）：
  - `POST /api/todos` body `{title, type?, priority?, dueAt?, related?, customerId?, triggerKey?}`；
    type 缺省 other、priority 缺省 normal；`sortOrder` 恒为负数递减；带 `triggerKey` 且本人已有同键
    待办时响应 `{todo, deduplicated: true}`（返回已有那条），无键命中时响应只有 `{todo}`。
  - `PATCH /api/todos/{id}`：全字段可选（`done` 是布尔）；已取消的待办回 409
    「该待办已取消：${reason}」；挂提醒的待办 `done=true` 必须带 `completionResult`
    （400「请填写本次跟进处理结果」）；挂提醒的 `dueAt` 变更必须带 `snoozeReason`
    （400「延期提醒请填写原因」）；**`done=true` 时响应里 `status` 恒为 `"pending"`**（服务端强制）。
  - `POST /api/todos/{id}/complete` body `{completionResult?}` → `{ todo }`（挂提醒必填结果）。
  - `POST /api/todos/archive-due` → `{ archived: Todo[] }`（数组，不是计数）。
  - `POST /api/todos/{id}/restore` → `{ todo }`（恢复后 `dueAt` 是「YYYY-MM-DD HH:mm」当前分钟文本）。
  - `POST /api/todos/reorder` body `{ids, mode?, targetId?}`，mode ∈ manual/top/bottom；
    → `{ todos }` 按新顺序；manual 会清掉置顶，top/bottom 给 targetId 那条置顶。
  - `DELETE /api/todos/{id}` → `{ ok: true, id }`；挂提醒的待办回 400
    「跟进提醒需完成或标记无需处理，不能直接删除」，需先完成或标记无需处理。
- 备忘列表：`GET /api/memos`（回收站 `GET /api/memos?trash=true`，只认字符串 `"true"`），
  响应 `{ memos: Memo[] }`。`Memo` 逐字段对应 `src/modules/models.ts` 的 `Memo`。
  **只返回当前登录用户本人的备忘**（与角色/团队无关）；排序 `pinned DESC, archived ASC, updated_at DESC`。
  与待办不同，备忘**每个键恒存在**：`content`/`category`/`tags`/`customerId`/`dealId` 空值为 `""`，
  `deletedAt`/`updatedAt` 无值为空串 `""`（不是 `null`、也不缺键），渲染时按空串处理。
  备忘写端点已接（契约 6i.1，响应里的 `memo` 同 `Memo` 形状，含 `ownerId`/`teamId`）：
  `POST /api/memos`（`title` 必填，`category` 缺省「客户备忘」）；`PATCH /api/memos/{id}`
  （全可选，含 `pinned`/`archived`）；`DELETE /api/memos/{id}`（**软删除**进回收站，幂等，
  `{ok, id}`）；`POST /api/memos/{id}/restore` 与 `DELETE /api/memos/{id}/permanent`。
  引用校验失败 400（无公池检查）；回收站行 PATCH 404、未删除行 restore/permanent 404
  （文案分别为「备忘录不存在」「已删除备忘录不存在」）。
- 计划任务列表：`GET /api/plan-tasks`，响应 `{ tasks: PlanTask[] }`，逐字段对应
  `src/modules/models.ts` 的 `PlanTask`。**只返回当前登录用户本人**（与角色/团队无关）；
  服务端已按 `status`（active < planned < done < cancelled）→ `priority`（high < medium < normal）
  → `updatedAt` 倒序排好，前端不需要再排。每个键恒存在（无值多为 `""`），
  `phase` 空为 `"计划任务"`、`category` 空为 `"客户开发"`、`status` 空为 `"planned"`、`priority` 空为 `"normal"`。
  写端点已接（契约 6e.1，响应里的 `task` 同 `PlanTask` 形状）：`POST /api/plan-tasks`
  （`title` 必填，`phase/category/priority/status/dueAt/target/description/customerId/leadId/dealId`
  全可选，缺省值由后端补）；`PATCH /api/plan-tasks/{id}`（全可选，传了才改）；
  `POST /api/plan-tasks/{id}/complete|cancel|reschedule`（body 分别 `{result}`、`{reason}`、
  `{dueAt, reason?}`，均为必填字段）与 `DELETE /api/plan-tasks/{id}`（`{ok, id}`）。
  创建/编辑时引用校验失败一律 400（线索不能与客户/商机同挂、引用不存在或无权、公池客户要先领取）；
  终态冲突 409（已取消不能完成、已完成不能取消/改期）；非本人一律 404「计划任务不存在」。
- 计划模板列表：`GET /api/plan-templates`，响应 `{ templates: PlanTemplate[] }`，逐字段对应
  `src/modules/models.ts` 的 `PlanTemplate`（库列改名：`section_name → section`、`output_text → output`）。
  **只返回当前登录用户本人**；服务端已按 `sortOrder` 升序、同序内 `updatedAt` 倒序排好。
  每个键恒存在：`section` 空为 `"knowledge"`、`phase` 空为 `"计划任务"`、`category` 空为 `"客户开发"`、
  `priority` 空为 `"normal"`，其余字符串与 `updatedAt` 无值为 `""`，`sortOrder` 恒为数字。
  写端点已接（契约 6f.1，响应里的 `template` 同 `PlanTemplate` 形状）：
  `POST /api/plan-templates`（`title` 必填，`section ∈ knowledge/persona/execution` 缺省 knowledge，
  `sortOrder` 缺省 0）；`PATCH /api/plan-templates/{id}`（传了才改）；
  `DELETE /api/plan-templates/{id}`（`{ok, id}`）。非本人一律 404「模板不存在」。
- 同行池 / 竞争对手 / 案例：三个只读列表，均需登录。
  `GET /api/peers?scope=mine|shared` 响应 `{ peers, scope, mineCount, sharedCount, sharedByMeCount }`；
  `scope` 缺省 `mine`，非法值回 400。`shared` 是全公司共享池（不按团队过滤）。
  `GET /api/competitors` 响应 `{ competitors }`，`GET /api/case-studies` 响应 `{ caseStudies }`。
  可见性由服务端按 `canSeeOwner` 决定（普通成员只看本人，admin/manager 看同团队，平台身份为空）。
  序列化：`relations` 恒为数组；`poolStatus` 只认 `"shared"`，其余 `"private"`；
  `sharedBy`/`shareReason`/`sharedFromTeamId`/`adoptedFromPeerId`/`sharedAt` 恒为字符串（无值为 `""`）；
  其余可空列（`country`/`industry`/`contact`…、竞争对手与案例除 `company`/`title` 外的字符串列）无值为 `null`；
  时间有值为 ISO 字符串、无值为 `null`。库列改名：`result_text → result`、`reusable_points → reusablePoints`。
  案例写端点已接（契约 6g.2，响应里的 `caseStudy` 同 `CaseStudy` 形状）：
  `POST /api/case-studies`（`title` 必填，`status ∈ draft/published` 缺省 draft，其余文本列
  缺省 null）与 `PATCH /api/case-studies/{id}/publish`（幂等，`updatedAt` 恒刷新）。
  不可见或不存在一律 404「成功案例不存在」。
  同行写端点已接（契约 6g.3，响应里的 `peer` 同 `Peer` 形状）：
  `POST /api/peers`（`company` 必填 max200，`relations` 枚举互补/竞争/互相推荐非法 400，
  `source` 缺省「手动新增」）、`POST /api/peers/import`（1..500 行，
  `skipDuplicates` 缺省 true 跳过重复行，false 时撞重整体 409）、
  `POST /api/peers/{id}/share` 与 `share-bulk`（推送不改归属；推他人需主管权限，
  已共享 409；share-bulk 用 `ids` 或 `all=true`，逐条进 `skipped`）、
  `POST /api/peers/{id}/adopt`（收录共享池行，落新行 `adoptedFromPeerId`）、
  `PATCH /api/peers/{id}` 与 `DELETE /api/peers/{id}`（仅归属人，他人 403）。
  团队内「公司名+国家」重复回 `409 code=PEER_DUPLICATE`。
  竞品写端点已接：`POST /api/competitors`（`company` 必填，`threatLevel ∈
  high/medium/low` 缺省 medium）与 `PATCH /api/competitors/{id}/threat`；
  不可见一律 404「竞争公司不存在」。
- 单证三端点已接真实数据（后端表沿用迁移前的 Node 库，只读）：
  `GET /api/trade-documents`（可选 `?orderId=`）响应 `{ documents: TradeDocument[] }`，可见性按
  `canSeeOwner`；不带 `orderId` 取按 `updatedAt` 倒序的最近 9 条、带 `orderId` 取该订单最近 100 条。
  序列化混合口径：`brandMarkText`/`sellerContact`/`sellerPhone`/`sellerEmail`/`sellerWebsite`/
  `sellerTaxNo` 空为 `""`，`language`/`templateStyle`/`status` 空为 `"EN"`/`"rose"`/`"draft"`；
  `issueDate`/`buyer`/`sellerAddress`/`currency`/`bankInfo`/`approvedAt`/`updatedAt` 等无值为 `null`；
  `derivedFrom*`/`import*`/`letterheadId`/`stampId`/`signatureId`/`templateData`/`*.Snapshot`/
  `orderId` 无值时缺键；`audits`/`sendRecords`/`items` 恒为数组。库列改名：`doc_type → type`、
  `doc_number → number`。
  `GET /api/document-defaults` 响应 `{ profile: DocumentDefaultProfile, canManage }`；`profile`
  每个键恒存在（空值多为 `""`），默认 `currency="USD"`、`incoterm="DAP"`、
  `paymentTerm="T/T 100% in advance"`、`shippingMethod="Sea freight"`；无档案时用公司档案 +
  默认抬头拼出。`GET /api/document-assets` 响应 `{ letterheads, stamps, signatures, canManage }`，
  只含本团队，`canManage`（`system.settings.manage`）才返回停用素材；排序默认优先、`updatedAt` 倒序。
  三端点的 `canManage` 都来自 `system.settings.manage` 权限。
- 问题列表已接真实数据：`GET /api/problems` 响应 `{ problems: ProblemItem[] }`，逐字段对应
  `src/modules/models.ts` 的 `ProblemItem`；可见性由服务端按 `canSeeOwner` 决定（普通成员只看本人，
  admin/manager 看同团队，平台身份为空）。服务端已排好序（未解决在前、同组内按 `createdAt` 倒序），
  前端不需要再排。序列化：`category`/`severity`/`status`/`relatedCustomer`/`rootCause`/`solution`/
  `nextAction` 无值为 `null`；`dueAt` 是字符串（可为自然语言）；`createdAt` 无值为 `null`；
  `resolvedAt` **恒为字符串**（未解决为 `""`）。库列改名：`related_customer → relatedCustomer`、
  `root_cause → rootCause`、`next_action → nextAction`、`due_at → dueAt`。
  写端点已接（契约 6g.1，响应里的 `problem` 同 `ProblemItem` 形状）：`POST /api/problems`
  （`title` 必填，`category` 缺省「其它」，`severity ∈ high/medium/low` 缺省 medium，
  `status ∈ open/solving/resolved` 缺省 open）；`PATCH /api/problems/{id}`（全可选但**至少改一个
  字段**，空 body 400「至少需要修改一个字段」）；`PATCH /api/problems/{id}/status`（body
  `{status}` 必填）；`DELETE /api/problems/{id}`（`{ok, id}`）。状态离开 resolved 时
  `resolvedAt` 会被清空。不可见或不存在一律 404。
- 产品列表已接真实数据：`GET /api/tools/products` 响应 `{ products: Product[], categories: string[] }`，
  对应 `src/modules/models.ts` 的 `Product`。可见性由服务端按 `canSeeOwner` 决定，服务端已按
  `updatedAt` 倒序排好。序列化：字符串列空值 `""`；`unit`/`currency` 缺省 `pcs`/`USD`；`price`
  恒数字；`netWeight`/`packWeight`/`packLength`/`packWidth`/`packHeight`/`unitsPerCarton` 未填时**键缺失**
  （不是 0，前端读出来是 `undefined`）；`hasBattery` 恒 bool；`tags` 恒数组；`updatedAt` 为 ISO。
  `categories` 已去重排序，前端可直接用作下拉选项。
- 发货单列表已接真实数据：`GET /api/tools/shipments` 响应 `{ shipments: Shipment[] }`，对应
  `src/modules/models.ts` 的 `Shipment`。**可见性由服务端按角色决定，不是 `canSeeOwner`**：管理/经理看
  本团队全部、普通销售只看本人，前端不需要自己过滤。服务端已按 `updatedAt` 倒序。序列化：字符串列
  空值 `""`；`status` 缺省 `draft`、`statusSource` 缺省 `local`；`lastSyncedAt` 空串时**键缺失**
  （前端读出来是 `undefined`）；`trackingEvents`/`items` 恒为数组；`updatedAt` 为 ISO。
- 仪表盘摘要已接真实数据：`GET /api/dashboard/summary` 响应逐字段对应 `src/modules/models.ts`
  的 `DashboardSummary`（`scope`/`scopeLabels`/`updatedAt`/`periods{today,week,month}`/`briefing`/
  `metrics`/`schedule`/`quality`/`leadFunnel`/`pipelineHealth`/`todoInsights`/`priorityTasks`），
  所有数组恒为数组、不会缺键。**可见性由服务端算好**：客户/商机/线索/提醒/企微按归属、待办仅本人、
  知识库按发布状态、考试按可访问范围，前端不需要再过滤。`scope`/`scopeLabels`/`briefing.riskLabel`
  当前恒为本人口径（服务端尚未解析 IAM 数据范围），直接展示即可，不要据此隐藏入口。
- 导入导出任务列表已接真实数据：`GET /api/import-export/jobs` 响应 `{ jobs: ImportExportJob[] }`，
  空表为 `[]`（不是 `null`），可直接 `.map`。`rows` 恒为数字（库中 `NULL` 记 0），`createdAt` 是库中的
  字符串原样返回（可能是「刚刚」这类文案，不要当 ISO 解析），`operatorId` 不返回——服务端已按可见性
  过滤，前端拿到的就是本人可见的任务。
- 企微消息列表已接真实数据：`GET /api/wecom/messages` 响应 `{ messages: WecomMessage[] }`，空表为 `[]`
  （不是 `null`）。每行只有 `id`/`summary`/`status` 三个字符串字段（恒存在、无缺键，可空列兜底 `""`）；
  可见性由服务端按 `canSeeOwner` 决定（sales 只看本人、admin/manager 看同团队、super_admin 全量、
  平台身份空），服务端不保证顺序，前端不要依赖排序。
- 知识库素材列表已接真实数据：`GET /api/knowledge/assets` 响应 `{ assets: KnowledgeAsset[] }`，空表为 `[]`
  （不是 `null`），可直接 `.map`。每项对应 `src/modules/models.ts` 的 `KnowledgeAsset`，另带
  `linkedOrders`（恒为数组，元素 `{id,orderNo,companyOrderNo,status,kind}`）与 `linkedOrderCount`（恒为数字）。
  **可见性与关联订单都由服务端算好**：素材按归属团队 + 发布状态过滤，`linkedOrders` 已剔除当前用户看不到的订单，
  前端直接渲染「关联 N 单」即可。`teamId` 空值为 `"all"`；`sourceType`/`fileType` 缺省
  `legacy`/`other`；`category`/`status`/`version` 可为 `null`；`lastAccessedAt`/`createdAt`/`updatedAt`
  无值时**键缺失**（按可选字段处理），有值为 ISO 字符串。
- 网站商机列表已接真实数据：`GET /api/tools/website-opportunities` 响应
  `{ opportunities: WebsiteOpportunity[] }`，空表为 `[]`，可直接 `.map`。每项对应
  `src/modules/models.ts` 的 `WebsiteOpportunity`；可见性由服务端按归属算好，前端不再二次过滤。
  八个 JSON 大块（`sourceEvidence`/`extractedContacts`/`contactEnrichmentAttempts`/
  `invalidContactChannels`/`websiteProbeAttempts`/`websiteDiscoveryAttempts`/
  `identityBootstrapAttempts`）恒为数组；`verificationReport`/`searchReport`/`scorecard` 可为 `null` 或缺失，
  `searchReport` 服务端总是派生、可直接渲染。`researchRunning` 当前恒 `false`。
  `emailEligibility` 为发信灯三态 `{ready,state,label,code,message,recipient}`，服务端算好，前端只渲染徽标。
  其余默认值：`parseMode` 缺省 `rule`、`outreachState` 缺省 `uncontacted`、计数缺省 `0`。
- 首屏 `refreshAll`（`modules/dashboard.ts`）用 `Promise.all` 一次拉约 30 个 GET：
  `dashboard/summary`、`customers`（含 `?scope=public`）、`leads`（含 `?trash=true`）、`todos`、
  `deals`、`reminders`、`import-export/jobs`、`trade-documents`、`document-defaults`、
  `document-assets`、`wecom/messages`、`knowledge/assets`、`exams`、`tools/ocr/jobs/current`、
  `tools/website-opportunities`、`prospect-list/assignees`、`tools/ai-config`、`problems`、
  `memos`（含 `?trash=true`）、`plan-tasks`、`plan-templates`、`competitors`、`peers`、
  `case-studies`、`commission/products`、`commission/sales-records`、`commission/calculations`。
  任一端点失败都会让首屏整体失败——所以后端必须让它们全部返回 200 与合法空结构。
  这批 GET 已在后端全部接真实查询，返回的是真实数据而不是空壳。
- `tools/ai-config` 已接真实查询（只读）：返回 `{config: AiModelConfig|null, configs: AiModelConfig[]}`，
  只含当前用户本人的配置，`configs` 空时 `[]`、`config` 无可用时为 `null`。`apiKey` 是打码值
  （`****` + 后 4 位，空为 `""`），用 `hasApiKey` 判断是否已配置；提交表单时若 `apiKey` 含 `****`
  或无新值且 `hasApiKey` 为真，视为沿用旧 key。字段全集与 `modules/models.ts` 的 `AiModelConfig`
  一致（含 `ownerId`/`teamId`/`updatedAt`），服务端不打 `omitempty`。
- `tools/ocr/jobs/current` 已接真实查询（只读）：返回 `{job: OcrJob|null}`，无记录 `job=null`
  （服务端不会新建任务，GET 不写库）。`job.fields` 恒为 9 个固定键
  （company/contact/title/email/whatsapp/wechat/phone/country/city），缺值都是 `""`；
  `status` 空为 `waiting`、`confidence` 空为 `0`、`createdAt` 无值为 `""`。服务端没有名片图片存储，
  `hasImage` 恒 `false`、`imageUrl` 恒 `""`——不要据此渲染图片。
- 提成三端点已接真实数据：`commission/products` 返回 `{products, rules, canManage, canSelectOwner, owners}`；
  `commission/sales-records` 与 `commission/calculations` 支持 `?month=YYYY-MM&ownerId=`，返回
  `owners` / `canSelectOwner` / `selectedOwnerId`（缺省或全团队时为 `"all"`），计算单另带
  `historyCalculations`（`isCurrent=false` 的旧版本）与 `items`；审核人可跨人查看本团队，其余人只见本人。
- `GET /api/reminders` 已接真实数据：返回 `{ reminders: Reminder[] }`。可见性由服务端按 `canSeeOwner`
  决定（sales 只看本人、admin/manager 看同团队、super_admin 全量、平台身份空）。序列化是混合口径：
  `channel` 恒为 `"站内"`、`timeUnit` 恒有值（空/非法回 `"day"`）、`priority` 空回 `"normal"`、计数恒为数字、
  `enabled`/`generateTodo` 恒为布尔；而 `ruleType`/`targetStage`/`days`/`targetOwnerId`/`lastRunBy`/`lastRunAt`/
  `lastError` **可能缺键**（空值被省略），前端读取需按可选字段处理。库列改名：`rule_text → rule`、
  `due_at → dueAt`、`days_count → days`、`target_customer_ids_json → targetCustomerIds`。
  提醒写端点已接（契约 6h.1）：`POST /api/reminders`（`title`/`rule` 缺省按 `ruleType` 推导，
  `ruleType` 缺省 `quote_no_reply`、`timeUnit` 缺省 `day`、`priority` 缺省 `medium`，非法值 400；
  `targetOwnerId` 只能指派给自己，他人 → 400「提醒规则目标负责人无效」；**响应顶层即 `Reminder` 对象**）；
  `PATCH /api/reminders/{id}`（全可选）；`GET /api/reminders/{id}/preview`（需 `reminder.manage`，
  响应 `{matchedCount, creatableCount, skippedCount, preview:[≤5条]}`，不落库）；
  `POST /api/reminders/{id}/run`（需 `reminder.manage`；停用 400「提醒规则已停用」；响应
  `{reminder, createdCount, matchedCount, skippedCount, failedCount, todos:[...]}`，统计恒回写、
  `status` 恒回 `enabled`）；`POST /api/reminders/{id}/toggle`（404「提醒不存在」）。
  不可见/不存在（toggle 外）404「提醒规则不存在」。
- 订单域端点已接真实查询与真实写入（契约 6i.2，读 `order.read`、写 `order.manage`、
  回退与已发货取消需 `order.status.override`，403「该操作需要主管权限（订单状态回退/强推）」）：
  `GET /api/orders/summary`（`{byStatus, amounts, total}`）、`GET /api/orders`（`{orders, summary}`）、
  `GET /api/orders/{id}`（`{order, events, files}`，不可见 404「订单不存在或无权查看」）、
  `POST /api/orders` 与 `PATCH /api/orders/{id}`（响应 `{order}`；非 pre-shipment 改明细
  409「已发货及之后的订单只能修改单号与备注」，明细有发货记录 409「已有发货记录，
  不能修改明细数量」）、`POST /api/orders/{id}/status`（`{order, event}`；shipped 手工
  400「「已发货」由发货单回写…」、completed 缺 CI/PL 422「完成前需补齐 CI / PL，或填写豁免原因」、
  回退缺 reason 400「状态回退必须填写原因」、已发货取消缺 `secondConfirm` 409、
  回退清后续时间戳）、`POST /api/orders/{id}/notes`（`{event}`）、
  `POST|PATCH|DELETE /api/orders/{id}/files[/{fileId}]`（`{file}`/`{ok:true}`；素材
  404「文件不存在」、重复 409「该文件已关联到本订单」、file 引擎路径 503「文件存储未就绪」）、
  `POST /api/orders/{id}/recalc`（`{changed}`）、`POST /api/orders/backfill`
  （`{dryRun, total, created, skipped, preview?}`，dryRun 缺省 true）。
  状态机 `pending → confirmed → in_production → ready_to_ship → shipped → delivered → completed`；
  单号 `GJ-SO-YYMM-NNNN`，id 前缀 `ord_/oi_/oe_/ordf_`。可见性按 `canSeeOwner`。
- `GET /api/prospect-list/assignees` 已接真实数据：返回 `{ assignees: ProspectAssignee[] }`，
  每行只有 `id`/`name`/`role`/`teamId` 四个字符串字段（camelCase，恒存在）。只含本团队在职账号；
  当前身份无 `lead.assign` 权限时返回 `{ assignees: [] }`（200），前端据此隐藏分配入口。
- 成员与组织（IAM 管理端点，已接真实读写；前端「访问控制」页依赖）。这是**唯一**前缀带
  版本段的域：`/api/v1/...`，仅 `admin`/`super_admin` 可访问（其余 403
  「权限管理仅管理员和超级管理员可访问」）。读端点：`GET /api/v1/members?tenantId=` →
  `{data: Member[], metrics}`（Member 含 `membershipId`/`roleCode`/`organizationUnitName`/
  `secondaryOrganizationUnitIds`/`temporaryGrants` 等，`organizationUnitName` 未挂组织为
  「未分配组织」）、`GET /api/v1/organization-units?tenantId=` → `{data: OrgUnit[]}`
  （含 `memberCount`）。写端点统一成功响应 `{ok, data, auditId, authorizationRevision, requestId}`：
  `POST /api/v1/members`（`name/email/password(min8)/roleId` 必填；邮箱重复 409
  「邮箱已被使用」）、`PATCH /api/v1/members/{id}`（`status` ∈ active/suspended、
  `organizationUnitId`）、`DELETE /api/v1/members/{id}`（body `confirmName` 必须与成员姓名一致，
  否则 400；有业务引用时转 `identity-retained` 而非物理删除）、
  `POST /api/v1/organization-units`（层级最多 8 层）、`PATCH /api/v1/organization-units/{id}`
  （停用被占用 409）、`PUT /api/v1/members/{id}/organization-memberships`
  （`organizationUnitId` + `secondaryOrganizationUnitIds` 最多 20 个）。
  写方法同样支持 `Idempotency-Key` 幂等重放。
- 角色与权限（IAM 管理端点，已接真实读写；门禁/响应包装与上一条一致）。`GET /api/v1/roles` →
  `{data: Role[], permissions}`（Role 含 `isProtected`/`versionNo`/`memberCount`/
  `permissionCount`/`moduleCount`；permissions 元素含 `grants: {roleId: 最高范围|"none"}` 与
  `protectedScopes`）。写端点：`POST /api/v1/roles`、`PATCH /api/v1/roles/{id}`
  （status ∈ draft/active）、`POST /api/v1/roles/{id}/clone`（404「源角色不存在」）、
  `POST /api/v1/roles/{id}/disable`（保护角色 400、有成员 409）、
  `PUT /api/v1/roles/{id}/permissions`（bindings ≤200，`permissionCode`+`scopeMode`
  ∈ self/org_unit/org_subtree/tenant/public_pool；无效 400「权限范围无效：{code}」；
  保护角色缺基线 400 含「不能取消或缩小」）、`PUT /api/v1/members/{id}/role-assignments`
  （`roleIds` 1–20 全量替换；空 400「至少保留一个角色」）。
- 临时授权与审计（IAM 管理端点，已接真实读写；门禁/响应包装同上）。写端点：
  `POST /api/v1/members/{id}/temporary-grants`（`permissionCode`/`scopeMode`/`validUntil`
  未来且 ≤90 天/`reason` 必填/`ticketNo?`；无效 400「临时授权参数无效，截止时间必须在未来
  90 天内」）、`DELETE /api/v1/member-temporary-grants/{id}`（404「临时授权不存在」）。
  读端点：`GET /api/v1/access-audit-events?limit=&targetType=` → `{tenantId, events[]}`
  （event 含 `actorIdentityId`/`actionCode`/`impactSummary`/`resultStatus` 等）；
  `POST /api/v1/access/evaluate-preview` → `{data: {allowed, permissionCode, requestedScope,
  matchedScopes, tenantId, reason}}`，预览与真实求值同一函数。
- 审批流（已接真实读写，18 条端点前缀 `/api/v1`）。`approval-workflows` 组：
  `GET/POST /api/v1/approval-workflows`、`GET/PATCH /api/v1/approval-workflows/{id}`、
  `POST .../{id}/validate`（`{valid, issues, workflow}`）、`POST .../{id}/publish`、
  `POST /api/v1/approval-workflows/resolve`（`{matched, workflow}`）。`approval-instances` 组：
  `GET/POST /api/v1/approval-instances`、`GET /api/v1/approval-instances/{id}`（可见性：
  我发起的或我是审批人，否则 404）、`POST .../{id}/withdraw`（终态 400「当前审批不可撤回」）、
  `POST .../{id}/remind`（终态 409「审批已结束，无需催办」）。`approval-tasks` 组：
  `GET /api/v1/approval-tasks`（只看 assignee=我）、`POST /api/v1/approval-tasks/{id}/approve`
  与 `/reject`（回 `{instance, tasks, actions}`；任务状态已变化 409「审批任务状态已变化，
  请刷新后重试」）、`/transfer`、`/add-approver`、`/comment`（回 `{ok}`）。
  无有效成员身份 403「当前账号没有有效公司成员身份」。
- IAM 快照：`GET /api/iam/capabilities` 永远 200，三态 loader 生成——
  `source` ∈ `platform`（平台运维/super_admin，全 tenant 范围）/`iam`（有有效 membership，
  角色绑定+临时授权聚合）/`legacy_compatibility`（无 membership，按 legacy 角色展开）。
  形状 `{schemaVersion: "iam-foundation-v1", tenantId, membershipId, revision, source,
  permissions: {code: scope[]}, roleNames[], generatedAt}`；相关表缺失自动降级，不 5xx。
- 账号目录：`GET /api/accounts` 返回 `{ accounts: user[] }`；当前账号资料是 `GET /api/profile`
  返回 `{ user }`（比 `me` 多账号状态字段）。
- 未实现端点（访问对应页面才会调用，不属于首屏）：`/api/accounts/*` 写操作、
  `/api/profile/*`（改密 / 主题 / 邮箱绑定）、
  `/api/platform/v1/*`（平台运营台）。后端当前对这些返回 404，页面按自身错误提示兜底；
  它们属于后续逐模块补齐的范围。

## 开发代理

`vite.config.ts` 把 `/api`、`/uploads` 默认代理到本仓库后端 `127.0.0.1:8080`
（`task server:dev`，改端口时同步改这里）。
要连别的后端请显式给 `VITE_API_TARGET`。`/whatsapp-plugin/*` 是既有系统的插件代理
（`3100` / `5193`），本仓库暂无对应服务，留着不影响其它代理。

## 测试

本端在 `Taskfile.yml` 里暴露的任务：`install` / `dev` / `build` / `lint` / `clean`。
根目录的全局命令按任务名派发到这里；没定义的任务会被跳过（`fmt` / `test` 本端没有）。
单端入口是 `task web:<任务>`，参数 `--` 之后原样透传（本端任务多数不读参数）。

- `pnpm run test`（或 `pnpm test`，如 scripts 定义）：先跑 `src/self-test.ts`，再跑
  `src/integrations/integration-api-test.ts`。
  后者依赖既有后端契约，后端接齐前会失败——所以统一入口（`task test`）刻意**不含**
  本端的 test 任务；单元用例单独跑 `pnpm test:unit`（vitest）。
- `pnpm run typecheck` 是 `tsc -b`，与 `build` 的第一步相同，也是 `task web:lint`。

## 约定

- 构建产物只有 `dist/`，由后端或网关静态托管；不要在 `src` 里写绝对路径的资源引用。
- 新增后端接口时同步改 `prototype-api.ts`（或对应 `modules/*.ts`）的类型，不要在各模块
  里各写一份 `fetch`。
- 版本号与产品名只从 `package.json` 读（`productName` / `version`），代码里 `import` 后由
  Vite 编译期内联为常量；版本号与仓库根 `VERSION.txt` 保持一致。
- `modules/` 下是平铺的 57 个文件，新增模块沿用同名文件 + `navigation.ts` 注册的既有做法。
