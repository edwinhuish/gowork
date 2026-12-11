# apps/server — 后端开发规范

本文件是**后端规范的唯一正本**，只管 `apps/server/` 下的改动。目标不是描述项目，
而是约束改动：照着做，改出来的代码和现有的看起来像一个人写的。

**本文件自包含**：只描述本目录的约定、结构与用法，不引用任何目录之外的文档——仓库根的说明、
公共契约、`apps/` 下其他子项目的规范都不在这里出现。需要跨项目的信息（对外接口形状、任务名）
下面直接给出，读这一份就能开工。

## 0. 独立工程约束

- **改代码必须同改本文件。** 本文件写的是「现在长什么样」，不是历史。改到接口形状、分层位置、
  配置项、任务名、目录结构时，在同一个提交里更新对应段落：先改代码再想起来补文档，通常就忘了，
  下一个人拿到的是一份错的规范。确实来不及，就在提交说明里写清欠下哪一段、为什么。
- 不 import 仓库根或 `apps/` 下其他子项目的代码，也不读它们的文件当配置；与外部只通过 HTTP 交互。
- 不依赖本目录之外的任何文件才能构建：`task install && task build` 单独跑必须成功。
  两处软读取，都「缺失即降级」：① `Taskfile.yml` 把仓库根的 `VERSION.txt` 当版本号缺省值
  读一次，读不到就退化为 `dev`（构建照常，只是产物自证 `dev`）；② dev / build / lint 的
  前置任务会跑仓库根的 `scripts/sync-sdk.mjs` 生成 `sdk-caps.d.ts`（apps/server 根目录，
  能力命名空间的类型增强段）（插件源码编辑器解析用，已 gitignore），脚本或能力目录
  dump 缺失只 warn 跳过，Go 编译照常。基础类型不依赖它：`tsconfig.json` 的 paths
  别名直接指向 SDK 正本 `internal/plugin/sdk/sdk.ts`（零生成时差）。
  新增类似读取必须遵守同一条：缺失即降级。
- 外部编排方（仓库根的统一入口）按**任务名**调用本目录的 `Taskfile.yml`，所以这些名字要保持：
  `install`（可带 `-- --ci`）/ `build` / `dev` / `test` / `lint` / `fmt` / `clean`。
  单端入口是 `task server:<任务>`（根 Taskfile 的 includes 直连本目录），全量入口
  （`scripts/task-entry.sh`）按 `--list-all` 读到的任务名派发，没定义就跳过本端。
- 根目录的调法把参数**原样**转进来：`task server:<任务> -- <参数...>`（根 Taskfile 的
  `includes` 直连本目录，参数零解析）、以及全局命令的 `task -d apps/server <任务> -- <参数...>`。
  其中可能有属于其他子项目的开关，因此本端的任务只挑自己认识的参数用，
  对不认识的参数**一律忽略、不报错**（`install` 只认 `--ci`，`dev` 认 `--db=*` / `--once` / `--down`，
  其余任务不读参数）。参数值本身写错（如 `--db=oracle`）仍然报错——那是本端自己的开关。
- 本端开发环境需要的容器由本端自己负责：编排文件是本目录的 `docker-compose.yml`
  （没有 profile，起哪几个服务由 dev 任务的 --db 决定），数据落盘在 `.docker-data/`。
  `dev -- --db=mysql` 与 `dev -- --db=pg` 都会在使用前拉起各自的容器（默认 SQLite 档不需要容器）。
  不要指望仓库根去启动容器。
- **演示库的初始结构与数据是本端的资产**：本目录的 `gowork.schema.sql`（233 张表）与
  `gowork.data.sql`（真实行数据）来自既有系统 `goodjob_crm_dev` 的真实导出，
  由 MySQL 容器 initdb 时按文件名顺序执行。它们是快照，不随既有系统演进自动更新；
  重新导出时保持同样的文件头（库名说明 + `SET NAMES utf8mb4;`），否则中文字段会按 latin1 双编码。
  不要往这两份文件里手写改动；连接既有库时保持 `auto_migrate: false`，本服务不建表。
- **本目录是可运行样板，不是最终业务形状。** 接真实业务时，凡是与既有系统的库结构、
  字段名、响应形状冲突的实现细节，以那套既有契约为准；不要为了「模板干净」去动既有数据
  或既有前端。框架层面的分层与约束要守，业务形状不迁就模板。

## 1. 对外接口约定

这一节是本服务对外的承诺，消费方照它对接，所以它是**兼容性约束**：改动等于破坏性变更。

消费方是既有 GoodJob 前端（`apps/web/src`），本轮**一行不改**。因此本服务的形状一律以
「前端实际读取的路径与字段」为准，不要求前端适配后端。

| 项 | 约定 |
|---|---|
| 前缀 | 业务接口直接挂在 `/api` 下（无版本段），如 `/api/auth/login`、`/api/customers` |
| 事件流 | `GET /api/events/stream`，SSE 长连接（`text/event-stream`），详见下文「SSE 事件流」 |
| 文件下载 | `POST /api/customs-documents/export`，xlsx 字节流（`application/vnd.openxmlformats-officedocument.spreadsheetml.sheet`），详见下文「报关资料导出」 |
| 文件中心 | `/api/files/...`，分块上传（会话 → 分片 → 合并）与 Range 断点续传下载，端点清单与协议详见下文「文件中心」 |
| 插件路由 | `/x/<plugin>/...`；`x` 是保留段，核心资源不得占用。宿主在同一前缀下统一裁决：public/ 静态、httpProxy 路由命中、其余路径整段交给插件的 dispatch（ctx 统一上下文模型，见本端 `docs/plugins.md` 第 10 节）。未启用 / 未安装 / 已隔离 / 降级一律 404 |
| 方法 | `GET` / `POST` / `PUT` / `PATCH` / `DELETE` |
| 鉴权 | 令牌来源：`Authorization: Bearer <token>` 优先，`gj_session` cookie 兜底；缺失或失效返回 401 |
| CSRF | 令牌来自 cookie 且方法非 `GET/HEAD/OPTIONS` 时，要求 `x-csrf-token` 头与 `gj_csrf` cookie 相等；失败返回 403，并重新下发 `gj_session` |
| 请求 ID | 中间件生成或透传，写响应头 `X-Request-ID` 与日志；**响应体里没有** |
| 字段命名 | json 一律 `camelCase`（与前端逐字段对应） |

**成功响应是裸 JSON**：接口形状直接作为顶层，没有 `code/message/data` 信封：

```json
{ "user": { "id": "u-1", "name": "张三", "role": "admin" } }
{ "customers": [], "mineCount": 0, "publicCount": 0 }
```

**客户列表已接真实查询**（不再是兼容层空数据）：`GET /api/customers?scope=mine|public|team`。
`scope` 缺省 `mine`，`mine` 与 `team` 语义相同；非法值回 `400 {"message":"客户范围参数无效"}`。
响应 `{customers:[...], mineCount, publicCount}`，两个计数恒为「我的 / 公池」口径、与 `scope` 无关。
可见性：平台运营身份得空列表；其余按 `internal/pkg/authz` 的 legacy 角色规则（客户域过滤在 `service/customer_scope.go`）
（`super_admin` 全可见，`admin`/`manager` 同团队，其余本人）。入口在 `handler/customer.go`
→ `service/customer.go`，派生字段由 `service/customer_pipeline.go` 组装、`dto/customer.go`
显式映射（**不要**直接序列化 `CustomerView`，原因见该文件头）。

**客户写端点也已接真实查询**（契约 5b 节），四条共用同一套可见性规则：

| 端点 | 语义 | 关键失败 |
|---|---|---|
| `POST /api/customers` | 创建。zod 缺省值逐字段补齐（country→未知、contact→待维护、stage→询盘、health→72、source→手动新增、grade→C、nextReminder→明天 10:00 等）；`companyFullName`/`billingName` 互推；`won` 补 `wonAt`；whatsapp 校验 `^\+[1-9]\d{6,14}$`（自定义 binding 标签 `whatsapp_phone`，注册在 `handler/handler.go`） | `409 code=CUSTOMER_DUPLICATE`（团队口径查重：公司名+国家 trim/压空白/忽略大小写） |
| `PATCH /api/customers/{id}` | 全字段可选更新（指针区分未传）；互推与 won/open 痕迹同创建；**不查重** | 404「客户不存在」/ 公池 409「公池客户为只读…」 |
| `POST /api/customers/bulk-delete` | ids 去重；删命中且**非公池**且 authz.CanSeeOwner 的客户；级联删跟进/建议/商机/商机事件；本人待办按客户名清理 related/title；回 `{deleted, customers}`（customers = 删除后「我的」列表） | 一条都删不到 → 404「未找到可删除的客户」 |
| `POST /api/customers/{id}/activities` | 新增跟进（type 六选一，content trim 后非空 max2000）；`nextReminder` 非空时同步客户列；回 `{activity, customer}` | 404/409 同 PATCH |

写端点的固定形状（事务包装）见本文第 3 节「写端点怎么写」；查重、缺省值、可见性实现在
`service/customer.go`，写方法在 `repository/customer.go`（Update 用 `Save` 整行覆盖，
不能用 `Updates`——零值检查会吞掉「改回空串」）。ID 生成：客户 `c_<UnixMilli>`、
跟进 `ca_<UnixMilli>_<随机6位>`。

**供应商端点已接真实查询**（契约 5c 节）。**口径与客户的关键差异：供应商是团队共享资产，
全部读写只按 teamId 过滤，不做 ownerId / authz.CanSeeOwner / 公池那套**（ownerId 只是录入人）。
四条：`GET /api/suppliers`（团队全量，`ORDER BY updated_at DESC`）、
`POST /api/suppliers`、`PATCH /api/suppliers/{id}`、`POST /api/suppliers/bulk-delete`。
要点：编码清洗 trim→大写→剔非法字符（自定义 binding 标签 `supplier_code`，注册在
`handler/handler.go`）→截 40；空串 =「没填」，新建自动生成 `SUP-0001` 顺延（只认
`^SUP-\d{1,9}$` 参与顺延，人工码不参与），编辑保留原编码绝不覆盖为空；团队内唯一。
查重 key 是「company trim 后**整段删除空白** + country trim」+ 忽略大小写——**与客户域
「压平成单空格」的归一化不同**，两个函数不共用（`supplierDuplicateKey` vs `entityDuplicateKey`）。
grade/status 非法值清洗（→C / →active）而不是拒绝；`leadTimeDays` 0–3650；
全名留空回落简称。失败：查重 `409 code=SUPPLIER_DUPLICATE`、撞码
`409 code=SUPPLIER_CODE_DUPLICATE`（团队口径，别团队同码不算占用）、不存在
404「供应商不存在或无权访问」（只按团队过滤，无 409 公池分支）、批量删除一条都删不到
404「未找到可删除的供应商」。批量删除回 `{deleted: string[], suppliers}`——`deleted` 是
**被删 id 数组**，与客户域的完整对象数组不同。Node 删除后清文件引用的级联本服务暂缺
（无文件引用体系，引入时补）。入口 `handler/supplier.go` → `service/supplier.go` →
`repository/supplier.go`，`dto/supplier.go` 显式映射。

**线索列表也已接真实查询**：`GET /api/leads`（回收站 `?trash=true`，只认字符串 `"true"`）。
响应 `{leads:[...]}`，`Lead` 无派生字段、字段与 Node `Lead` 一一对应；空串按 Node 读库兜底
（`intent→"中"`、`stage→"新线索"`、`status→"new"`、`sourceType→"outbound"`、`sourceChannel→"manual"`）。
可见性复用 `authz.CanSeeOwner`（`internal/pkg/authz`；客户域过滤在 `service/customer_scope.go`），平台身份得空列表。
入口 `handler/lead.go` → `service/lead.go` → `repository/lead.go`，`dto/lead.go` 显式映射。

**线索写端点已接**（创建 / PATCH / 回收站 / 恢复 / 永久删除 / 跟进，共 6 条；批次 2
指派 / 触达 / 转化另见下节）：
- `POST /api/leads`：团队口径「公司名 + 国家」查重（复用客户域 `entityDuplicateKey`，压平
  空白成单空格 + 小写；回收站里的线索也算重复）→ `409 code=LEAD_DUPLICATE`「线索已存在：
  「X」（国家）已在线索列表中，不能重复添加」；来源事件幂等回放：同操作人 + 同渠道 +
  同外部 ID 命中 → 返回原线索且 `duplicate=true`，不再新建。`sourceType`/`intent` 枚举非法
  → 400（与 Node zod parse 一致，不静默回退）。落库三张：线索 + `lead_source_events`
  （外部 ID 留空时用线索 ID 兜底）+ `lead_activities`（system 留痕）。
- `PATCH /api/leads/{id}`：部分更新，未提交字段保留原值；`status`/`intent`/`sourceType`
  提交了非法值 → 400；阶段变更留一条 `stage` 活动；`lastActivityAt` 固定「刚刚」。
- `DELETE /api/leads/{id}`：移入回收站（已在回收站 → 400）；打 `statusBeforeDelete`
  暂存、`deletedAt`、`deletedReason`（缺省「暂时无效或不适合继续跟进」）、`deletedBy`、
  `purgeAt`（30 天），status → invalid，留 system 活动。
- `POST /api/leads/{id}/restore`：恢复（不在回收站 → 400），status 回暂存值（无暂存回 following）。
- `DELETE /api/leads/{id}/permanent`：只允许删回收站里的；**已转客户（`convertedCustomerId`
  非空）→ 400「必须保留来源追溯」**；级联删来源事件与活动，回 `{ok, id, sourceEventsDeleted}`。
- `POST /api/leads/{id}/activities`：type 缺省 `note`（非法值也回 note）、content 必填、
  `nextFollowAt` 有值时同步线索、status 为 new 时推进 following。
  可见性一律 `authz.CanSeeOwner`，不可见或不存在 → 404「线索不存在或无权访问」。
  写端点全部包事务（单表也包）。

**线索写端点批次 2 已接**（指派 / 社交触达 / 转化 / send-email，共 8 条）：
- `GET /api/leads/assignable-members`：需 `lead.assign` 权限（与客户域指派同口径：
  admin/manager 或 IAM 快照），否则 403「没有指派线索的权限」。返回同团队在职、
  排除自己与 `super_admin` 的员工 `{id,name,role,avatar}`（avatar 空值补空串）。
- `GET /api/leads/assignments`：同权限（403 文案「没有查看线索指派的权限」）。只取
  `assigned_by` 非空的线索，按「tenantWide（全局指派权限）或 assignedBy==me 或
  ownerId==me」裁剪，`assignedAt` 倒序（无值回退创建时间）；姓名查不到回「已删除账号」，
  `assignmentFrom` 为空时 `fromOwnerName` 是空串（不是兜底文案）。
- `POST /api/leads/{id}/assign`：权限 = 全局指派 或 线索在本人名下 或 本人指派出去；
  垃圾箱 400「垃圾箱中的线索不能指派」；接收人必须同团队在职且非 `super_admin`，否则
  400「接收人不存在、已停用或不在本团队」。目标与当前负责人相同 → `changed=false`、
  message「线索已在 X 名下」不写库；否则回「已指派给 X」并落 system 活动
  「线索负责人由 <原负责人|未分配> 指派给 X」（有备注追加「；备注：…」）。
- `POST /api/leads/bulk-assign`：ids 1..200 去重（Node 用 Set）；逐条按单条口径处理，
  不可见/不可指派/接收人无效 → 进 `skipped`，reason 一律「线索不存在或无权访问」
  （**bulk 的接收人查询不过滤团队/在职**，对齐 Node）。message
  「已指派 N 条[,M 条未处理][给 X]」。
- `POST /api/leads/{id}/social-touch`：channel 枚举 `call/wechat/whatsapp/linkedin` → 400；
  活动 `type` 存渠道英文值，content「<电话|微信|WhatsApp|LinkedIn>触达：<message>」；
  status new→following；`nextFollowAt` 有值才同步线索与活动两处；`lastActivityAt`「刚刚」。
- `GET /api/leads/{id}/conversion-preview`：候选 = 非 `IsPublicCustomer` 且
  `authz.CanSeeOwner`；匹配（`documentContact` 小写比对）：公司归一相等 +80「公司名称一致」、
  含线索邮箱 +100「联系邮箱一致」、否则含 `@邮箱域名` +50「邮箱域名一致」；score>0 才入选、
  降序；`activeDealCount` = 未归档且 stage∉{丢单,成交} 的商机数。归一化
  `leadNormalizeMatchText`（小写去空白/标点/符号）与查重口径不同，不共用。
- `POST /api/leads/{id}/convert`：三分支——已转（status=converted）回放原客户/原商机 +
  `duplicate=true`（客户可 null、deal 缺省省键）；来源渠道 `prospect_conversion` →
  409「智能获客线索必须通过候选客户转客户接口确认入库」；`customerMode=existing` 按 id
  查客户（跨团队/不可见 → 404 同触达文案）。`createDeal=true` 在客户名下建商机：
  title 缺省「<公司> 采购需求」、stage 询盘、currency USD、amountType estimate、
  amount 缺省 `estimatedAmount || quantity*unitPrice`、owner/team 取客户、
  nextAction 缺省「确认产品、数量与报价要求」、nextActionAt 取 `nextFollowAt` 日期部分
  （非日期回 now+24h）、写 created 事件「由线索 <公司> 确认入客户并创建商机」。
  线索收尾 status=converted、stage=已转化、记转化指针、`nextFollowAt` 清空、system 活动
  「确认并入库：关联客户 <公司>[，创建商机 <标题>]」。**本服务不做 Node 的 create
  新客户分支**（Node 也没有——两端都只支持 existing）。
- `POST /api/leads/{id}/send-email`（契约 6x 节）：顺序固定**资格校验 → 幂等 →
  风控 → SMTP 派发 → 留痕**。资格：删除态随 404「线索不存在、已删除或无权访问」；
  非归属 403 `PROSPECT_OUTREACH_NOT_OWNED`；status=invalid 409
  `PROSPECT_OUTREACH_DO_NOT_CONTACT`；managed（有 `prospect_conversion` 来源事件）
  查 website_opportunities 血缘候选（无候选/归属不一致 409
  `PROSPECT_OUTREACH_NOT_RESOLVED`、suppressed 409 `PROSPECT_OUTREACH_NOT_ACTIVE`），
  historical 要求 to 与 `lead.email` 归一一致（空 400 `PROSPECT_OUTREACH_RECIPIENT_MISSING`、
  不一致 400 `PROSPECT_OUTREACH_CHANNEL_MISMATCH`；通过后 to 统一取归一化已存邮箱）。
  幂等：requestId 必填（缺 400 `OUTBOUND_EMAIL_REQUEST_ID_REQUIRED`），
  payloadHash=SHA-256(entity/entity/to/subject/body)，hash 不符 409
  `OUTBOUND_EMAIL_IDEMPOTENCY_CONFLICT`、pending/uncertain 409
  `OUTBOUND_EMAIL_DISPATCH_UNCERTAIN`、sent → 重放 `replayed:true` 不发信不写新留痕；
  pending 台账先独立落库再派发，SMTP 失败推 uncertain（dispatchError 截 1000）后抛错。
  风控三条（outbound_email_logs 上内存过滤）：单日 50 封、同域 10 分钟 5 封、
  7 天 ≥20 样本退信率 ≥10%，文案以「发信保护：」开头按 400。留痕：outbound_email_logs
  （`oel_`）、prospect_touchpoints（requestId 带 `send:` 前缀，先查重放，
  prospectCandidateId 恒空串）、email 跟进「邮件发送：<主题>」（仅非重放，
  nextFollowAt 随活动落库）、线索 lastActivityAt=「刚刚」+ status new→following +
  nextFollowAt 有值才覆盖。请求 `mailboxId` 指定 D5 邮件账号（Go 差异：Node 读
  users 表 per-user SMTP 配置），SMTP 派发走 MailService.Send 接口（分层约定：
  lead service 不碰 SMTP 细节）。响应
  `{sent{id,status,simulated,messageId,replayed,from,senderName,to,company,subject,sentAt}, activity, lead, user}`。
  实现入口 `service/lead.go` 的 SendEmail / findLineageCandidate / checkSendGuards、
  `repository/outbound_email.go`、`model/outbound_email.go`、`server/lead_send_email_test.go`。

**商机列表也已接真实查询**：`GET /api/deals` → `{deals:[...], events:[...]}`。`deals` 按团队取、
`authz.CanSeeOwner` 过滤、**不排序**（对齐 Node 的 `SELECT *`）；`events` 只含可见商机的事件、按 `createdAt` 倒序、
补 `operatorName`（查不到回退「未知操作人」）。派生兜底与 Node 读库一致：`currency→"USD"`、
`nextAction→"安排下一步跟进"`、`amountType` 空时按阶段推导（成交/已报价·样品·谈判/其它）、
`stageChangedAt` 空→服务端当前时间、`items` 由 `items_json` 解析并过滤空 `product`。
入口 `handler/deal.go` → `service/deal.go` → `repository/deal.go`，`dto/deal.go` 显式映射；`Deal`/`DealEvent`
模型在 `model/customer_activity.go`（客户派生复用同一 `Deal`）。

**商机创建与编辑已接真实写入**：`POST /api/deals` 与 `PATCH /api/deals/:id`。
创建：body 必填 `customerId/title/product(min1 max200)/nextAction/nextActionAt`，可选 `items(1..50)`、
`amount`、`currency(^[A-Z]{3}$ 缺省 USD)`、`expectedCloseAt(缺省 "")`、`packagingPlanId(max80)`、
`recommendationId`（批次⑥前透传忽略）；items 缺省时由 `product/quantity/unitPrice` 构成单条。
派生口径：product=`dealProductSummary(items)`（去重前 2 名 join「、」，超 2 加「 等 N 项」，slice200）、
quantity=Σitems、unitPrice=单条时取该条单价否则 0、amount 有 items 用 Σq*p 否则 body.amount 否则 q*p
（round2）、stage=询盘、amountType=estimate、**ownerId/teamId 取所选客户**、stageChangedAt=now；
建事件 `type=created`、`创建商机并关联客户 <customer.company>`、toStage=询盘；响应 `{deal, recommendation}`。
客户可写校验走 `findWritableCustomer`（404/409 文案见复用工具清单）。
编辑：404「商机不存在」（查不到或 authz.CanSeeOwner 不过）→ 400「已归档商机不能编辑」→ 客户可写校验（新旧客户都查）→
全量更新（`packagingPlanId` 仅明确传了才改，undefined=保持原值；ownerId/teamId 跟新客户）；变更快照
customerId/amount/currency/nextAction/nextActionAt，有变化才建 `type=updated` 事件（三段文案 join「；」）；
响应 `{deal}`。写路径包事务；入口 `handler/deal.go` → `service/deal.go`（写方法）→ `repository/deal.go`。

**商机阶段流转与丢单已接真实写入**：`PATCH /api/deals/:id/stage` 与 `POST /api/deals/:id/lost`。
stage：校验顺序 404→客户可写→400 已归档→目标为丢单 400→distance==0 400「请选择不同的目标阶段」→
distance>1 且（无 override 权限或缺 transitionReason）400「默认只能相邻推进…」→ 回退且缺 reason 400 →
index≥2 缺 expectedCloseAt 400 → 成交缺 wonReason 400「确认成交必须填写客户确认依据」。
距离口径：活跃序 `询盘,已联系,已报价,样品,谈判,成交`，**样品→成交隔一档（先过谈判）**；
override：IAM 快照 scope 含 `org_subtree|tenant` → 有；无快照 → admin/manager 有；其余无。
更新：stage/stageChangedAt/nextAction(+At)、expectedCloseAt 仅非空覆盖、index≥2 → amountType=quoted、
成交 → amountType=won/closedAt=now/wonReason；**成交副作用（反馈回写/自动订单）拆批次 F，本提交完成客户
lifecycle=won/wonAt/wonByDealId 同步**。响应 `{deal, customer}`——不论是否成交都带完整派生视图 customer。
事件 type 按阶段映射 quote/sample/negotiation/won/stage，content=result+变更原因+成交依据。
lost：404 → 400 已归档 → 400 已成交；**已丢单可重复丢单**；不校验客户可写。更新 stage=丢单/
stageChangedAt/closedAt/lostReasonCategory/lostReason/revisitAt（空→不动）、nextAction 按 revisitAt 二选一、
nextActionAt=revisitAt；事件 `type=lost`、`content=分类：原因[；计划 X 复访]`；响应 `{deal}`。

**商机进展与胜率已接真实实现**：`POST /api/deals/:id/events` 与 `GET /api/deals/:id/win-probability`（契约 6b.4）。
events：type oneof follow_up/quote/sample/negotiation/payment，content 1..2000，nextAction/nextActionAt 必填；
404→客户可写→400 已归档「已归档商机不能记录新进展」；同步 deal.nextAction/nextActionAt；
payment 类型事件 content 加后缀「（销售记录，未经财务核销）」；事件 fromStage=toStage=当前阶段；响应 `{deal, event}`。
win-probability：只读五因子加权（阶段×0.35、客户历史成交率×0.20、近7天跟进×20 封顶×0.20、
金额比已成交均价的档位分×0.10、阶段停留 100-5×天数×0.15），总分夹 [1,99]；
响应 `{winProbability, factors[5], advice, isClosed}`（isClosed=成交/丢单）。

**商机归档/恢复/复制/关闭列表已接真实实现**（契约 6b.5）：`POST /api/deals/:id/archive`
（只有成交可归档，只改 archivedAt + archived 事件）、`POST /api/deals/:id/restore`
（400「该商机不在归档状态」；只清标记，阶段不动）、`POST /api/deals/:id/duplicate`
（归档 400；明细重发 id、标题「（副本）」截 200、阶段回询盘、终态字段清空）、
`GET /api/deals/closed`（成交+丢单分页：keyword 匹配标题/产品/客户公司/国家/丢单分类，
status/stage/month 过滤，closedAt||archivedAt 倒序，counts{won,lost,revisit,archived}
基于过滤后全集，pageSize 夹 5..50）。

**商机删除已接真实实现**（契约 6b.6）：`DELETE /api/deals/:id`——404 → 有关联单据
400（列前 3 份 type+编号）→ 同事务级联删除商机/事件流/挂商机待办；响应
`{ok, removed{events,todos,quoteHistory}}`（quoteHistory 恒 0，本库无对应表；events 计数恒 0）。

**商机包装方案与报关预生成已接真实实现**（契约 6b.7）：`PATCH /api/deals/:id/packaging-plan`
（空串解除；planId 非空恒 503「包装方案库不可用」，本库无方案库；值变化才记 updated 事件）、
`POST /api/deals/:id/generate-customs`（只读；PI/CI 里 approved/exported 优先 + updatedAt 倒序
取第一份，无单据回退商机资料；customsDocument 为要素摘要，完整报关单据生成属单据域）。

**待办列表与写端点已接真实实现**（契约 6c / 6c.1）：`GET /api/todos` → `{todos:[...]}`。
待办是**个人数据**，可见性用 `canSeePersonalData`（`todo.ownerId == 当前用户 id`），
**不看角色、不看团队**——管理员也只看自己的；平台身份返回空列表（写端点 403）。
排序 `done ASC, created_at DESC`。`status` 空兜底 `"pending"`；`dueAt` 是字符串
（Node 列为 varchar，可为自然语言文本）；`impactAmount` 为 NULL、字符串外键空值、时间列无值时不出现该键。
`GET` 在同一请求内联跑过期归档（`shouldArchiveTodo`：dueAt 解析早于本地今天 → historyAt=now、
status="pending"、pinState=""；挂提醒未完成不归档），对齐 Node 同请求副作用。
写端点（契约 6c.1）：`POST /api/todos`（type/priority 枚举校验、sortOrder=min(0,...)-1 恒负递减、
triggerKey 幂等返回 `{todo, deduplicated}`）、`PATCH /api/todos/{id}`（全字段可选；已取消 409；
挂提醒的 done=true 必填 completionResult「请填写本次跟进处理结果」；dueAt 变更需 snoozeReason
「延期提醒请填写原因」；done 时 status 恒 pending）、`POST /api/todos/{id}/complete`、
`POST /api/todos/archive-due`（返回 `{archived:[整条]}`）、`POST /api/todos/{id}/restore`
（dueAt 回当前分钟「YYYY-MM-DD HH:mm」）、`POST /api/todos/reorder`（sortOrder=index+1；
manual 清置顶，top/bottom 给 targetId 打标）、`DELETE /api/todos/{id}`（挂提醒 400
「跟进提醒需完成或标记无需处理，不能直接删除」；物理删除返回 `{ok,id}`）。
入口 `handler/todo.go` → `service/todo.go` → `repository/todo.go`，`dto/todo.go` 显式映射，
`model/todo.go` 为读写模型。已知差异：Node 写路径后调 `synchronizeWhatsAppFollowup`
同步企微跟进，Go 无企微域，登记不实现。


**备忘列表也已接真实查询**：`GET /api/memos`（回收站 `?trash=true`，只认字符串 `"true"`）→ `{memos:[...]}`。
备忘同样是**个人数据**，可见性用 `canSeePersonalData`（只看本人，不看角色/团队），平台身份返回空列表。
排序 `pinned DESC, archived ASC, updated_at DESC`。与待办不同，备忘序列化**每个键恒存在**：
`content`/`category`/`tags`/`customerId`/`dealId` 空值为 `""`，`deletedAt`/`updatedAt` 无值为**空串**
（Node 侧 `row.deleted_at || ""`）。入口 `handler/memo.go` → `service/memo.go` → `repository/memo.go`，
`dto/memo.go` 显式映射，`model/memo.go` 为读模型。响应含 `ownerId`/`teamId`。

**备忘写端点已接真实写入**（5 条）：`POST /api/memos`、`PATCH /api/memos/{id}`（含置顶/归档）、
`DELETE /api/memos/{id}`（**软删除**进回收站，幂等）、`POST /api/memos/{id}/restore`、
`DELETE /api/memos/{id}/permanent`（实现 `service/memo_write.go`）。创建 `title` 必填、
`category` 缺省「客户备忘」，`id` 形如 `m_<UnixMilli>`；注入 customers/deals 做引用校验
（**无公池检查、无 leadId**，与计划任务不同）：引用失败一律 400（「关联商机不存在或无权访问」/
「关联客户与商机不一致」/「关联客户不存在或无权访问」），挂商机时 `customerId` 归一。
回收站口径：PATCH 回收站行 404「备忘录不存在」；restore/permanent 对未删除行
404「已删除备忘录不存在」（requireTrashed 反向约束，见 `ownMemo`/`ownMemoTrashed`/`ownMemoAny`）。

**计划任务列表也已接真实查询**：`GET /api/plan-tasks` → `{tasks:[...]}`。同样是**个人数据**，
可见性用 `canSeePersonalData`（只看本人），平台身份返回空列表。排序在 service 的 `sortPlanTasks`：
`status` 权重 `active < planned < done < cancelled` → `priority` 权重 `high < medium < normal` →
`updatedAt` 倒序（仓储只按 `updated_at DESC` 粗排）。序列化与备忘一样**每个键恒存在**：
`phase` 空→`"计划任务"`、`category` 空→`"客户开发"`、`priority` 空→`"normal"`、`status` 空→`"planned"`，
其余字符串列与 `completedAt`/`cancelledAt`/`rescheduledAt` 无值为 `""`；`dueAt` 是 varchar 原样透出。
入口 `handler/plan_task.go` → `service/plan_task.go` → `repository/plan_task.go`，`dto/plan_task.go` 显式映射。

**计划任务写端点已接真实写入**（9 条）：`POST /api/plan-tasks`、`PATCH /api/plan-tasks/{id}`、
`POST /api/plan-tasks/{id}/complete|cancel|reschedule`、`DELETE /api/plan-tasks/{id}`。
实现 `service/plan_task_write.go`，写端点用 txs 包事务并注入 leads/customers/deals 仓储做引用校验：
引用失败一律 **400**（线索与客户/商机互斥；引用须存在且 `authz.CanSeeOwner`；客户非公池；
挂商机时 `customerId` 归一为 `deal.customerId`，两轮校验）；创建只允许 `status ∈ planned/active`；
`dueAt` 格式 `YYYY-MM-DDTHH:mm`。终态冲突 **409**：cancelled 上 complete、done 上 cancel、
done/cancelled 上 reschedule。非本人/不存在一律 404「计划任务不存在」。`id` 形如 `pt_<UnixMilli>`。

**计划模板列表也已接真实查询**：`GET /api/plan-templates` → `{templates:[...]}`。同样是**个人数据**，
可见性用 `canSeePersonalData`（只看本人），平台身份返回空列表。排序 `sortOrder ASC`、同序内
`updatedAt` 倒序（仓储 `ORDER BY sort_order ASC, updated_at DESC`）。序列化**每个键恒存在**：
`section` 空→`"knowledge"`、`phase` 空→`"计划任务"`、`category` 空→`"客户开发"`、`priority` 空→`"normal"`，
其余字符串列与 `updatedAt` 无值为 `""`。注意库列到线上字段的改名：`section_name → section`、
`output_text → output`。入口 `handler/plan_template.go` → `service/plan_template.go` → `repository/plan_template.go`。

**计划模板写端点已接真实写入**：`POST /api/plan-templates`、`PATCH /api/plan-templates/{id}`、
`DELETE /api/plan-templates/{id}`（实现 `service/plan_template_write.go`）。创建时 `title` 必填、
`section ∈ knowledge/persona/execution` 缺省 knowledge、`phase/category` min1 缺省常量、
`priority` 同计划任务、`sortOrder` 缺省 0，`id` 形如 `ptpl_<UnixMilli>`；编辑传了才改、
`updatedAt` 恒刷新。非本人/不存在一律 404「模板不存在」。登记不实现：Node GET 时的
`ensurePlanTemplatesForUser` 种子逻辑（初始化数据，非契约行为）。

**提醒列表也已接真实查询**：`GET /api/reminders` → `{reminders:[...]}`。它是**业务数据**（不是个人数据），
可见性用 `authz.CanSeeOwner`：`sales` 只看本人、`admin`/`manager` 看同团队、`super_admin`（带 IAM）全量、
平台身份不可见；super_admin 走 `ListAll`，其余只取本团队（`ListByTeam`）。**不排序**，保持库返回顺序
（对齐 Node `SELECT * FROM reminders`）。序列化是**混合口径**（复刻 Node `||` 与 `|| undefined`）：
恒有键且空值为 `""` 的 `id/title/rule/dueAt/channel/status/ownerId/teamId/targetCustomerIds/lastSkipReasons`；
`channel` 恒 `"站内"`、`timeUnit` 空/非法回 `"day"`、`priority` 空回 `"normal"`、计数 NULL→0、`enabled`/`generateTodo`
NULL 视为启用（`status` 随之）；可省略（omitempty）的 `ruleType/targetStage/days/targetOwnerId/lastRunBy/lastRunAt/lastError`，
`targetOwnerId` 空落回 `ownerId`。库列改名：`rule_text → rule`、`due_at → dueAt`、`days_count → days`、
`target_customer_ids_json → targetCustomerIds`。入口 `handler/reminder.go` → `service/reminder.go` →
`repository/reminder.go`，模型 `model/reminder.go`、响应 `dto/reminder.go`。

**提醒写端点也已接真实写入**（契约 6h.1；实现 `service/reminder_write.go`）。5 条：
`POST /api/reminders`（title/rule 缺省按 ruleType 推导；targetOwnerId 只能指派给自己，他人 → 400
「提醒规则目标负责人无效」；创建时算一次 generatedCount）、`PATCH /api/reminders/{id}`（404
「提醒规则不存在」）、`GET /api/reminders/{id}/preview`（只算不落库，需 reminder.manage，响应
matchedCount/creatableCount/skippedCount + preview 前 5 条）、`POST /api/reminders/{id}/run`
（需 reminder.manage；停用 400「提醒规则已停用」；匹配→triggerKey 去重→建待办（id `t_rem_<ts36>_<rand6>`、
title「<规则名>：<公司>」、sortOrder 本人最小-1）→统计恒回写、status 恒回 enabled）、
`POST /api/reminders/{id}/toggle`（404「提醒不存在」，文案与其它端点不同）。匹配口径：商机类按
stageChangedAt/nextActionAt + days×timeUnit，客户类按最新活动，无活动客户视为立即逾期（:never: 键）；
跳过：active-todo / cooldown / generate-disabled。Node 定时调度器不移植，只有手工 run。
`ReminderWriteService` 组合读服务 + customers/deals/todos 仓储 + TxManager（bootstrap 注入）。

**订单域已接真实查询与真实写入**（契约 6i.2；实现 `service/order_write.go`、
`handler/order.go`、`repository/order.go`、`model/order.go`、`dto/order.go`）。读 3 条 +
写 9 条共 12 条（`order.read` 读 / `order.manage` 写 / 回退与已发货取消需
`order.status.override`，403「该操作需要主管权限（订单状态回退/强推）」）：
`GET /api/orders/summary`（`{byStatus, amounts, total}`）、`GET /api/orders`（`{orders, summary}`）、
`GET /api/orders/{id}`（`{order, events, files}`，不可见 404「订单不存在或无权查看」）、
`POST /api/orders`（明细求和金额、lineNo=(i+1)*10、缺省 pending/USD/manual，返回 `{order}`）、
`PATCH /api/orders/{id}`（返回 `{order}`；非 pre-shipment 改 items 409「已发货及之后的订单
只能修改单号与备注」，明细有发货记录 409「已有发货记录，不能修改明细数量」）、
`POST /api/orders/{id}/status`（返回 `{order, event}`）、`POST /api/orders/{id}/notes`
（返回 `{event}`）、`POST /api/orders/{id}/files`（返回 `{file}`；素材 404「文件不存在」、
重复 409「该文件已关联到本订单」、file 引擎路径 503「文件存储未就绪」）、
`PATCH|DELETE /api/orders/{id}/files/{fileId}`（关联不存在 404「文件关联不存在」）、
`POST /api/orders/{id}/recalc`（`{changed}`，无发货单幂等 false）、`POST /api/orders/backfill`
（dryRun 缺省 true，preview ≤50 行）。状态机
`pending → confirmed → in_production → ready_to_ship → shipped → delivered → completed`
（各段可转 cancelled）：同状态/终态 409、shipped 手工 400、confirmed 需 incoterm+付款+
明细+金额>0、in_production 仅 productionRequired、completed 缺 CI/PL 422（docsWaiver 需
reason）、回退需 reason 且 override（状态机错误先回、权限后查）、已发货取消需 secondConfirm
409 + override；回退清后续时间戳（cancelled 保留）；单号 `GJ-SO-YYMM-NNNN`，id 前缀
`ord_/oi_/oe_/ordf_`。模型四张表 `orders/order_items/order_events/order_files`，
服务依赖 customer/deal/shipment/trade-document/knowledge/user 仓储 + TxManager。

**同行池 / 竞争对手 / 案例也已接真实查询**（三个只读列表，可见性统一用 `authz.CanSeeOwner`）：
`GET /api/peers`（`?scope=mine|shared`，缺省 `mine`，非法值回 400）、`GET /api/competitors`、
`GET /api/case-studies`。平台身份三者皆空。`scope=shared` 是**全公司共享池，不按团队过滤**。
响应形状：`{peers, scope, mineCount, sharedCount, sharedByMeCount}`、`{competitors}`、`{caseStudies}`。
计数与列表同源：`mineCount` 是 `authz.CanSeeOwner` 可见数（不是 `ownerId===我`），`sharedByMeCount` 只数
可见且 `poolStatus="shared"` 且 `sharedBy===我` 的。排序：peers `updated_at DESC`；
competitors `threat_level='high'` 优先；case-studies `status='published'` 优先，后两者同组内 `updated_at DESC`。
序列化两类口径：`relations` 恒为数组（逗号拆分、丢空串）、`poolStatus` 只认 `"shared"` 其余 `"private"`、
共享四列与 `sharedAt` 恒为字符串（NULL → `""`）；其余可空列 Node 不兜底，用 `*string` 输出 `null`。
入口 `handler/{peer,competitor,case_study}.go` → `service/*.go` → `repository/*.go`。

**同行与竞品写端点已接真实写入**（契约 6g.3；实现 `service/peer_write.go`、
`service/competitor_write.go`）。竞品 2 条：`POST /api/competitors`（company 必填、
threatLevel ∈ high/medium/low 缺省 medium、id `cp_<UnixMilli>`）与
`PATCH /api/competitors/{id}/threat`；不可见 404「竞争公司不存在」。
同行 7 条：POST / import（1..500 行，skipDuplicates 缺省 true，false 时撞重整体 409）、
share / share-bulk（`ids` 或 `all=true`，逐条进 skipped）、adopt、PATCH、DELETE。
要点：查重复用 `entityDuplicateKey` → 409 code=PEER_DUPLICATE；relations 枚举
互补/竞争/互相推荐，去重落库；source 缺省「手动新增」（导入「批量导入」）；
推送不打归属、只打共享标记，自己名下人人可推、推他人需 `peer.pool.share`（403），
已共享 409，不可见 404「同行不存在或无权访问」；收录只认共享池行（404「共享池里
没有这条同行…」），落新行 `adoptedFromPeerId` 指源行；编辑/删除仅归属人本人（403）、
跨团队不可见 404；id `peer_<UnixMilli>_<随机6位>`。

**问题列表也已接真实查询**：`GET /api/problems` → `{problems:[...]}`。业务数据，可见性用 `authz.CanSeeOwner`
（平台身份、带 IAM 权限的身份不可见；admin/manager 看同团队；sales 只看本人）。排序
`status='resolved' ASC, created_at DESC`（未解决在前，同组内新→旧）。序列化为**混合口径**：
`category`/`severity`/`status`/`relatedCustomer`/`rootCause`/`solution`/`nextAction` 可空列 NULL 输出 `null`；
`dueAt`（VARCHAR，可为自然语言）与 `createdAt` 无值分别为 `""` / `null`；`resolvedAt` **恒为字符串**
（有值为 ISO、无值为 `""`）。库列改名：`related_customer → relatedCustomer`、`root_cause → rootCause`、
`next_action → nextAction`、`due_at → dueAt`。入口 `handler/problem.go` → `service/problem.go` →
`repository/problem.go`，模型 `model/problem.go`、响应 `dto/problem.go`。

**问题写端点已接真实写入**（4 条）：`POST /api/problems`、`PATCH /api/problems/{id}`、
`PATCH /api/problems/{id}/status`、`DELETE /api/problems/{id}`（实现 `service/problem_write.go`）。
创建时 `title` 必填、`category` 缺省「其它」、`severity ∈ high/medium/low` 缺省 medium、
`status ∈ open/solving/resolved` 缺省 open、创建即 resolved 记 `resolvedAt`，`id` 形如 `p_<UnixMilli>`；
编辑**至少改一个字段**（空 body 400「至少需要修改一个字段」），status 变更维护
`resolvedAt`（→resolved 保留已有否则记 now，离开清空）；专用 status 端点 404 文案是
「问题不存在」（其余「问题不存在或无权访问」）。可见性 `authz.CanSeeOwner`，不可见一律 404。

**案例写端点已接真实写入**（2 条）：`POST /api/case-studies`、`PATCH /api/case-studies/{id}/publish`
（实现 `service/case_study_write.go`）。创建 `title` 必填、`status ∈ draft/published` 缺省 draft、
其余文本列缺省 ""（响应 null），`id` 形如 `cs_<UnixMilli>`；发布幂等，`updatedAt` 恒刷新；
非本人或不存在一律 404「成功案例不存在」。

**产品列表也已接真实查询**：`GET /api/tools/products` → `{products:[...], categories:[...]}`。
产品按 `authz.CanSeeOwner` 过滤、`updated_at DESC`；字符串空值 `""`，`unit`/`currency` 缺省
`pcs`/`USD`，`price` 恒数字；`netWeight` 等重量/尺寸/装箱数为 `number|undefined`（未填**键缺失**，
用指针+`omitempty`）；`hasBattery` 恒 bool；`tags` 恒数组。`categories` = 团队配置
`team_system_settings.product_categories_json` ∪ 可见产品 `category`，`trim`+压缩空白后按小写去重、
字节序排序（近似 Node `localeCompare("zh-CN")`）。库列改名同 Node（`name_zh→nameZh` 等）。
入口 `handler/product.go` → `service/product.go` → `repository/product.go`，模型
`model/product.go`、`model/team_system_settings.go`、响应 `dto/product.go`。

**发货单列表也已接真实查询**：`GET /api/tools/shipments` → `{shipments:[...]}`。**可见性不同于
`authz.CanSeeOwner`**：平台身份不可见；`super_admin`/`admin`/`manager` 看本团队全部，其余角色（含 sales）
只看 `ownerId` 为自己；`updatedAt` 倒序。序列化：字符串空值 `""`；`status` 缺省 `draft`、
`statusSource` 缺省 `local`；`lastSyncedAt` 空串时**键缺失**（指针+`omitempty`）；`trackingEvents`/`items`
恒为数组（JSON 解析，空/非法回 `[]`）。入口 `handler/shipment.go` → `service/shipment.go` →
`repository/shipment.go`，模型 `model/shipment.go`、响应 `dto/shipment.go`。

**提成三个查询端点也已接真实查询**：`GET /api/commission/products`、
`GET /api/commission/sales-records?month=&ownerId=`、`GET /api/commission/calculations?month=&ownerId=`。
审核人（`commission.manage` 且作用域含 `org_subtree` / `tenant`；legacy 对应 `role=manager|admin`）
可跨人查看本团队并选归属人，其余人只看本人；非审核人传他人 `ownerId`、审核人传团队外 `ownerId` 回
`403`（`message` 分别为「无权查看该人员的提成数据」「无权查看该人员的提成计算单」）。
`month` 缺省当月，`ownerId` 缺省 / `"all"` 为全团队（`selectedOwnerId` 回显 `"all"`）。
产品可见 `team_id=本团队|"all"`；计算单 `is_current=0` 落 `historyCalculations`，`items` 只取当前版本。
空列表为 `[]`；可空列按 Node `|| 默认值` 兜底。入口 `handler/commission.go` → `service/commission.go`
→ `repository/commission.go`，模型 `model/commission.go`、响应 `dto/commission.go`。

**公海负责人下拉也已接真实查询**：`GET /api/prospect-list/assignees` → `{assignees:[...]}`。
权限 `hasIamPermission(user,"lead.assign")`（legacy 仅 `admin`/`manager`；`sales` 与无 IAM 权限的
`super_admin` 都不具备），无权限回 `{assignees:[]}`（200，不报错）。只取本团队
（`team_id=当前用户 team_id`）且 `status="active"` 的账号，不排序。每行只透出 `id`/`name`/`role`/`teamId`。
入口 `handler/prospect_assignee.go` → `service/prospect_assignee.go` → `repository/user.go`
（`ListActiveByTeam`），响应 `dto/prospect_assignee.go`。

**单证三个查询端点也已接真实查询**（表沿用迁移前的 Node 库，只读、不建表）：
`GET /api/trade-documents`（可选 `?orderId=`）→ `{documents:[...]}`；取团队全集 → `authz.CanSeeOwner`
过滤 → 可选 `orderId` 精确过滤 → `updatedAt` 倒序 → 截断（无 `orderId` 9 条、有 `orderId` 100 条）。
平台身份得空列表。序列化是**混合口径**（复刻 Node `||` 与 `|| undefined`）：`brandMarkText`/`sellerContact`/
`sellerPhone`/`sellerEmail`/`sellerWebsite`/`sellerTaxNo` 空为 `""`，`language`/`templateStyle`/`status`
空为 `"EN"`/`"rose"`/`"draft"`，`customerId`/`dealId` 空为 `""`；`issueDate`/`buyer`/`buyerAddress`/
`buyerContact`/`seller`/`sellerAddress`/`currency`/`incoterm`/`paymentTerm`/`shippingMethod`/
`portLoading`/`portDischarge`/`validityDate`/`bankInfo`/`notes`/`approvedAt`/`updatedAt` 无值为 `null`；
`derivedFrom*`/`import*`/`letterheadId`/`stampId`/`signatureId`/`approvalNote`/`approvedBy`/
`letterheadSnapshot`/`stampSnapshot`/`signatureSnapshot`/`templateData`/`orderId` 无值时缺键；
`audits`/`sendRecords`/`items` 由 `*_json` 解析、恒为数组。库列改名：`doc_type → type`、`doc_number → number`。
`GET /api/document-defaults` → `{profile, canManage}`；有 `document_default_profiles` 记录整份返回，
否则用 `company_profiles` + 启用的默认/首个抬头拼出（抬头优先、公司档案兜底）；`profile` 每个键恒存在。
`GET /api/document-assets` → `{letterheads, stamps, signatures, canManage}`；只取本团队，`canManage`
（`system.settings.manage`）才含停用素材，排序默认优先 → `updatedAt` 倒序；`match*Json`/`placement` 类
JSON 列解析后输出对象/数组，摆放参数非法整体回落默认。三端点的 `canManage` 都来自 `system.settings.manage`。
入口 `handler/trade_document.go` → `service/trade_document.go`（列表）+ `service/document_asset.go`（默认抬头与素材）
→ `repository/trade_document.go`，模型 `model/trade_document.go`、`model/document_default.go`、
`model/document_asset.go`，响应 `dto/trade_document.go`。

**考试列表也已接真实查询**：`GET /api/exams` → `{exams, report, canManage, candidates}`，四段恒存在
（`exams`/`candidates` 空为 `[]`，`report` 是对象）。语义复刻 Node `examWithRuntimeStats` / `examReport`：
一次性取回团队相关表，在内存里逐条判定 `canAccessExam`（团队 → `training.manage` → 已发布 →
指派给自己 / 无指派时按 `training.read` 或 `target_role`，空 `target_role` 按 `"sales"` 兜底）。
`passRate` 有提交按通过率、否则主管取 `pass_rate`；`questionCount` 快照优先、回落到 `question_count`；
`attemptsUsed`/`bestScore` 优先取本人指派，否则按已提交作答；`report.averageScore` 是**原始分**
`Math.round(sum/total)`（不是百分比，Go 用 `roundScore`），`passRate`/`ratio` 才用 `roundPercent`。
题目集合在带身份请求时按 `team_id 为空 / "all" / 本团队` 过滤，平台或无身份分支不过滤。
空值兜底：`durationMinutes→20`、`passScore→80`、`targetRole→"sales"`、`maxAttempts→1`、`teamId→"all"`
（`withDefaultInt`/`withDefaultString` 复刻 Node `||`，NULL 与 0/空串都回落）。入口 `handler/exam.go`
→ `service/exam.go` → `repository/exam.go`，模型 `model/exam.go`（6 张只读表）、响应 `dto/exam.go`。

`user` 由鉴权链路装配成 `dto.UserResponse`（`publicUser` + IAM 三字段）；其余端点各自返回
自己的对象。

**失败响应只有一种形状** `{message, code?}`：`message` 给人看、可直接展示；`code` 是可省略的
字符串机器码。没有 `data`、没有数字码、没有 `request_id`。

| code | HTTP | 语义 |
|---|---|---|
| `TEAM_EXPIRED` | 401 | 团队 / 账号已过有效期 |
| `INVALID_CREDENTIALS` | 401 | 邮箱或密码错误 / 账号停用 |
| `CUSTOMER_DUPLICATE` | 409 | 团队内「公司名+国家」重复（客户创建查重） |
| `SUPPLIER_DUPLICATE` | 409 | 团队内「公司名+国家」重复（供应商创建查重） |
| `SUPPLIER_CODE_DUPLICATE` | 409 | 团队内供应商编码已被占用 |
| `LEAD_DUPLICATE` | 409 | 团队内「公司名+国家」重复（线索创建查重） |

除上述外不新增机器码：其余失败单凭 HTTP 状态码 + `message` 区分。HTTP 状态码语义：| HTTP | 语义 |
|---|---|
| 200 | 成功 |
| 400 | 参数错误 / 业务校验不通过 |
| 401 | 未登录 / 凭据错 / 账号过期 |
| 403 | 无权限 / CSRF 失败 |
| 404 | 资源不存在（含已软删除） |
| 413 | 请求体过大（中间件直接拒绝） |
| 429 | 登录过于频繁（同一邮箱连续失败超过阈值后锁定） |
| 500 | 内部错误（非业务错误统一折叠为「服务器内部错误」，真实原因只进日志） |
| 504 | 请求处理超时（ctx 截止时间到） |

**兜底响应不套 JSON**：未注册路径回 `404`、路径存在但方法不对回 `405`（带 `Allow`），
两者都是 `text/plain`——它们不是业务接口，客户端按「方法写错了」处理即可。

登录成功（`POST /api/auth/login`）返回 `{token, csrfToken, user}`，并下发两枚 cookie
（前端只读 `user`，多出的字段会被忽略）：

| cookie | HttpOnly | 用途 |
|---|---|---|
| `gj_session` | 是 | 会话令牌（JWT），浏览器自动携带，JS 读不到 |
| `gj_csrf` | 否 | 前端读出来放进 `x-csrf-token` 头 |

两枚都是 `Path=/`、`SameSite=Strict`、`Max-Age=8h`，`Secure` 由部署环境决定（生产 true）。

账号字段：入参 `{"email","password"}`（无用户名，`email` 先 `trim + 小写`）。`id` 是字符串；
`role` 取 `super_admin`/`admin`/`manager`/`sales`，`status` 取 `active`/`disabled`；
`password_hash` 永不出现在任何响应里。

账号过期 / 凭据错都返回 401（不是 403）：账号过期带 `code=TEAM_EXPIRED`，凭据错 / 停用带
`code=INVALID_CREDENTIALS`。

其余端点与空结构清单（前端首屏 `refreshAll` 必须全部 200）见契约正本的「兼容层」一节。
**阶段 A 已收口：首屏这批 GET 已全部接真实查询，兼容层 `handler/compat.go` 与
`dto/compat_empty.go` 已删除**（不再有 `compatGet`）。已接真实查询的端点（客户列表、线索列表、
商机列表、待办列表、备忘列表、计划任务列表、计划模板列表、提成三个查询端点、单证三个查询端点、
问题列表、产品列表、发货单列表、考试列表、仪表盘摘要、导入导出任务列表、企微消息列表、AI 配置、
OCR 当前任务、知识库素材、网站商机）逐个列在下面的段落里；新增只读端点按同一范式接线，
表为空时返回合法空结构（`{assets:[]}`、`{opportunities:[]}` 等）而不是 `null`。

**仪表盘摘要已接真实查询**：`GET /api/dashboard/summary`，响应形状与前端 `DashboardSummary`
逐字段对应（`scope`、`scopeLabels`、`updatedAt`、`periods{today,week,month}`、`briefing`、
`metrics`、`schedule`、`quality`、`leadFunnel`、`pipelineHealth`、`todoInsights`、`priorityTasks`），
字段一个都不能少。聚合口径移植自 Node `reports.ts`：客户/商机/线索/提醒/企微走 `authz.CanSeeOwner`，
待办只有本人（`ownerId === userId`），知识库按 `published` + 归属判定，考试统计复用
`ExamService.DashboardStats`；日期键统一 `Asia/Shanghai`。入口 `handler/dashboard.go`
→ `service/dashboard.go`，仓储用 `repository/knowledge_asset.go`、`repository/import_export.go`
与各域既有仓储，DTO 在 `dto/dashboard.go`。

**企微消息列表已接真实查询**：`GET /api/wecom/messages` → `{messages:[{id,summary,status}]}`，
空表为 `[]`。只透出这三个字段，`summary`/`status` 可空列兜底 `""`（无 `omitempty`）；不排序、
不分页。可见性走 `authz.CanSeeOwner`（sales 只看本人、admin/manager 看同团队、super_admin 全量、
平台身份空）。入口 `handler/wecom_message.go` → `service/wecom_message.go` →
`repository/wecom_message.go`，DTO 在 `dto/wecom_message.go`。

**知识库素材列表已接真实查询**：`GET /api/knowledge/assets` → `{assets:[...]}`，空为 `[]`。
素材按 `created_at DESC` 取全集后逐条判定 `canSeeKnowledgeAsset`：平台身份不可见；先解析归属团队
（`team_id` 非空且非 `"all"` 用它，否则反查归属人 `users.team_id`，查不到记 `"all"`），团队不符不可见；
团队相符时 `status="published"` 可见，否则走 `authz.CanSeeOwner(ownerId)`。每个素材附
`linkedOrders`（`order_files.asset_id=素材 id` → 取其 `orders` 行，再用 `authz.CanSeeOwner(order.ownerId,
order.teamId)` 过滤，元素 `{id,orderNo,companyOrderNo,status,kind}`）与 `linkedOrderCount`（只数可见订单）。
序列化：`teamId` 空输出 `"all"`（**库值兜底，不输出反查结果**）、`sourceType→"legacy"`、
`fileType→"other"`、字符串空值 `""`、`tags` 恒数组、`accessCount` NULL→0、`verified` 恒 bool、
三个时间为无值缺键；`category`/`status`/`version` 为 NULL 时输出 `null`。入口
`handler/knowledge_asset.go` → `service/knowledge_asset.go` → `repository/knowledge_asset.go`
（`ListAll`）+ `repository/order.go`，模型 `model/order.go`、DTO `dto/knowledge_asset.go`。
`canSeeKnowledgeAsset` 已提为 service 包内共享实现，仪表盘摘要复用同一判定（摘要侧不反查归属人团队，
`team_id` 空或 `"all"` 按当前登录人团队处理）。

**网站商机列表已接真实查询**：`GET /api/tools/website-opportunities` → `{opportunities:[...]}`，
空表为 `[]`。取 `website_opportunities` 全集按 `created_at DESC`，逐条 `authz.CanSeeOwner(ownerId, teamId)`
（平台身份不可见）。`ownerId`/`teamId` 不输出。八个 JSON 大块（`sourceEvidence`、
`extractedContacts`、`contactEnrichmentAttempts`、`invalidContactChannels`、`websiteProbeAttempts`、
`websiteDiscoveryAttempts`、`identityBootstrapAttempts`）原样透传库文本、空值 `[]`；
`verificationReport`/`searchReport`/`scorecard` 空值缺键。默认值：`parseMode→"rule"`、
`outreachState→"uncontacted"`、`coverageReasonCode`/`excludedReason`/`nextFollowAt`→`""`、
`openCount`/`clickCount`→`0`；`customerId`/`dealId`/`leadId`/`source`/`sourceLabel`/`confidence`
及 `shortlisted*`、`tenantProspectId`、`organizationId`、`coverage*`、`lastTouchpointChannel`、
`lastReplyClassification` 空值缺键。派生字段：`researchRunning` 恒 `false`；`searchReport` 总是存在
（库里无则按 Node `prospectSearchReport` 从证据块派生）；`emailEligibility` 为发信灯三态
`ready`/`missing_email`/`blocked`。四条降级（`researchRunning` 恒 false、不写
`expireContactEnrichmentAttempt`、不执行 `reloadProspectCandidates`、不重算 `scorecard`/`verificationReport`
且不做 `canonicalOrganizationId` 归一）写进契约 6r，勿在别处补齐。入口
`handler/website_opportunity.go` → `service/website_opportunity.go` → `repository/website_opportunity.go`，
模型 `model/website_opportunity.go`、DTO `dto/website_opportunity.go`。

**AI 配置已接真实查询（只读）**：`GET /api/tools/ai-config` →
`{config: AiModelConfig|null, configs:[AiModelConfig...]}`，空库 `config=null`、`configs=[]`。
只取 `owner_id = 当前用户` 的配置（**本人配置，不是 `authz.CanSeeOwner`**），排序
`enabled DESC, updated_at DESC`；`config` 取「第一条 enabled 且 apiKey 非空」，否则 `configs[0]`，
无配置则 `null`。`apiKey` 打码为 `****` + 后 4 位、空值 `""`，并给 `hasApiKey`；其余可空列按
Node `publicAiConfig` 兜底（`protocol` 空回 `openai-compatible`、`temperature` 空回 `0.1`、
`useLeadFinder/useWebsiteParse/useScoring/useEmailDraft` NULL→`true`、`useExam` NULL→`false`、
`lastTestStatus`/`webSearchStatus` 空回 `untested`、时间空回 `""`、`webSearchCitationCount` NULL→0）。
入口 `handler/ai_config.go` → `service/ai_config.go` → `repository/ai_model_config.go`，
模型 `model/ai_model_config.go`，DTO `dto/ai_config.go`。本服务只读：**不解密** `ai-v1.` 密文、
不回写加密，`apiKey` 按库中存储值打码末四位（契约已登记该差异）。

**OCR 当前任务已接真实查询（只读）**：`GET /api/tools/ocr/jobs/current` → `{job: OcrJob|null}`，
无记录 `job=null` 且**不写库**（Node 旧实现缺失时会新建落库，本服务不做）。按
`ocr_<userId>` → `ocr1` 顺序找本人任务（`owner_id` 为空时回退 `created_by`），命中即返回。
`fields` 恒为 9 个固定键（company/contact/title/email/whatsapp/wechat/phone/country/city），
缺键/非法 JSON 都落 `""`；`status` 空回 `waiting`、`confidence` NULL→0、时间空回 `""`；
`hasImage` 恒 `false`、`imageUrl` 恒 `""`（本服务无名片图片存储）。响应带 `Cache-Control: no-store`。
入口 `handler/ocr_job.go` → `service/ocr_job.go` → `repository/ocr_job.go`，
模型 `model/ocr_job.go`，DTO `dto/ocr_job.go`。

**导入导出任务列表已接真实查询**：`GET /api/import-export/jobs` → `{jobs:[...]}`，空表为 `[]`。先取全量账号按 `authz.CanSeeOwner` 得到可见操作人，再按 `operator_id` 过滤任务；库列 `rows_count → rows`，
`operator_id` 只用于可见性、不出现在响应里，`created_at` 是字符串原样返回（Node 写的是「刚刚」这类文案）。
入口同为 `handler/dashboard.go` → `service/import_export.go` → `repository/import_export.go`。

### 成员与组织（IAM 管理端点）

前端「访问控制」页依赖的 8 条端点已接真实读写，路径前缀 `/api/v1/`（全服务唯一带版本段的域）：

| 端点 | 说明 |
|---|---|
| `GET /api/v1/members` | `{data: Member[], metrics}`；Member 含 membershipId/roleCode/organizationUnitName/secondaryOrganizationUnitIds/temporaryGrants 等，角色取 member_role_assignments+roles，无绑定回退 legacy |
| `GET /api/v1/organization-units` | `{data: OrgUnit[]}`；memberCount 是有效组织关系去重成员数 |
| `POST /api/v1/members` | 创建成员；邮箱全局唯一 409、密码 min8 400 |
| `PATCH /api/v1/members/{id}` | 状态与主组织；同步 users.status 与 auth_version |
| `DELETE /api/v1/members/{id}` | confirmName 校验 400、删自己 400、平台运维/待审批/最后管理员 409；干净则级联物理删，有引用转 `identity-retained`（email 改写 removed.invalid） |
| `POST /api/v1/organization-units` | depth=父+1，超 8 层 400 |
| `PATCH /api/v1/organization-units/{id}` | 移动重写子树 path/depth；公司根禁停用/移动；有占用停用 409 |
| `PUT /api/v1/members/{id}/organization-memberships` | 主+次组织（次组织去重、max20） |

门禁：仅 `admin`/`super_admin`（其余 403「权限管理仅管理员和超级管理员可访问」）；
`tenantId` 恒取登录身份 teamId，传别的 404。写端点统一事务 + bumpRevision
（租户授权版本 +1、成员版本 +1、authorization_revisions）+ authorization_audit_events 审计事件，
成功回 `{ok, data, auditId, authorizationRevision, requestId}`。
实现：`handler/iam_mgmt.go` → `service/iam_mgmt.go` → `repository/iam_mgmt.go`，
模型在 `model/iam_mgmt.go`（10 张 IAM 表；organization_memberships 用 OnConflict upsert），
测试 `server/iam_mgmt_test.go`。与 Node 的登记差异：密码摘要 scrypt、权限门禁按角色简化、
id 32 位 hex。

### 角色与权限（IAM 管理端点）

7 条端点与成员组织同域同门禁（admin/super_admin、tenantId 口径、mutation 通用响应）：
`GET /api/v1/roles`（`{data, permissions}`，角色含 memberCount/permissionCount/moduleCount，
permissions 来自 `permissions` 表含 grants/protectedScopes）、
`POST /api/v1/roles`（code 缺省 slug+时间戳）、`PATCH /api/v1/roles/{id}`（draft|active，version_no+1）、
`POST /api/v1/roles/{id}/clone`（复制权限绑定，404「源角色不存在」）、
`POST /api/v1/roles/{id}/disable`（保护角色 400、有成员 409）、
`PUT /api/v1/roles/{id}/permissions`（全量替换 ≤200 条；保护角色按 admin/manager/sales 模板基线校验，
缺漏 400 文案含「不能取消或缩小」）、`PUT /api/v1/members/{id}/role-assignments`
（roleIds 1–20 全量替换，旧绑定置 revoked 后 upsert active）。
范围偏序在 `service/iam_mgmt.go`：`self < org_unit < org_subtree < tenant`，public_pool 只等自身；
scopeRank 用于 grants 取最高范围。权限目录（108 条，含中文显示名/模块/风险级/范围 JSON）
由 `service/iam_catalog.go` 的 `SeedIamPermissions` 在 AutoMigrate 后幂等播种，
基线校验的文案权限名取自该目录。登记差异：assertDelegableBindings 委托校验简化
（不做逐条快照求值的 403 分支）。测试 `server/iam_roles_test.go`。

### 临时授权与审计（IAM 管理端点）

4 条端点同域同门禁：`POST /api/v1/members/{id}/temporary-grants`（validUntil 未来且 ≤90 天、
reason 必填、scopeMode 须在目录 scopeModes 内）、`DELETE /api/v1/member-temporary-grants/{id}`
（仅 status=active 可撤销，404「临时授权不存在」）、`GET /api/v1/access-audit-events`
（limit 夹取 [1,200] 默认 50，403 文案「权限审计仅管理员和超级管理员可访问」）、
`POST /api/v1/access/evaluate-preview`。求值正本在 `service/iam_grants.go` 的
`ResolvePermissionScopes`（角色 active 分配→bindings 按 code 聚合 + 未过期临时授权增量），
**evaluate-preview 与真实求值共用同一函数**，后续鉴权下沉（C5）也以它为准。
登记差异：平台身份快照简化为 tenant 全范围；validUntil 额外接受无时区 ISO 串按 UTC 解释。
测试 `server/iam_grants_test.go`。

### 审批流（approval）

18 条端点前缀 `/api/v1`（契约 6v 节），分三组：`approval-workflows`（列表/详情/草稿 PATCH/
validate/publish/resolve）、`approval-instances`（列表/发起/详情/withdraw/remind）、
`approval-tasks`（我的任务/approve/reject/transfer/add-approver/comment）。可见性：实例
「我发起的或我是审批人」否则 404、任务只看 assignee=我、成员身份由 user_id 经
tenant_memberships 解析（缺失 403「当前账号没有有效公司成员身份」）。**状态机显式建模在
`service/approval.go`**：running→approved/rejected/withdrawn，终态不可流转；single/any
通过后取消同节点任务；approved 落 outbox 事件。图规范化/校验/条件求值在
`service/approval_graph.go`（issues 文案逐字对拍 Node）。模型 `model/approval.go`
（7 张表，nodes/edges 存版本 snapshot_json + approval_nodes 节点副本）。
登记差异：permission_holder 策略退化为全部 active 成员、id 24 位短 id、
乐观锁 version 显式传入且不匹配才冲突。测试 `server/approval_test.go`
（主链路/拒绝/撤回/转交/加签/评论/催办/越权/重复发起与发布）。

### IAM 快照三态（capabilities）

`GET /api/iam/capabilities` 由三态 loader 生成（`service/iam_snapshot.go` 门面 +
`repository/iam.go` 查询）：`platform`（platform_operators 有行或 super_admin，全 tenant
范围，表缺失用静态平台权限码兜底）、`iam`（有 active membership，复用
`ResolvePermissionScopes` 求值正本）、`legacy_compatibility`（无 membership，按
`legacyPermissionScope` 逐条展开）。快照形状 `{schemaVersion: "iam-foundation-v1", ...,
permissions: {code: scope[]}, revision: "<authz_revision>:<membership_auth_version>"}`。
**表缺失仍降级、绝不 5xx**：任一查询失败逐级回退（iam→legacy，super_admin→静态平台权限），
端点永远 200+快照；鉴权挂载「快照失败留空」路径已移除。登记偏差：无 membership 回 legacy
（Node 是 inactive 空 iam 快照）。测试 `server/iam_snapshot_test.go`（三分支 + DROP TABLE
降级 + 401）。

### 平台管理面（platform）

16 条端点前缀 `/api/platform/v1/*`（契约 6w 节），仅平台运营身份使用。门禁链固定在
`service/platform.go` 的 `requirePlatformPermission`：`platform_operators`（active）→
`platform_operator_role_assignments` → `platform_roles`（active）→ `platform_role_permissions`
含对应权限码，缺身份/缺码都是 403。端点组：overview（dashboard.read）、tenants
（metadata.read / create / suspend / restore / bootstrap-admin——建租户同事务撒三模板角色
company_admin/sales_manager/sales_rep，bootstrap-admin 返回明文 initialPassword）、operators、
support-requests（列表·申请·approve/reject·start-session）、support-sessions
（`resources/{resource}` 读租户数据前 50 条 + access_count+1、terminate）、health、audit。
响应键是复数集合名（`{tenants}`/`{requests}`/`{events}`），不是 `items`。

两条**从 Node 带过来的横切口径**（所有校验都照此写，别回退成 Go 惯例）：

1. **校验先于权限门禁**：请求体校验在 `requirePlatformPermission` 之前——body 不合法时
   未授权请求拿 400 而不是 403（Node 的 zod 在路由层先行）。
2. **长度按字符数**：中文「N 个字符以内」类校验用 rune 计数（`len([]rune(s))`），不能用
   `len(s)`——那按字节算，1 汉字 = 3 字节，中文校验会一刀切错（对齐 JS `.length`）。

seatLimit 钳 [1,10000]、planCode 截 40 字符、requestedMinutes 钳 [1,60] 是**钳制不报错**
（Node `Math.max/Math.min/slice` 语义）；reason/reviewNote 的长度越界才是 400。
ID 前缀沿用 IAM 惯例（`tenant_`/`tle_`/`sar_`/`ssn_`/`paudit_` + 24 位短 id）。
测试 `server/platform_test.go`（未授权矩阵/审批链路/钳制/自批拒绝/审计行）。

### 登录锁定、写端点幂等与兼容层

- **登录失败锁定**：同一邮箱连续失败达到 5 次后，下一次尝试返回 `429`，期间不再比对密码；
  登录成功清零。语义是「已记满 N 次之后的下一次拦截」，所以前 5 次如实返回 401，第 6 次才 429。
  清零失败（缓存删除报错）不把登录翻成 500——令牌已经签出——但会重试一次并打一条 warn。
- **写端点幂等重放**：所有需登录的写端点支持 `Idempotency-Key` 头。键按「用户 + 方法 +
  路径 + 客户端键」判重，TTL（`http.idempotency_ttl`，默认 24h，0 = 整个功能关闭）内重放
  回放首次响应且不执行；并发重放 409「相同幂等键的请求正在处理中，请稍后重试」，键超长 400。
  实现在 `internal/server/middleware/idempotency.go`，挂在 Auth 之后，缓存故障 fail-open。
  与端点业务幂等（待办 `triggerKey`）相互独立：头里的键语义永远是「同一次 HTTP 操作」。
- **首屏 `refreshAll` 必须全 200**：前端以无 `catch` 的 `Promise.all` 拉一批端点，任一失败
  整页断掉。兼容端点都需登录（未登录 401 让前端回登录页），登录后返回合法空结构。

**改了 `internal/dto` 的字段名，或上面这两个机器码，就是在改这份承诺**：同一个提交里更新本节，
并在提交信息里点名「对外接口变更」。

### 自描述文档

OpenAPI 文档由路由注册同一处生成，不手写 yaml、不提交静态产物：

| 项 | 说明 |
|---|---|
| 生成时机 | 注册路由时同步写入 spec。加一条路由就多一条文档，不存在「代码改了文档没改」 |
| 访问入口 | `GET /openapi.json`（文档本体）、`GET /docs`（可交互页面） |
| 暴露条件 | 仅 `http.mode != release` 且 `app.env != prod`。生产不注册这两个路由，对外接口集合与无文档时一致 |
| 字段约束 | dto 的 `binding` 标签同时驱动运行时校验与 schema（`min`/`max`/`oneof`/`email`） |
| 必填 | 由 json 标签的 `omitempty` 决定（序列化语义） |
| 失败响应 | 用 `errorResponses(400, 401, 404 ...)` 逐条声明，文案是纯描述、不带数字码 |

写请求结构体时有一条容易踩的：**`binding` 里没有 `required` 的字段，json 标签必须带 `omitempty`**。
不带的话文档会把它标成必填，而实际不传也能通过——文档比没有文档更容易误导人。
这类结构体只在请求方向使用，加 `omitempty` 不改变对外线格式。

## 2. 先确认改的是哪一层

| 你要做的事 | 落点 | 不要碰 |
|---|---|---|
| 加一个表 / 字段 / 索引 | `internal/model` | handler、dto |
| 加一条查询 | `internal/repository`（接口 + 实现） | service 里的 SQL |
| 加业务规则、状态流转、事务 | `internal/service` | repository 里的 if 判断 |
| 加接口参数、响应字段 | `internal/dto` | 直接改 model 的 json tag |
| 加路由 / 中间件 | `internal/server` | handler 里拼状态码 |
| 加连接、缓存、日志实现 | `internal/infra` | service 里 new 客户端 |
| 加插件宿主能力（加载、桥接、沙箱） | `internal/plugin` | 让插件直接拿 `*gorm.DB` 或 import `service` |

依赖方向只能从上往下：

```
handler ──> service ──> repository ──> model
              │             │
              └──> infra    └──> pkg（errs / response / dialect / role，叶子包）

router ──> plugin.Host（唯一接触点：挂 /x/ 路由）
plugin ──> manifest / registry / builder / engine / sdk / node / bridge / static / sandbox
   └──> infra（logger、cache）、pkg/errs；不认识 service / repository / model
```

`pkg` 里放的是**被多个层共用、又不属于任何一层**的纯判断与常量。角色就是这种：
`pkg/role` 定义 `SuperAdmin`/`Admin`/`Manager`/`Sales` 与 `SeesAllData`（前两个可见全部数据），
service 判数据范围、`ctxs.Principal.IsAdmin` 判能不能进管理端接口，两边用同一份定义。
取值与真实库 `users.role` 列一致（`super_admin`/`admin`/`manager`/`sales`），
别在两端各写一份字符串。别把它塞回 `model`——那会让 HTTP 层为了比较一个
字符串去 import ORM，换持久化实现时 `ctxs` 也得跟着改。

`SeesAllData` 只回答「能否看全部」，**不是「能否看同团队」**：`manager` 不在其中。
按业务口径要「同团队可见」的地方（例如客户列表的归属过滤，见 `internal/pkg/authz` 与 `service/customer_scope.go`）
自己判 `Admin`/`Manager`，别拿 `IsAdmin()` 顶替——那会让主管退化成只看本人。

反向 import 一定是设计错了：要么这段逻辑放错了层，要么该用 Option 注入。

## 3. 硬性约束

- `dto` 不 import `model`；互转写在 service 的 `toXxxItem` 里。
- `service` 不 import HTTP 框架（Fuego / `net/http`）；要当前用户，用 `ctxs.ActorFrom(ctx)`。
  （`service` 会 import `ctxs`，所以 `ctxs` 里不许出现 `*http.Request` 一类的类型，否则
  `net/http` 会顺着这条边进到 service 的依赖图里。）
- **`ctxs` 不 import `model`**：身份只带角色字符串，判断走 `pkg/role`。想图省事写
  `p.Role == model.RoleAdmin`，就等于把整个持久化层拖进传输层。
- **请求级数据只有一家**：`request_id`（仅进日志与响应头）与登录身份的 key、类型
  （`ctxs.Principal`）与读写都在 `internal/server/ctxs`。中间件只负责「算出来 + 放进去」，
  不定义 key、不提供读取函数。
  （`repository/tx.go` 的 `txKey` 是事务句柄，不出本包，不属于这一条。）
- 身份只存一份（`ctxs.WithActor`），读取一律 `ctxs.ActorFrom`。存两份的后果是同一个请求
  有两个身份来源，忘写一个就表现为「身份凭空消失」，只能运行时才发现。
  身份类型不在 `service` 里再定义一份：`ctxs` 也不能反过来 import `service`，会成环。
- **`pkg/response` 不读 context**：它只按给定值拼失败响应 `{message, code?}`，`request_id`
  只作日志字段由调用方从 `ctxs` 取来传进 `response.Fail`。pkg 是叶子包，读了就得反向依赖 internal。
- `repository` 不返回 dto；也不 import `service`。
- `internal/pkg/*` 不 import `internal` 其它包（`pkg` 是叶子）。
- **错误只走 `internal/pkg/errs`**：service 返回 `errs.BadRequest/ErrNotFound/...`，
  handler 直接 `return` 这个错误，由统一序列化器翻成 `{message, code?}` 裸 JSON；
  不要自己挑状态码、不要自己写 JSON。`errs.Error` 带 `Status`（HTTP 状态）与可选字符串 `Code`。
  框架自己抛出的错误（`fuego.HTTPError` 之类）由 `internal/server/error_handler.go` 按状态码映射；
  `internal/server/hooks.go` 只负责「怎么写出去」。别把 `WithErrorHandler` 改回恒等函数：
  框架错误会落到序列化器的「非业务错误」分支，400 被折成 500。
- **数据库约束错误统一翻译，不折 500**：唯一冲突（MySQL 1062 / SQLite UNIQUE）→ 409，
  外键失败（MySQL 1452 / SQLite FOREIGN KEY）→ 400。翻译在 `internal/infra/database`
  注册的 gorm 回调里完成（`errs.MapConstraintError`，配合 `TranslateError: true`），
  覆盖 Create / Update / Delete 三条出口；业务层的专属查重错误（`PEER_DUPLICATE` 等）
  优先于这条兜底。不要在 service / handler 里各自再写一遍驱动错误码判断。
- **不静默吞错**：`_ = err` 只允许出现在「这一步失败不影响本次结果」的地方，且同一处必须
  留下 `Warn` 及以上的日志，带上出错的 key 与原始错误。吞错的代价不是这次请求，而是下一次
  才发作的症状（例如登录成功但计数没清，用户下次立刻被锁），到那时日志里什么都没有就没法查。
  能重试且代价小的（一次缓存删除）先重试，仍失败再记日志。
- **handler 只返回业务数据**：签名是 `(业务类型, error)`，函数体里不出现 `response.*`。
  成功响应就是 handler 的返回值本体（裸 JSON），由 `internal/server/envelope.go` 的序列化钩子
  直接写出，**不加任何信封**。
- `response.Fail` 只给中间件与错误序列化器（`internal/server/hooks.go`）用——它们在
  Fuego 的 Flow 之外，拿不到 handler 的返回值，只能自己写响应。
- **每个对外函数带 `ctx context.Context`** 并一路传到底：超时与取消靠它传导到驱动层。
- **软删除用 `model.DeletedAt`**，唯一索引把 `deleted_at` 排进去。不是每张表都该有：
  `users` 来自既有库，那套表是硬删除、也没有 `updated_at`，不要给它补。
- **跨表写入用 `repository.TxManager`**，不要在 service 里手写 `db.Begin()`。装配产物是
  `bootstrap.App.Tx`：接业务时把它当构造参数或选项传给需要多处落库的 service，
  仓储方法会自动加入同一个事务（它们从 ctx 取连接）。示例服务都是单表写入，所以启动路径上
  没有它的调用点——但它是**交出来的**，不是构造完就丢。
- **写端点一律包事务，哪怕是单表**。形状固定：

  ```go
  func (s *xxxService) Create(ctx context.Context, actor *ctxs.Principal, req dto.XxxCreateRequest) (*dto.XxxItem, error) {
      var out *dto.XxxItem
      err := s.txs.Transaction(ctx, func(ctx context.Context) error {
          // 校验、取号、写主表、写关联表都在这里；return 的错误原样带出事务
          item, err := s.repo.Create(ctx, ...)
          if err != nil {
              return err // *errs.Error 直接穿透，不要在这里换型或吞掉
          }
          out = item
          return nil
      })
      if err != nil {
          return nil, err
      }
      return out, nil
  }
  ```

  两条硬约束：
  1. **结果只能通过闭包外的变量带出**——事务函数返回 `error`，业务数据必须提前声明在闭包外，
     否则只能塞进错误里带出去，那就是拿错误通道传值。
  2. **错误不换型**：`errs.BadRequest/ErrNotFound/...` 在 `Transaction` 里原样返回，
     `TxManager` 也原样抬出（它不吞错，见 `tx.go` 注释），handler 才能拿到正确状态码。
     包装只用 `fmt.Errorf("...: %w", err)`，`errors.As` 仍能还原 `*errs.Error`。

  单表格子为什么也包：以后加关联表或审计行时不用回头改事务边界，也不会出现「主表落了、
  关联表忘了包」的半条数据。事务嵌套不会开第二层（见下一条），所以外层包过之后，
  内层服务再调 `Transaction` 是安全的。
- **跨仓储共用事务有专门的用例**：`internal/repository/tx_internal_test.go` 用两张真实表
  （`users` + `todos`）验证「两个各自持连接的仓储，要么一起提交、要么一起回滚」。
  新增仓储时照它写 `dbFor(ctx, r.db)`，漏掉的症状只在失败路径上出现，成功路径一切正常。

## 4. 新增一个模块的清单

按顺序做，每一步都能单独编译：

1. `internal/model/xxx.go`：字段、索引、`TableName()`。
2. `internal/bootstrap/app.go` 的 `models` 切片里登记（漏了会在首次写入时报 no such table）。
3. `internal/repository/xxx.go`：接口 + 实现；从 ctx 取连接（`dbFor`），只写本资源的查询。
4. `internal/dto/xxx.go`：`XxxItem`（响应）、`XxxCreateRequest`/`XxxUpdateRequest`（入参，带 binding 标签）、
   `XxxListQuery`（嵌入 `PageQuery`）。
5. `internal/service/xxx.go`：接口 + `NewXxxService` + `XxxOption`；业务校验、事务、模型↔契约。
6. `internal/handler/xxx.go`：`readBody`/`bindQuery`/`parseID` → 调 service → **直接返回业务数据**。
   请求体走框架绑定（`readBody` → `c.Body()`），因此**校验器只有一个**：`handler.Validator()`
   在 `server` 装配时用 `fuego.WithValidator` 注入；不要在别处再 `validator.New()`。
   不要在这里包信封，也不要挑状态码。
7. `internal/server/router.go`：把 handler 直接交给 `fuego.Get/Post/...`，再用
   `slices.Concat(doc(...), secured)` 复用「鉴权 + 安全声明」。需要登录的接口必须挂 `secured`，
   漏了会把接口变成公开且不报错——由 `internal/server/access_test.go` 兜住，所以别删那个文件。
   新增只读端点直接注册到自己的 handler，**不要**再引入空结构兼容层：首屏这批 GET 已全部接真实查询，
   `handler/compat.go`（`compatGet` 泛型 helper）与 `dto/compat_empty.go` 已整体删除。
   契约收敛（TODO F2）又删掉一条前端不消费的端点：`GET /api/users`（Node 正本没有它，
   前端只用 `/api/accounts` / `/api/auth/me`），`handler/user.go` 与 `Handlers.User` 随之消失；
   账号目录的对外形状只有 `{accounts: accountUser[]}` 这一种。IAM 快照的 dto 在
   `internal/dto/iam_snapshot.go`（原 `dto/compat.go` 更名），其中
   `legacy_compatibility` 三态是对齐 Node 的设计行为，不是兼容层残留。
8. 测试：至少覆盖 service 的校验分支；仓储的特殊查询补集成测试。
9. 第 4 步定下的字段名，就是第 1 节那份对外承诺的一部分：改名按破坏性变更处理。

本目录只有 Go 服务：页面、请求封装、前端构建都不在这里，也不为了迁就某个消费方在服务端加展示逻辑。

移植 GoodJob（Node 版）端点时，按 [`docs/goodjob-porting.md`](docs/goodjob-porting.md) 的
十步配方走：固定步骤、复用工具清单、**固定代码模式速查**（handler/dto/errs/测试 helper
的现成形状，不用回翻现有实现）、横切口径与过程文件位置都在那一份里；
端点级行为口径（字段缺省、事件文案、校验顺序）记在该移植任务的
`.ai/plan/<topic>.md` 过程文件里，不进规范。

## 5. 插件

插件是**编译期之外**的能力单元：新增能力不重编主程序，单个插件崩溃或卡死不拖垮核心。
完整设计与实现原理（宿主结构、装载管线、引擎、生命周期、路由裁决、测试清单）在
[`docs/plugins.md`](docs/plugins.md)，插件怎么写（包形态、manifest 字段表、权限路径表、
SDK API、示例）在 [`docs/plugin-dev-guide.md`](plugin-dev-guide.md)；
本节只写「加插件时代码该放哪、不能碰什么」。

**插件权限模型（声明即接口，路径同构）**：`permissions` 数组里的权限路径与插件内
`app` / `ctx` / `lctx` 上的 JS 调用路径 **100% 一致**——声明 `"crm.customer.read"`
即可以 `await app.crm.customer.read(id)`（三处入口同一套能力命名空间，签名一致）；
未声明的路径调用即抛权限拒绝，未授权的命名空间不挂载（值 `undefined`）。没有通配符、
没有前缀展开，逐条精确声明。一级命名空间被系统内核占用，业务模块（`crm.*`、`erp.*`
等）严禁占用。**已登记能力**（宿主实现了动作，声明即可调用）：`storage`（私有存储
`storage.read` / `storage.write`，单值 64KB）、`secret`（`secret.get(key)`，权限是
**参数化的 `secret:<key>`**——按 key 逐条声明，宽声明不授权任何 key）、`http`
（`http.request`，宿主级出站域名白名单 `plugin.allowed_http_hosts` 管控，空 =
全部拒绝）、`job`（`job.schedule`，动作为占位 501，调度器未落地）、`crm.customer`
（`crm.customer.list` / `.get` / `.read` / `.activity.create` / `.activity.update`）、
`crm.lead`（`crm.lead.create`，以请求身份创建线索，来源事件幂等回放，无公司查重）。
**预留保留字**（未登记动作，声明了也
调不通）：`fs`、`exec`、`jsenv`、`websocket`。业务能力与内核能力的
「权限路径 ↔ 参数序 ↔ 权限要求」登记在宿主能力目录（单一事实来源
`internal/plugin/capabilities`）：SDK 装载期按
`__capabilities` 授权清单挂载命名空间，Go 桥接入口在调用期对每次调用二次判权——
声明了但宿主未登记的路径调不通。加新能力先登记能力目录，再写桥接实现与文档。

**Go 宿主安全底线（编写 Go 桥接 / 引擎代码时强制遵守）**：

- **双重校验**：QuickJS 侧用 `Proxy` 拦截 `app` 调用，未在 permissions 声明的路径直接
  拒绝；这只是第一道——Go 原生桥接入口必须再次核对该插件在宿主的真实授权记录，
  任何调用不信任 JS 侧传入的动作路径。
- **secret 逐 key 判权**：`secret.get` 的授权单位是单个 key——bridge 按 payload 里的
  key 与 manifest 的 `secret:<key>` 声明精确匹配；宽声明不授权任何 key，未配置的
  key 与未声明的 key 同样按 404 拒绝（不暴露密钥表是否存在）。
- **http 出站白名单 + 私网硬阻断**：`http.request` 先过宿主级域名白名单
  （`plugin.allowed_http_hosts`，按 host 段边界精确匹配），再过 `DialContext` 层：
  私网段（`10.0.0.0/8`、`172.16.0.0/12`、`192.168.0.0/16`、`127.0.0.0/8`、`0.0.0.0/8`）
  与云元数据段（`169.254.0.0/16` 含 `169.254.169.254`，IPv6：`::1`、`fc00::/7`、
  `fe80::/10`）即使误入白名单也在拨号层硬阻断。
- **长生命周期实例鉴权**：工厂方法在创建时校验权限；返回实例自带的方法自动
  继承创建时权限，不要求插件声明细碎的实例方法权限（当前无此类已登记能力，
  `fs` / `exec` / `jsenv` / `websocket` 均为预留）。
- **fs 沙箱隔离（预留，落地时强制）**：必须用 Go `os.Root`（或严格路径前缀锁定）把
  文件操作限制在插件专属隔离目录内，彻底防路径穿越（`../`、绝对路径、符号链接都按
  穿越拒绝）。
- **exec 命令白名单（预留，落地时强制）**：严禁 `sh -c` 拼接；必须
  `exec.CommandContext` + 参数数组；路径类参数强制重写锁定在插件沙箱目录内；
  `exec.<program>` 通配形态不存在，白名单外的程序声明了也不授予。
- **QuickJS 资源硬熔断**：每个 Runtime 必须设置内存上限（`SetMemoryLimit`，宿主配置
  `plugin.mem_limit_mb`，默认 64MB）与 CPU 执行超时中断（`Interrupt`）。

**宿主已落地（E1）**：`internal/plugin/` 下 manifest / sandbox / registry / builder /
engine（quickjs）/ sdk / capabilities / bridge / static / host 子包，装配产物是 `bootstrap.App.PluginHost`
（`App.Close` 里一并关闭），路由在 `internal/server/router.go` 挂 `/x/`。
配置项是 `plugin.dir` / `plugin.enabled` / `plugin.idle_timeout`（空闲驱逐时限，
默认 10m、0 禁用；声明 httpProxy 的插件不参与）/ `plugin.mem_limit_mb`
（执行体内存硬上限，默认 64MB）/ `plugin.allowed_http_hosts`（`http.request` 出站域名
白名单，空 = 全部拒绝）/ `plugin.secrets`（命名密钥 map）；对应环境变量
`GOWORK_PLUGIN_MEM_LIMIT` / `GOWORK_PLUGIN_HTTP_HOSTS`（逗号分隔）/
`GOWORK_PLUGIN_SECRET_<KEY大写>`（`internal/config/config.go` 的 `Plugin` 结构，
默认目录 `plugins`，名单为空 = 一个都不启用）。**测试覆盖（E2）**：plugins.md 第 14 节
用例全部落测（manifest / builder / static / sandbox / bridge / engine / host / registry
各子包 `_test.go`）。当前欠账：管理面（启用/禁用/隔离的运维接口）与热重载未做；
ZIP 上传与哈希登记链路未做（「坏哈希拒绝」只能测到 entry 摘要计算与 verify↔build
比对，ZIP 级比对随上传链路补测）；engine 只有 quickjs 一个实现（双实现自检随第二个
引擎补测）；`job.schedule` 动作为占位 501（真实调度器未落地）。宿主动作注册表已落地：
`bootstrap.registerPluginActions` 按能力目录装配实现——目录登记
`storage.read` / `storage.write` / `secret.get` /
`http.request` / `job.schedule`（占位）与 `crm.customer.list` / `.get` / `.read`
（宿主 customerService 只读），正本是 `internal/plugin/capabilities`。

**身份透传与 /x/ 鉴权（已落地）**：`internal/server/router.go` 的 `/x/` 挂载点包
`middleware.Auth`（与业务接口同一套 Bearer/cookie + CSRF 口径，OPTIONS 预检由根 CORS
短路应答不会到达）；`internal/plugin/host/host.go` 的 `serveHTTP` 在进插件（dispatch /
反代）之前把已鉴权身份写进请求头——`X-User-Id` / `X-User-Name` / `X-Team-Id` /
`X-User-Role` / `X-Iam-Source` / `X-Iam-Permissions`（multi-value，宿主合并为逗号分隔，
插件侧 split + trim），凭据（RawToken / Cookie）不透传。ai / documents 插件按这组头
取团队键与 `canManage`（= 含 `system.settings.manage`，与宿主服务端同码表）。

**whatsapp 插件（E3）骨架已落地**：`plugins/whatsapp/`（宿主进程内沙箱插件，目标形态是
协议栈由独立外部服务承载、插件用 `app.router.httpProxy` 把 `/x/whatsapp/*` 整段反代
过去），功能全在插件代码里，核心**不新增**
whatsapp 业务服务。已实现：health、binding-modes（manual 恒可用）、threads 聚合、
客户对话记录、manual 绑定（E.164 校验）、手动录入消息（读/删/已读）、重译 400——
数据经 `ctx.crm.customer.list/.get` 锚定宿主客户，会话与消息存插件进程内
Map，并**写穿落库**：每次写操作后整表 JSON 经
`ctx.storage.write`（键 `whatsapp_store`）落宿主 app_settings，启动期 `storage.read`
回填——重启不丢；消息只持久化最近 200 条（storage 单值 64KB 上限，尽力落库，失败仅记日志）。
followup-sync / preview / transcript 三个端点已实现（对拍 Node
whatsapp-followup-sync.ts 第一段：号码索引匹配 → 命中客户写跟进记录（同日重跑改写）、
歧义跳过报警、未命中以请求身份创建线索（`crm.lead.create`，来源幂等）；transcript 由
插件直供——同步台账（activityId → 会话元数据，落库复用 `whatsapp_store`）按 runDate
取消息回放；AI 后台补全与站内信按批次定案不搬）。
欠账：AI 翻译通道、web-scan
通道（whatsapp-web.js / puppeteer）、twilio SDK 与 webhook 签名校验、协议栈外部服务化
（baileys 需 Node platform API 与
常驻 socket，内嵌引擎承载不了，见 plugins.md 8.4 节）。旧「协议部分保留在 Communication 服务」的决策作废。

**mcp 插件（E4）控制面闭环已落地**：`plugins/mcp/`（宿主进程内沙箱插件，ctx 统一上下文模型）。
对拍调研结论：既有系统的
「MCP」不是 stdio 子进程，而是集成控制面里的 `native_mcp` 连接器类型——连接器 manifest
携带一个 HTTP endpoint（streamable HTTP 型 MCP server，来自 `INTEGRATION_FAKE_MCP_URL`
等环境变量），工具经 discover（BullMQ 队列）→ 审核（approve/reject）→ stableAlias
只读调用，MCP 客户端协议实现在既有 worker 侧、业务源码里没有 spawn。本插件把控制面
闭环形状做在 `/api/integrations/*`（经 `/x/mcp/` 暴露）：

- 连接器：目录（内置 fake-mcp + 私有）、`POST connectors/private`（→202 status=review）、
  审核列表、`POST connectors/{id}/review`（approved→active / rejected→disabled）；
- 连接与工具：连接列表/详情/建连接/refresh-tools（409 守卫对拍）/disconnect（工具全部
  retired）；工具快照、approve（stableAlias `^[a-z][a-z0-9._:-]{2,119}$`、riskLevel 0-5、
  permissionCode 必填，R≥4 强制 approvalPolicy=always）、reject（清 stableAlias）；
  pending 清零且有 active 时连接 pending_review→active（对拍 settleConnection）；
- 发现语义：原始为 BullMQ 异步入队 + discovering 态；本插件无队列设施，内置目录工具
  **进程内同步发现**（建完即 pending_review）；携带真实 MCP endpoint 的私有连接器发现
  需出站 HTTP（沙箱无网络出口），连接落库 discovering 后 501；
- 权限：读 `integration.read`、管理 `integration.manage`（X-Iam-Permissions 身份透传）；
- JSON-RPC：`POST /api/integrations/rpc`，tools/list 只列 active 且 stableAlias 非空的
  工具，tools/call 调未批准工具 -32602、approvalPolicy=always 拒绝并提示走执行审批。
- 存储：进程内 Map + 整库 JSON 经 `storage.write`（键 `mcp_control_plane`）写穿落宿主
  app_settings，启动期 `storage.read` 回填（同 whatsapp 写穿模式）。

欠账：真实 MCP 协议客户端（tools/list、tools/call、SSE，出站需宿主开放网络出口或
路由级反代）；OAuth 型连接器授权闭环；执行审批流（R≥4 always 的 /approvals）；调用
记录 / 用量 / webhook 事件。

**ai / documents / agent-skills 插件（E5）骨架已落地**：`plugins/{ai,documents,agent-skills}/`。
对拍调研结论（既有系统源码，三个模块各自判断形态，不一刀切）：

- **ai**（`plugins/ai/`，宿主进程内沙箱插件，ctx 统一上下文模型，模块拆分为
  `constants.ts` / `settings.ts` / `sanitize.ts` / `routes.ts`）：既有系统 AI 引擎有真实后端状态机——引擎作业
  （running/succeeded/failed/cancelled + `GET /api/ai-engine/jobs/:id` 最多 20s 长轮询 +
  结果留档幂等）、获客 prompt 组装与派单、背调三源（crm/ai/cli）、竞标日报、团队设置落库
  （`TeamAiEngineSettings`）。已实现 `GET /api/ai/health`、
  `GET|PUT /api/ai-engine/settings`（三套模型/档位白名单、来源清单、超时 clamp [60,86400]
  与既有系统 `ai-engine-settings.ts` 逐项一致（sanitize 语义同拍：白名单外回落
  上一次的值、空串=跟随 CLI 默认、档位小写化、非 string 字段不动）、
  `GET /api/ai-engine/jobs/:id`（404 形状）；其余端点 501 + `{message, code}`。
  欠账：引擎作业状态机与持久化、获客派单（Runner 通道）、背调三源、竞标日报。
  设置落库已接：`storage.write` 尽力落库（app_settings `gowork.kv.ai_engine_settings:<teamId>`），
  GET 异步回填、start 钩子 `storage.read` 预取——重启不丢。权限已接：宿主身份透传后 `canManage` = 身份头含
  `system.settings.manage`（见「身份透传与 /x/ 鉴权」一段）。
- **documents**（`plugins/documents/`，宿主进程内沙箱插件，ctx 统一上下文模型）：既有系统贸易单据域 39 条端点（导入分析/OCR、单据 CRUD、审批状态机
  draft→pending→approved/rejected、转换导出、Excel 渲染 xlsx XML 级操作、单据资产、
  报关导出）。骨架已实现 `GET /api/documents/health`、
  `GET /api/trade-document-templates`（7 份内置模板清单，字段与
  `advanced-document-templates.ts` 逐字段一致）、`GET|PUT /api/document-defaults`
  （团队默认配置形状，字段上限/枚举/validityDays [0,365] 对拍
  `documentDefaultProfileSchema`，进程内存态）；其余端点 501 + `{message, code}`。
  欠账：Excel 渲染器（xlsx + 7 份模板 build 函数）、业务库存储（需经 bridge 宿主动作）、
  导入分析与 OCR、审批流、转换导出、报关导出、单据资产上传。
- **agent-skills**（`plugins/agent-skills/`，**无 setup 的纯元数据插件**——既有系统该模块没有路由表，
  `src/agent-skills.ts` 只是 8 个技能的清单/加载器，匹配选择算法在 Agent 对话侧；
  `resources/agent-skills/` 8 个目录各含 `skill.json` + `SKILL.md`，无服务端状态）：
  `public/index.html`（目录页，指向技能清单）与 `public/skills.json`（8 个内置技能的
  公开字段清单，字段对拍既有系统 `publicAgentSkill` 投影：id/name/version/category/
  description/status/priority/triggers/keywords/modules/toolRefs/sourceType/…/directory，
  按 priority 降序）以及 `public/skills/<id>/`（每技能的 `skill.json` 原始 manifest 与
  `SKILL.md` 指令正文，已整体迁移，静态配额 32MB 内实际约 116KB）。
  欠账：匹配/选择算法（rankAgentSkills/selectAgentSkills）属 Agent 对话编排层，归宿主
  Agent 能力域，不属本插件范围。

E5 测试（`internal/plugin/host/host_test.go`）：三插件装载 ready → 端点可用
（`TestE5PluginsSkeletons`）；禁用 documents 不影响 ai / agent-skills
（`TestE5DisableOneDoesNotAffectOthers`）。

- 命名统一用**插件 / plugin**（`internal/plugin`），
  不用「扩展 / extension / addon / module / capability」这些别名。
- **没有 runtime 分类维度**：manifest 没有 `runtime` 字段（遗留键被宽松解析静默忽略）。
  全部插件都跑在宿主进程内的沙箱里（esbuild 预构建成
  IIFE、内嵌引擎执行），没有 Node 子进程与回环桥。取值口径里也不出现引擎名——插件对
  引擎无感，将来换引擎 manifest 不用改。
- **entry 对所有插件必填**（目录约定 `index.{ts,js,cjs,mjs}`）：没有 entry 就无法装载，
  不存在零代码插件。entry 是 ES + TS 源码（ES `import`），宿主装载时 esbuild
  预构建成 IIFE 并把产物写入
  `runtime/plugins/<plugin>/`（相对进程工作目录，可由 `host.Config.RuntimeDir` 覆盖），
  内嵌引擎执行；bundle 再经 QuickJS 编译成字节码落盘缓存
  （`runtime/plugins/bytecode-cache/`，键 = bundle 源码 sha256 + 引擎版本 + 桥接实现
  版本，损坏或升级即回退源码编译并原子重写）；`entrySHA256` 防篡改口径仍是 entry 源文件。
  插件包内不落 node_modules（SDK 在构建期 bundle 进产物）。
  **manifest 事实源是 `definePlugin` 定义**：`plugin.json` 已废除（包内存在即拒绝加载，
  不猜意图；内置与 ZIP 包统一走 definePlugin 求值），
  name/version/permissions 写在源码 `definePlugin({...})` 里，
  宿主装载期按目录约定发现 entry（`index.{ts,js,cjs,mjs}`）→ esbuild 求值顶层 → 读
  default 导出挂载的 `__manifest` 生成 Manifest（求值与运行期同引擎 quickjs，但求值
  环境是最小裸环境——不注入 console / ctx / `__plugin` / require / Buffer；顶层
  副作用不执行，引用未注入全局即装载失败）。
  **反代出口不在 manifest 里**：唯一入口是插件在 `setup` 内调
  `app.router.httpProxy(route, targetUrl)`（路由级）——`targetUrl` 校验
  `http(s)://<host>:<port>`，端口可省略（宿主拨号时
  按协议补 80/443），端口 0 拒绝。manifest 出现已废除的 `actions` / `routes` /
  `requires` 字段（含空数组）一律拒绝加载（遗留的 `runtime` 键被宽松解析静默
  忽略，不做检测）——插件对外出口只有三种：ctx 统一上下文模型自管 HTTP、
  `public/` 静态资源、`httpProxy` 路由级反代；宿主业务数据能力由插件经能力命名空间
  方法（如 `ctx.crm.customer.get`）调用。
- **引擎藏在 `internal/plugin/engine` 之后**：`*qjs.VM`、`*qjs.Value`
  不得越过该包边界，`bridge` 只认 `engine.VM` 接口。换引擎只加一个实现子包（init 注册）。
- **不做运行期引擎探测**：不要让内嵌引擎自己判断哪段代码需要别的执行环境再转过去——跨引擎
  传不过闭包与句柄，只能整体序列化，且结果不可复现。请求的出口形态（ctx 模型还是
  `httpProxy` 反代）由插件 setup 内有无路由级反代声明在加载时定死。
- **资源管控**：每个插件执行体的内嵌引擎实例有内存硬上限（`plugin.mem_limit_mb`，
  默认 64MB，超限分配即失败）与 CPU 超时中断；degraded 插件每 30s 自动重试装载
  （quarantined 不重试）。需要 Node platform API / 常驻 socket 的重协议能力
  （如 WhatsApp baileys）由独立外部服务承载、插件 `httpProxy` 反代过去，不进内嵌引擎。
- 插件路由固定在 `/x/<plugin>/...`；`x` 保留，核心资源不得占用。宿主在同一前缀下统一
  裁决，顺序：`public/` 静态（宿主直接返回）→ `httpProxy` 路由命中 → 沙箱 dispatch →
  404。**ctx 统一上下文模型的 `/x/<name>/<rest>` 整段交给插件的
  `dispatch(req)`（CompiledPlugin 入口，宿主按 `__plugin_exports` / `__plugin` / 全局
  三级查找）**——宿主组装 `{method, path, query, headers(小写键剥 Cookie), body(UTF-8
  文本)}`，插件返回 `{status, headers?, body(UTF-8 文本 | Uint8Array | ArrayBuffer),
  file?(包内相对路径，文件引用不进沙箱、不受 1MB 限)}`，状态码与响应形状全由插件自定
  （路由、中间件 `(ctx, next)`、error 钩子、`createRouter` 子路由器都由 SDK 提供）；
  宿主只做治理：请求体上限 1MB（超 413）、调用超时（默认 3s，超 504）、`X-Request-ID`
  归宿主、`Set-Cookie` 丢弃、`Content-Type` 缺省 `application/octet-stream`，框架层错误
  仍走 `{message}` envelope。无 setup 的插件只有 `public/` 一个出口。
  声明了 `httpProxy` 的路由整段反代：宿主统一完成鉴权后把命中
  `/x/<plugin>/<route>/...` 转到 `target + 剩余路径`（cookie 不透传）；反代目标不可达
  按反代错误返回，不触发插件 degraded（那是外部系统的故障）。反代段忽略 public 出口，
  不支持运行期退出反代。
  start / stop 生命周期钩子经 `app.on("start"/"stop", ...)` 注册，start 预算 10s、
  stop 销毁前调用预算 10s。
- **插件拿不到数据库**：它只能调用宿主登记的能力（能力命名空间方法，受 permissions
  路径同构守门，payload 与结果各限 1MB；模型见本节开头「插件权限模型」，能力登记
  正本在宿主能力目录）。旧 `requires` 字段已并入 permissions，manifest 出现即拒绝加载；
  `$schema` 同样废除，manifest 字段以 `docs/plugin-dev-guide.md` 第 2 节表格为准。
  `internal/plugin` 不 import `service` / `repository` /
  `model`，`service` 也不 import `plugin`。
- **无 setup 的插件**没有 HTTP 出口，也就没有响应形状问题。**ctx 统一
  上下文模型**：路由、状态码、响应形状全由插件自定
  （内置 SDK `@edwinhuish/gowork-plugin-sdk` 的 `definePlugin` + `PluginApp`：
  根路由器 `app.router`（`use` 四形态 / fallback / 方法注册 / `all` / `httpProxy` 路由级
  反代 / createRouter 派生子路由器，子路由器不继承父中间件）；生命周期钩子经
  `app.on("start"/"stop"/"error", ...)` 注册（error 钩子最后一次注册为准，返回响应值
  即生效，否则兜底 500 `{message:'internal error'}`）。路由 handler、中间件与 error 钩子
  收统一上下文 `ctx`（类型 `Context`）：请求收拢在 `ctx.req`（类型 `Request`，hono 风格，
  属性仅 `path`（无 query）/ `url`（完整地址）/ `method` 三个；取值方法
  `req.param(name)` 路径参数 / `req.query(name)`（单值） / `req.queries(name)`
  （多值） / `req.header(name)` 大小写不敏感读请求头 / `req.json()` 请求体 JSON 解析
  （空体/非法返回 undefined）），终端构造器 `ctx.json` / `ctx.html` / `ctx.text`（`text/plain;
  charset=UTF-8`） / `ctx.binary` / `ctx.file(插件内相对路径)`（宿主读盘直写，穿越/缺失
  折叠 500，不受 1MB 响应体配额） / `ctx.redirect` / `ctx.empty` / `ctx.send` /
  `ctx.sendStatus`（短路构造响应值，handler return 它），链式草稿
  `ctx.status(n)` / `ctx.header(k,v)`（设响应头）/ `ctx.type(ct)` **每次返回新草稿**
  由终端构造器收口（`ctx.header(...); ctx.json(...)` 不生效，必须链式
  `ctx.header(...).json(...)`）；`ctx.set(k,v)` / `ctx.get(k)` 是请求级变量存储（Hono
  对齐，set 返回 ctx 自身，请求间隔离），与响应头无关。中间件两参 `(ctx, next)`，
  `next()` 返回内层响应值可后置改写（不可变，改写要展开重建）；`use(path, fn)` 路径
  限定中间件、`use(path, router)` 挂载子路由器（剥前缀，未命中默认 404 继续走链）。
  能力命名空间挂在 ctx / app / lctx 上（`ctx.crm.customer.get(id)` 等，与 permissions
  声明路径同构）。
  SDK 顶层只导出 `definePlugin` 与类型。正本在 `internal/plugin/sdk/sdk.ts`
  （ES + TS 单文件，go:embed 内嵌、宿主 esbuild alias 注入，不发布 npm）；插件源码在
  `plugins/`，其 import 的编辑器解析靠 `tsconfig.json` 的 paths 别名直接指向 SDK
  正本 `internal/plugin/sdk/sdk.ts`（能力成员的增强段 `sdk-caps.d.ts` 生成，见第 1 节软读取））；
  宿主只补头治理与框架层错误
  envelope。
- 未启用、未安装、已隔离的插件路由一律 404，不要用 403 暴露内部管理状态。
- 包内只约定一个资源目录：`public/` 自动挂到 `/x/<plugin>/public/` 且不走信封，
  **直接可读**——不需要插件写任何路由；插件自己的模板、提示词等资源
  由作者自行处理，宿主不开私有只读目录，也不许另开静态目录。

## 5.5. 定时任务（infra/scheduler）

进程内注册式调度器在 `internal/infra/scheduler`，装配产物是 `bootstrap.App.Sched`
（`main` 调 `Sched.Start()`，`App.Close` 里 `Stop`）。不引入 cron 表达式库：任务是固定间隔
触发（移植自 GoodJob 的 `setInterval` 调度器），不是时刻表。

- **注册方式**：任务体是 `scheduler.Task{Name, Interval, Retries, Backoff, Run}`，在
  `bootstrap.New` 里 `Register`；Run 拿到的 ctx 在 Stop 后被取消，长活任务要检查 `ctx.Done`。
  `Start` 之后注册无效。
- **幂等（防重入）语义**：同一任务上一轮没跑完时到点直接跳过本轮（等价于 Node 侧的
  busy 守卫），不排队、不并发；每个任务一个 goroutine，任务之间互不影响。
- **重试语义**：单轮失败按 `Retries` 次数重试，第 n 次重试前等 `Backoff * n`；全部耗尽记
  Error 等下一轮。panic 被恢复转成失败走同一通道，循环不终结。调度器自身不保证「恰好一次」：
  任务体要用业务键去重（如待办的 `trigger_key`），不能依赖调度器。
- **已注册任务清单**（在 `bootstrap.New` 尾部）：
  - `reminder_rule_sweeper`（默认 30s）：扫描全部已启用提醒规则，按 targetOwnerID 跑
    匹配 → 去重 → 建站内待办（对应 GoodJob `startReminderRuleScheduler`）。任务体在
    `service.ReminderRuleTask`，单规则失败记日志不拖垮整轮；无建待办时统计不回写。
- **加新任务的清单**：任务体放对应 service（工厂函数返回 `scheduler.Task`，如
  `ReminderRuleTask`）；`bootstrap.New` 注册并在本节清单加一行；只操作尚未实现的域的任务
  登记欠账（TODO.md），不造空壳。
- 无对外行为（不产生 HTTP 接口），契约不动。

## 5.6. SSE 事件流（TODO D4）

进程内 SSE 推送：事件总线在 `internal/infra/sse`（`Hub`，注册/退订/按身份过滤/广播），
流式端点在 `internal/server/sse.go`，装配产物是 `bootstrap.App.Events`。

- **端点**：`GET /api/events/stream`，需登录（鉴权与业务接口同一套 Bearer/cookie 口径，
  在 router.go 的装配处单独包 `middleware.Auth`）。**不走 Fuego**：序列化钩子只认识
  JSON（`envelope.go`），SSE 要按块写的长连接，两者互斥——端点像插件段一样独立挂载。
- **RequestTimeout 必须绕开**：30s 截止时间会掐断长连接。`server.New` 里分两条中间件链：
  业务链带全套，SSE 链去掉 RequestTimeout、其余（RequestID/日志/恢复/CORS/BodyLimit）一致，
  由轻量分流器按路径挑分支。
- **wire 格式**：连接建立先发 `retry: 3000`；事件块 `id:`/`event:`/`data:` 三行 + 空行；
  心跳 `: ping` 注释行（15s，与 Node SSE 一致）。`id` 进程内单调递增，被可见性过滤掉的
  事件不占流上编号；不支持 `Last-Event-ID` 续传（重连后客户端拉列表兜底），差异已登记契约。
- **可见性**：本人（`ownerId` 相等）/ 同团队（`teamId` 相等）/ 管理员全量，与列表接口的
  `canSeeOwner` 同口径；无归属事件不投递。订阅缓冲满丢事件不阻塞发布方。
- **事件类型登记处在 `internal/infra/sse` 顶部常量**：接真实事件源的只有 `todo.created`
  （`service.ReminderRuleTask` 调度生成待办时 Publish，见 `reminder_write.go` 的
  `RunRuleNow`）；`todo.updated`/`reminder.run` 是骨架常量，接业务时引用常量并在契约补
  负载定义，不要在调用点写字符串字面量。
- **加新事件类别的清单**：hub 常量加一个 → 业务侧 Publish（负载只带定位字段，客户端
  收到后拉列表）→ 本节与契约的 SSE 一节各补一行 → `internal/server/sse_test.go` 补用例。
- 测试：`internal/server/sse_test.go` 钉住流式格式、行序、过滤、心跳、401 与断开清理；
  测试会把 `hub.Heartbeat` 调小再还原。

## 5.7. 报关资料导出（TODO D2）

服务端 Excel 生成：excelize 构建器在 `internal/infra/excel`（`ExportCustomsWorkbook`
生成 7 个 sheet 的报关资料包，`ExportIssues` 是缺项校验），文件端点在
`internal/server/customs_export.go`，业务校验与任务记录在
`internal/service/customs_export.go`。

- **端点**：`POST /api/customs-documents/export`，需登录（与 SSE 同法：装配处单独包
  `middleware.Auth`，Bearer/cookie 口径一致）。**不走 Fuego**：响应体是 xlsx 字节流，
  序列化钩子只认识 JSON——与 SSE 共用 router.go 的旁路中间件链（去 RequestTimeout，
  分流器按路径挑分支）。
- **请求/校验**：body `{customsDocument:{...}}`（`model/customs_export.go`，数值列
  `json.Number` 承接弱类型）。400「报关资料数据不完整」（无 customsDocument/dealId）、
  404「商机不存在」（不存在或 `authz.CanSeeOwner` 不过）、404「客户不存在」
  （id 与报关资料及商机三方一致且可见才算找到）、422 `code=CUSTOMS_EXPORT_INCOMPLETE`
  （缺项文案「请先补齐：前 4 项[ 等N项]」与 Node 逐字一致）。
- **成功响应**：`Content-Disposition` 双文件名（ASCII 兜底 + `filename*=UTF-8''`
  encodeURIComponent 中文），契约 8c 节。副作用：`import_export_jobs` 写一条
  type=export 记录（repository `Create`，任务列表端点可见）。
- **内容保真**：7 个 sheet（报关单/申报要素/发票/箱单/合同/委托书/填制规范）逐单元格
  对照 Node customs-export.ts——纯值无公式（总价/合计/净重=毛重×0.9 预计算）、
  样式常量与 `#,##0.00` 千分位同源、合并/列宽/行高/斑马纹/页面设置一致。
  **导入端点不发明**：Node 服务端无真实 xlsx 导入实现（analyze 属 OCR 欠账）；
  高级模板/预览的像素级保真属独立服务欠账，均登记在契约 8c.4，不在本服务实现。
- 测试：`internal/server/customs_export_test.go` 用 excelize 读回导出文件逐单元格
  断言（表头/明细/合计/预计算/格式/文件名），另钉 401/400/404（含团队外商机）/422。

## 5.8. 文件中心（TODO D3）

分块上传与断点续传下载。存储在 `internal/infra/filestorage`（磁盘布局）、
业务在 `internal/service/file.go`，端点在 `internal/server/file.go`
（二进制 / 流式，不走 Fuego），表模型 `model/file.go`（`files` +
`upload_sessions`，对齐 Node 表名）。契约正本见 `docs/contracts/api.md` 8d 节。

- **端点**（路径形状对齐 Node `routes/files.ts`）：`POST
  /api/files/upload-sessions`（创建/续用会话）、`GET .../upload-sessions/:id`
  （对账）、`PUT .../chunks/:index`（分片，二进制体）、`POST .../complete`
  （合并，sha256 双向校验）、`POST .../abort`（作废清分片）、
  `GET /api/files/:id`（元数据）、`GET /api/files/:id/content`（下载）。
- **挂载**：与 SSE / 报关导出同法——Handlers.Files 由装配处单独包
  `middleware.Auth`，router.go 分流器按 `/api/files/` 前缀挑到旁路链
  （去 RequestTimeout：大分片上传与长下载都会被 30s 掐断），其余中间件一致。
- **参数**（与 Node `FILE_*` 常量同值）：单文件 ≤ 2 GiB，分片 ≤ 16 MiB，
  会话 TTL 2h（分片上传滚动续期），单人 open 会话上限 5（超限 429）。
  complete 前置校验：缺片 409 `UPLOAD_CHUNKS_MISSING`、字节数不符 409
  `UPLOAD_SIZE_MISMATCH`、sha256 不符 409 `UPLOAD_SHA256_MISMATCH`。
- **下载**：`http.ServeContent` 承担单区间 Range 的 206/416 与 Content-Range；
  响应头固定 `Accept-Ranges: bytes` + sha256 ETag。多区间前置拦成 416
  （不回 multipart），越界区间 416 + `Content-Range: bytes */total`。
- **可见性**：管理员 / 本人 / 同团队（对齐 Node evaluateFileAccess 的
  ADMIN/OWNER/TEAM_COLLABORATOR 三档）；越权与不存在统一 404。
- **存储布局**（与 Node 的两层目录树不同，登记在契约 8d.5）：内容寻址
  `<storageDir>/objects/<sha 前 2 位>/<余 62 位>` + 分片
  `<storageDir>/chunks/<sessionId>/<6 位序号>`；同内容只存一份。
  `storageDir` 由 `file.storageDir` 配置（缺省 `data/files`）。
- **清理**：`NewUploadSessionPruneTask` 注册进 scheduler（10 分钟一轮），
  过期 open 会话置 `expired` 并删分片目录。
- 测试：`internal/server/file_test.go` 钉住 上传→合并→下载逐字节一致、
  丢块续传、Range/206/416/Content-Range、401/404/越权、abort、文件名清洗。

## 5.9. 邮件中心（TODO D5）

IMAP 收件同步落库 + SMTP 发件。业务在 `internal/service/mail.go`，
仓储 `internal/repository/mail.go`，表模型 `model/mail.go`
（`mail_center_accounts` + `mail_messages` + `mail_sync_state` 游标表），
handler `internal/handler/mail.go`（Fuego，tag `mailCenter`）。
契约正本见 `docs/contracts/api.md` 8e 节。

- **端点**（前缀 `/api/mail-center`）：账号列表 / 新建（POST）/ 编辑（PATCH，
  密码空 = 保留旧值）、`POST accounts/:id/sync`（手动同步）、
  `POST accounts/:id/check` 与 `POST test-connection`（连通性检查）、
  `GET accounts/:id/folders`、`GET messages`（kind/direction/keyword 过滤 +
  limit/offset 分页）、`GET messages/:id`（含截断正文）、
  `POST messages/:id/read|unread`、`POST send`。
- **同步增量语义（与 Node 不兼容，登记在契约 8e.3）**：每账号每文件夹一行
  游标（UIDVALIDITY + HighestUID）；一致拉 `UID > HighestUID` 增量，变化清空
  全量重拉；唯一键 `(mailbox_id, folder, uid)` 幂等 upsert。首拉回看 7 天，
  单文件夹单次 ≤150 封，正文截 20 000 字节、摘要 240 字。文件夹按 special-use
  属性归一化为 inbox/sent/trash/junk，其余跳过不同步。
- **连接参数**：账号字段优先，空 host 回退全局 `mail.imap` / `mail.smtp` 配置段；
  都缺 → 503 `MAIL_NOT_CONFIGURED`（不静默成功）。IMAP 走隐式 TLS（imapclient
  DialTLS），SMTP 465 隐式 TLS / 其余端口 STARTTLS（go-smtp）。账号
  `insecureTLS` 开关跳过证书校验（自签证书场景）。
- **调度**：`NewMailSyncTask` 注册进 scheduler（`mail.syncEnabled` +
  `mail.syncInterval`，缺省 300s），`SyncAll` 逐账号同步、单账号失败不阻断。
- 测试：`internal/server/mail_test.go` 用内存 IMAP（imapserver.Session 最小实现）
  与内存 SMTP（go-smtp Backend）桩做端到端——首次同步、增量不重不丢、
  UIDVALIDITY 变化全量重拉、发件落库与 SMTP 信封、401/跨团队 404、PATCH 保留密码。

## 5.10. 报表与团队看板（TODO D1）

经营快照、业绩排行榜、成就徽章、批量跟进待办、快照备注五个端点。
业务在 `internal/service/report.go`（口径正本，文案与派生逐字对齐 Node
`routes/reports.ts`），聚合仓储 `internal/repository/report.go`（gorm `Raw()`
条件聚合），DTO `internal/dto/report.go`，handler `internal/handler/report.go`
（tag `report`）。契约正本见 `docs/contracts/api.md` 8f 节。

- **端点**：`GET /api/dashboard/leaderboard?period=…`、`GET /api/dashboard/badges`、
  `POST /api/dashboard/priority-tasks/batch-process`、`GET /api/reports/executive`、
  `PATCH /api/reports/executive/note`。
- **方言门控**：排行榜/徽章/经营快照三个读端点仅 mysql 档可用，sqlite/pg 档 501
  （`bootstrap` 按 `cfg.Database.Driver == config.DriverMySQL` 传入 `mysqlOnly`）；
  批量待办与备注两个写端点不依赖方言，各档可用。
- **可见性**：排行榜按 `canSeeOwner` 算可见 ownerId 集合再 `owner_id IN` 传参；
  徽章恒按本人；经营快照的商机要求客户可见（与 Node executive 同口径）。
  非法 `period` 回退 7 天窗口（Node 同语义，不报 400）。
- **差异（登记在契约 8f.3）**：时区统一 Asia/Shanghai（Node 为服务器本地时区）；
  scopeKey 恒 `self`（IAM 数据范围未解析）。
- 测试：`internal/server/report_test.go`——sqlite 档锁 501 与批量/备注行为，
  `TestReportMySQL` 连真实容器对拍聚合数（wonAmount/wonCount/followUps/score/
  funnel 行数/风险行数），容器不在时 `t.Skip`。

## 6. 数据与存储约定

| 主题 | 约定 |
|---|---|
| 主键 | `uint` 自增，`Base` 提供 |
| 软删除 | `soft_delete` 的整数标记（0 = 未删），唯一索引把 `deleted_at` 排进去，实现「未删才唯一」 |
| 表名 | 显式 `TableName()`；系统表 `sys_`、业务表 `biz_` |
| 时间 | 一律 `time.Time`；「业务日期」存本地日历日的 UTC 零点——带时分秒会让「同一天」各自成一条，也容易在存成 UTC 后跨时区退到前一天 |
| 分页 | 统一 `repository.Pagination` + `dto.PageResult`，参数归一化走 `PageQuery.Normalize` |
| 乐观锁 | 更新时把 `updated_at` 放进 fields（键为 `repository.FieldUpdatedAt`），命中 0 行则 409 |
| 事务 | 跨仓储写入用 `repository.TxManager.Transaction`（装配后是 `bootstrap.App.Tx`），仓储按 ctx 自动加入；回滚/提交/嵌套三条语义由 `internal/repository/tx_test.go` 钉住，跨仓储共用事务由 `tx_internal_test.go` 钉住；写端点一律包事务（形状与两条硬约束见第 3 节） |
| 多库支持 | 上层永远拿 `*gorm.DB`；驱动差异只在 `infra/database` 与 `pkg/dialect` 里消化 |
| 文件二进制 | 不进数据库：元数据在 `files` / `upload_sessions` 两表，内容在 `file.storageDir` 磁盘布局（见第 5.8 节） |

「换存储不改代码」是这个工程的前提：`database.driver` 改成 `postgres` / `mysql` / `sqlite`，
`cache.driver` 改成 `redis` / `memory`，业务层零改动。改完至少跑一次 `task test`，再接真实库验证。

**开发默认是 SQLite + 内存缓存**（零外部依赖）：`configs/config.yaml`（本地副本，已忽略）
打底，configs/ 下 `.env`（godotenv 加载，已忽略）用裸变量名覆盖同名字段——本机连演示库
`gowork` 就是靠这份 `.env`（`DATABASE_DRIVER=mysql`，`auto_migrate: false` 不建表）。
入库模板 `config.sqlite.yaml` / `config.mysql.yaml` / `config.postgres.yaml` 三档齐备；
`config.mysql.yaml` 连接既有 233 表，`auto_migrate: false`（结构由既有系统维护）。

### 账号表 `users` 来自既有库，不套模板的 `Base`

`model.User` 直接映射 GoodJob 的 `users` 表，**没有** `Base`、自增主键、软删除或 `updated_at`：

| 列 | 类型 | 说明 |
|---|---|---|
| `id` | `varchar(64)` 主键 | 业务生成的字符串 id，不是自增 |
| `name` / `email` | `varchar(100)` / `varchar(180)` | `email` 唯一，登录标识；比对前统一 `strings.ToLower(strings.TrimSpace(...))` |
| `password_hash` | `varchar(255)` | `scrypt$<salt>$<hash>`（Node `crypto.scrypt` 默认参数 N=16384,r=8,p=1，keylen 64，base64url）；非该前缀时按 sha256 回退比对旧数据 |
| `role` | `varchar(20)` | `super_admin` / `admin` / `manager` / `sales`，与 `pkg/role` 相同 |
| `team_id` | `varchar(64)` | 必有值，无默认 |
| `avatar` | `varchar(8)` 可空 | 目前是短文本，不是 URL |
| `status` | `varchar(20)` | `active` / `disabled`；只有 `active` 能登录 |
| `auth_version` | `int` | 改密自增；令牌 claim `ver` 与之不等即失效 |
| `created_at` | `datetime(3)` | |
| `expires_at` | `datetime(3)` 可空 | 非空且已过期即拒绝登录，文案与账号停用分开 |

删除 `users` 行是硬删除，也没有通用 CRUD 基座可嵌，`repository.UserRepository`
自己持 `*gorm.DB` 并复用 `dbFor(ctx, db)` 以支持事务；换新方法时照这个形状加。

## 7. 配置与密钥

加载用 **godotenv + viper**：`Load` 先由 godotenv 读配置文件同目录的 `.env`（不存在则跳过，
它也不覆盖进程里已有的变量），再由 viper 读 `-config` 指定的 yaml。优先级：
**配置文件 < `.env` < 进程环境变量**（容器编排注入的变量始终最高）。

变量名由字段的 yaml 路径推导，**不需要单独登记**：层级与键名统一换成下划线、全大写、
无前缀，`app` 段自然带出 `APP_`。例：

| yaml 键 | 环境变量 |
|---|---|
| `app.env` | `APP_ENV` |
| `http.addr` | `HTTP_ADDR` |
| `database.dsn` | `DATABASE_DSN` |
| `cache.memory.save_interval` | `CACHE_MEMORY_SAVE_INTERVAL` |

**`app.name` 自己不能被环境变量改**：改名会让已部署环境按旧名注入的变量全部静默失效。
加一个字段就自动多一个变量；变量在 yaml 里没有对应键也生效（viper 里显式 Set，
不依赖 AutomaticEnv 的「键必须先存在」）。

- 列表用逗号分隔，自动去首尾空格与空项：`HTTP_CORS_ORIGINS="https://a,https://b"`。
- 空字符串视为「未设置」，保持配置文件里的值——`VAR=${VAR}` 展开成空串不会把生产密钥清空。
- 取值非法（`HTTP_SHUTDOWN_TIMEOUT=abc`）直接拒绝启动，并在报错里点名本次生效的变量。
- `jwt.expire` 在环境变量里额外接受时长写法（`JWT_EXPIRE=24h`），只对这一个键生效；
  非整小时（如 `90m`）拒绝启动。
- `database.params` 这类 map 没有环境变量出口，改它们请直接改配置文件。
- `database.driver` 配 mysql/pg 时 dsn 不能是 sqlite 连接串（`file:` 前缀）：那是 yaml 模板
  没清干净、`.env` 只切了驱动导致的串档事故，启动期直接点名报错。

| 项 | 默认 | 说明 |
|---|---|---|
| `http.addr` | `:8080` | 监听地址；消费方连的就是这个端口 |
| `http.cors_origins` | 本地 `5173` 两个来源 | 跨域白名单；**生产必须非空**，空名单的语义是允许任意来源，`Validate` 会拒绝启动 |
| `http.idempotency_ttl` | `24`（小时） | 写端点幂等结果的保留时长；`0` 关闭幂等中间件（带键也照常执行）。见第 1 节「写端点幂等重放」 |
| `database.auto_migrate` | `true` | 启动即同步表结构；连接既有库必须为 false（结构由既有系统维护） |
| `database.driver` | `sqlite` | 也可 `postgres` / `mysql`，字段名一致 |
| `cache.driver` | `memory`（落盘 `data/cache.snapshot`） | 也可 `redis`；`fallback_to_memory` 生产应为 false |
| `jwt.secret` | 开发用固定串 | 生产必须用 `JWT_SECRET` 注入 32 位以上随机串 |
| `plugin.dir` | `plugins` | 插件安装目录；为空串即禁用插件宿主。E1 落地值；文档旧名 `plugins.dir` 的 `data/plugins` 前缀未沿用 |
| `plugin.enabled` | 空 | 启用插件名单（目录名）。空 = 一个都不启用（白名单语义）；装载失败只降级该插件，不阻断启动 |
| `plugin.idle_timeout` | `10m`（`0` 禁用） | 插件执行体空闲驱逐时限：超时销毁（含 `stop`）回退未装载态，下次命中重新装载（`start` 重跑）。声明 `httpProxy` 反代路由的插件不参与 |
| `plugin.mem_limit_mb` | `64` | 每个插件执行体（内嵌引擎实例）的内存硬上限（MB），环境变量 `GOWORK_PLUGIN_MEM_LIMIT`；超限分配直接失败，按内存错误熔断 |
| `plugin.allowed_http_hosts` | 空 | `http.request` 能力的出站域名白名单，环境变量 `GOWORK_PLUGIN_HTTP_HOSTS`（逗号分隔，优先于配置）；**空 = 拒绝全部 http.request**；按 host 段边界精确匹配，不覆盖子域；私网与云元数据地址即使在名单内也被拨号层硬阻断 |
| `plugin.secrets` | 空 map | 插件命名密钥 map（key → 值）；环境变量 `GOWORK_PLUGIN_SECRET_<KEY大写>` 优先于配置。插件经 `secret.get(key)` 读取，key 必须先以 `secret:<key>` 在 permissions 逐条声明 |
| `mail.sync_enabled` | `false` | 邮件定时同步开关；开着才会注册同步任务（见第 5.9 节） |
| `mail.sync_interval` | `300`（秒） | 同步轮询间隔；`0` 视为关闭 |
| `mail.imap.*` / `mail.smtp.*` | 空 | 全局 IMAP/SMTP 回退配置（host/port/username/password；port 缺省 imap 993、smtp 587）。账号字段优先，账号 host 为空才用它 |
| `log.level` / `log.format` | `info` / `text` | 生产建议 json |

- 密码、JWT 密钥、DSN 生产一律走环境变量，不进仓库。
- 启动期就校验（`config.Validate`）：驱动名、必填项、生产环境的密钥长度、
  `cors_origins` 非空，以及几个时长/间隔不能为负（负值会在 `time.NewTicker` 里 panic）。
  失败就退出，而不是等到第一个请求才 500。
- 新增配置项要同时改：结构体字段（带 `yaml` tag）+ 默认值 + 校验 + 本节表格；只加结构体字段等于给了个零值。
  环境变量出口由 `yaml` tag 自动推导，不用再登记一次——但 tag 写错，变量名就会跟着错。
- 配置模板有 sqlite / mysql / postgres 三份（`configs/config.*.yaml`），`config.yaml` 是本地副本
  （已忽略）；改模板字段后跑 `go test ./internal/config` 守住它们都能通过校验。

## 8. 注释与命名

- 注释写**为什么**，不写**是什么**。`// 返回列表` 没有信息量；
  `// 计数与取数分别构建查询：复用同一个 *gorm.DB 会让 Count 的 statement 残留到 Find 上` 才是。
- 踩过的坑值得写进注释：它比文档更靠近代码，改代码的人一定会看到。
- 命名用业务语言（`User`、`OwnerID`），不要用技术缩写（`Usr`、`oid`）。
- 表名 `sys_` / `biz_` 前缀，和现有保持一致。既有库的表保持原名（`users` 不再加前缀）。

## 9. 运行与自检

在本目录执行（不必依赖仓库根的入口）：

```bash
task install             # go mod download + tidy（仓库根 task install 会代跑）
task install -- --ci     # 只 go mod download，不改 go.mod / go.sum
task dev                 # air 热重载，默认 SQLite + 内存缓存（零外部依赖）
task dev -- --db=mysql   # 连 MySQL 演示库 gowork + Redis：先拉起容器，再热重载
task dev -- --db=pg      # PostgreSQL + Redis：先拉起本端容器，再热重载
task dev -- --once       # 单次启动、不监听（可与 --db 组合）
task dev -- --down       # 停掉上面拉起的容器（数据卷保留）
task fmt                 # gofmt
task lint                # 静态检查（go vet）
task test                # 单元测试
task build               # 产物到 bin/app-server，版本号构建期注入
```

默认档（SQLite）读 `configs/config.yaml`（本地副本，已在 `.gitignore` 里，各机器可随意改），
再叠加 `configs/.env` 的覆盖（`.env` 与配置文件同目录，`Load` 按配置文件路径锚定查找，
不看进程工作目录——外部编排从别的目录拉起子进程时不会误读别处的 `.env`）。
连演示库 `gowork` 有两种方式：本机 `configs/.env` 写
`DATABASE_DRIVER=mysql` + `DATABASE_LEGACY=true` 等裸变量名（本机现在就是这样连的），
或 `task dev -- --db=mysql` 读入库模板 `config.mysql.yaml` 并拉起容器。演示库的结构与数据
在容器首次创建时由 `gowork.schema.sql` 与 `gowork.data.sql` 导入，且必须
`auto_migrate: false`：本服务不建表，结构由既有系统维护。
要回到初始演示数据，停掉容器后删掉 `.docker-data/mysql` 目录再启动即可。

`--db=sqlite / --db=mysql / --db=pg` 只决定配置文件来源（默认与 `--db=sqlite` 读
`config.yaml`，其余读各自模板）与容器编排；`.env` 里的变量在三种档位下都会覆盖 yaml，
所以换档前先确认 `.env` 里的 `DATABASE_DRIVER` 与目标档位一致。

驱动相关的语义（MySQL 的 UPDATE 行数、软删除唯一索引、乐观锁时间精度）在 SQLite 上
跑不出来，`cache` 两套实现「语义一致」的对照表也只有真 Redis 能验。这两个用例默认
跳过，起一个一次性容器再指定地址即可（用户/库默认 `app`）：

```bash
docker run -d --name probe-mysql -p 13306:3306 \
  -e MYSQL_ROOT_PASSWORD=root123 -e MYSQL_DATABASE=app \
  -e MYSQL_USER=app -e MYSQL_PASSWORD=app mysql:8.4
APP_TEST_DRIVER=mysql APP_TEST_PORT=13306 go test ./internal/repository -v
docker rm -f probe-mysql         # 改成 postgres:17-alpine 与 15432:5432 即测 Postgres

docker run -d --name probe-redis -p 16379:6379 redis:7-alpine
APP_TEST_REDIS_ADDR=127.0.0.1:16379 go test ./internal/infra/cache -v
docker rm -f probe-redis
```

改动后的连带检查：

- 动了线格式（前缀、响应体、码表、分页字段）→ 更新第 1 节，并在提交信息里点名；
- 动了配置项 / 环境变量名 → 更新第 7 节的表；
- 动了插件 manifest 字段、权限路径、路由段 → 更新 `docs/plugin-dev-guide.md`（开发者指南，
  面向插件开发者）与
  `docs/plugins.md`（宿主实现）与第 1 节的插件路由那一行；
- 动了 `Taskfile.yml` 的任务名 → 确认第 0 节列出的名字还在（外部编排按名调用）。

## 10. 不要做的事

- 不要把业务逻辑写进 `middleware`（它只做横切，不认识任何实体）。
- 不要在 handler 里直接调 repository（绕过 service 等于绕过业务校验）。
- 不要在 `internal/pkg` 里加与项目相关的类型（那等于把业务下沉到叶子包）。
- 不要为了「以后可能用到」预留没有调用方的抽象；有第二个调用方时再抽。
- 不要新增第二套错误处理 / 响应格式 / 日志库；先用现有的。
- 不要把数据库句柄、`service` 或 `repository` 交给插件；动作是唯一的调用面。
- 不要为了让脚手架「保持纯净」而改写既有系统的库结构或响应形状——以既有契约为准。
- 不要 import 仓库根或其他子项目的代码，也不要读它们的文件当配置（对外只走 HTTP）。
- 不要让本目录的构建依赖目录之外的某个文件或变量：单独拷出去必须还能 `task install && task build`。
