# TODO · AI 代办任务清单

> **本文件是全部 AI 代办任务的唯一清单。** 不新增第二份任务表；每完成一项就删掉那一行，
> 全部清空时删掉本文件，并同步三处地图（根 `AGENTS.md` §2、`docs/architecture.md` 文档地图、
> `README.md` 目录树）。
>
> - 任务从哪里来、为什么这样排，属于背景资料，不写在这里；策略与排期讨论在 `.ai/plan/`（本地，不入库）。
> - 一条任务 = 一个可独立提交、可独立验证的单元；多条同类改动请拆行，不要合并成一行「做完某阶段」。
> - 基线：2026-12-05 · `06d4cc3`（已实现 29 条真实 GET + 2 条 POST；兼容壳剩 5 条；业务写端点 0 个）。
> - **总前提：GoWork 是 GoodJob 的重构，最终只保留 GoWork。** GoodJob 是过渡实现，
>   为回滚而暂时运行；不存在长期双活，也不需要为「两套并存」设计任何机制（见 §5）。

## 0. 字段与图例

| 字段 | 取值与含义 |
|---|---|
| ID | `A*` 阶段 A 收口；`Q*` 契约与工程质量；`B*` 写操作；`C*` IAM 与审批；`D*` 复杂能力；`E*` 插件宿主；`F*` 平台运营与收敛。ID 全局唯一，不复用 |
| 优先级 | **P0** 阻塞首屏或下一个提交；**P1** 本阶段内必须完成；**P2** 阶段 B/C；**P3** 后续阶段 |
| 状态 | 待开始 / 进行中 / 阻塞（等外部决策）。当前**无阻塞项**，4 项待确认已全部拍定，见 §5 |
| 负责端 | 后端 / 后端+契约 / 前端 / 运维（本项目不记人名，只记责任端） |
| 预计 | 以「工作单元」计量（≈ 一次可独立提交的改动）或相对周次 `W1`–`W22`；**不写绝对日期** |
| 依赖 | 必须先完成的任务 ID，或必须先定的外部决策 |
| 验收 | 可执行命令或可观察结果，未通过即不算完成 |

完成判定统一附加三条硬要求（不再逐行重复）：

1. `task -d apps/server lint`、`task -d apps/server test` 全绿，前端改动另加 `task -d apps/web lint`。
2. 动了接口形状 → 同一个提交里改 `docs/contracts/api.md` 与两端 `AGENTS.md` 摘要。
3. 一个功能点一个提交，只 commit 不 push。

---

## 1. P0 · 阶段 A 收口（只读真实化，剩 5 条）

现状：`apps/server/internal/server/router.go` 仍有 5 条 `compatGet`（`/api/wecom/messages`、
`/api/knowledge/assets`、`/api/tools/ocr/jobs/current`、`/api/tools/website-opportunities`、
`/api/tools/ai-config`），均返回空结构。

| ID | 任务 | 优先级 | 状态 | 负责端 | 依赖 | 预计 | 备注 | 验收（完成判定） |
|---|---|---|---|---|---|---|---|---|
| A7 | 企微消息 `GET /api/wecom/messages` → `{messages:[{id,summary,status}]}` | P0 | 待开始 | 后端+契约 | 现有 `model.WecomMessage` 与 `ListByTeam` | 1 工作单元 | 可见性从「同团队」改为 `canSeeOwner` | 同团队可见、跨团队不可见、未登录 401、空表返回 `[]`；`WecomMessageRepository` 从 `repository/knowledge_asset.go` 拆到独立文件（当前两个仓储挤在一个文件，违反分层约定）；`compatGet` 计数 5→4 |
| A8 | AI 配置 `GET /api/tools/ai-config` → `{config: AiModelConfig\|null, configs: []}` | P0 | 待开始 | 后端+契约 | 需新建 `model/ai_model_config.go`、`repository/ai_model_config.go` | 1 工作单元 | **只做 GET**，不做 POST/DELETE | 空库返回 `config=null`、`configs=[]`；`api_key` 打码为 `****`+后 4 位并给 `hasApiKey` 布尔；选取顺序 `enabled && apiKey && supportsUseCase` → `supportsUseCase` → 第一条 → `null`；排序 `enabled DESC, updated_at DESC`；他人配置不可见 |
| A9 | OCR 当前任务 `GET /api/tools/ocr/jobs/current` | P0 | 待开始 | 后端+契约 | 无（语义已定，见 §5-4） | 1 工作单元 | **已定：只读**。不再照搬 Node 的「缺失即新建并落库」，GET 不写库 | `fields` 恒为 9 个固定键（company/contact/title/email/whatsapp/wechat/phone/country/city）；无记录时返回 `job=null` 且不产生任何写入；与 Node 的语义差异（旧实现 GET 会落库）写进契约对应小节 |
| A10 | 知识库素材 `GET /api/knowledge/assets` | P0 | 待开始 | 后端+契约 | 需先补只读 `model.Order`/`model.OrderFile` + `repository/order.go` | 1–2 工作单元 | 不能只查表返回空，会静默少显示「关联 N 单」 | `linkedOrders` 与 `linkedOrderCount` 与 Node 一致（来自 `order_files ⋈ orders` 且按订单可见性过滤）；`team_id` 为空或 `all` 时按 `knowledgeAssetTeamId` 反查归属人团队；`published` 过滤；顺手把 `service/dashboard.go` 私有的 `canSeeKnowledgeAsset` 提为共享实现，可清掉契约 6k 登记的一条降级 |
| A11 | 网站商机 `GET /api/tools/website-opportunities` | P0 | 待开始 | 后端+契约 | 60+ 列大表需一次性建模型 | 1 工作单元 | JSON 大块原样透传，不在 Go 里重建 TS 结构 | 主字段与 Node 一致；8 个 JSON 大块（`source_evidence_json`、`extracted_contacts_json`、`contact_enrichment_attempts_json`、`verification_report_json`、`search_report_json`、`scorecard_json`、`invalid_contact_channels_json`、`website_probe_attempts_json`）原样透传；三条降级（`researchRunning` 恒 `false`、跳过 `expireContactEnrichmentAttempt` 写库、跳过 `reloadProspectCandidates`）写进契约 |

**阶段 A 整体收口判定**：`grep -c "compatGet(" apps/server/internal/server/router.go` 为 `0`，
且 `handler/compat.go`、`dto/compat_empty.go` 全部删除；首屏 `refreshAll` 在有数据的库上与 Node 逐字段对拍一致。

---

## 2. P1 · 契约与工程质量

| ID | 任务 | 优先级 | 状态 | 负责端 | 依赖 | 预计 | 备注 | 验收（完成判定） |
|---|---|---|---|---|---|---|---|---|
| Q1 | 契约章节重编号：`## 6i. 提成`→`## 6m`；`## 7. IAM 能力快照`→`## 8`；`## 8` 锚点表→`## 9`；`## 9. 变更流程`→`## 10`；`docs/architecture.md:76` 的「契约正本第 7 节」改为「第 10 节（变更流程）」 | P1 | 待开始 | 后端+契约 | 无 | 1 工作单元（小） | 纯文档，不改代码，便于单独回退 | `grep -n "^## " docs/contracts/api.md` 的顶层编号无重复；`api.md:557` 的「见 6k、6l」、`dashboard.go:22/:569` 的 `6k` 无需改动且仍可解析；无 Go 代码 diff |
| Q2 | 删除兼容层死代码：`handler/compat.go` 中已不再注册路由的 `TradeDocuments`/`DocumentDefaults`/`DocumentAssets`/`Exams` 四个方法，及 `dto/compat_empty.go` 中对应 4 个空 DTO | P1 | 待开始 | 后端 | 无 | 1 工作单元（小） | 这 4 条已由真实 handler 接管，仅剩死代码 | `go build ./... && go test ./internal/...` 绿；`grep -rn "EmptyTradeDocuments\|EmptyDocumentDefaults\|EmptyDocumentAssets\|EmptyExams"` 无命中；staticcheck 无新增告警 |
| Q3 | 清掉 3 条既有 staticcheck U1000：`service/customer_test.go:22` 字段 `activitiesIn`、`service/iam_catalog.go:142` 变量 `platformPermissionCodes`、`service/iam_catalog.go:350` 函数 `sortedKeys` | P1 | 待开始 | 后端 | 无 | 1 工作单元（小） | 实测 3 条，历史记录中的「4 条」已过时 | `staticcheck ./...` 零输出 |

> Q1–Q3 建议与 A7 分开提交，便于单独回退。

---

## 3. P2 · 阶段 B（写操作）与阶段 C（IAM / 审批）

写端点当前为 0 个（除 login/logout）；`/api/v1/*` 全 404。

| ID | 任务 | 优先级 | 状态 | 负责端 | 依赖 | 预计 | 备注 | 验收（完成判定） |
|---|---|---|---|---|---|---|---|---|
| B1 | 写事务骨架：复用 `repository/tx.go` 的 `TxManager`，每写端点包事务 | P2 | 待开始 | 后端 | A 阶段收口 | 1 工作单元 | 所有写端点的前置 | 事务中途失败不落半条数据（回滚用例） |
| B2 | 写端点批次 1：客户 / 供应商 / 线索 / 商机（POST、PATCH、DELETE、批量操作） | P2 | 待开始 | 后端+契约 | B1 | W5–W6 | 按前端页面使用频率排序 | 前端对应页面增删改全部 200 且响应形状与 Node 一致 |
| B3 | 写端点批次 2：订单 / 待办 / 提醒 / 备忘 / 计划任务 / 问题 / 同行 / 案例 | P2 | 待开始 | 后端+契约 | B1 | W7–W9 | 含批量与阶段流转 | 同上 |
| B4 | 唯一约束与外键错误映射：MySQL 1062 → 409/400，外键失败 → 400 | P2 | 待开始 | 后端 | B2 | 1 工作单元 | 落在 `internal/pkg/errs` 或 handler | 冲突/越权返回 409/403，不折叠成 500 |
| B5 | 权限校验下沉：`canSeeOwner` / 数据范围扩成 `internal/pkg/authz` | P2 | 待开始 | 后端 | B2 | 1 工作单元 | 不塞进 handler | 写端点越权用例返回 403；读端点行为不变 |
| B6 | 条件写与幂等：同一请求重放不重复插入 | P2 | 待开始 | 后端 | B2、B3 | 1 工作单元 | 与网关单写入口配套 | 重放用例只产生一条记录 |
| C1 | 成员与组织 `/api/v1/members`、`/organization-units`、成员-组织关系 | P2 | 待开始 | 后端+契约 | A 阶段收口（可提前启动） | W10 | 前端「访问控制」页整页依赖 | 每个端点 200 且形状与前端一致 |
| C2 | 角色与权限 `/api/v1/roles`（clone/disable/permissions）+ 成员-角色分配 | P2 | 待开始 | 后端+契约 | C1 | W11 | 权限点目录复用 `iam_catalog.go` | 角色增删改查与权限勾选全通 |
| C3 | 临时授权与审计 `temporary-grants`、`access-audit-events`、`access/evaluate-preview` | P2 | 待开始 | 后端+契约 | C2 | W12 | 预览必须与真实求值同一函数 | `evaluate-preview` 与真实接口判定一致 |
| C4 | 审批流 `approval-workflows`（草稿/校验/发布）+ `approval-instances` + `approval-tasks`（同意/拒绝/转交/加签/评论/撤回/催办） | P2 | 待开始 | 后端+契约 | C1 | W12–W14 | 状态机显式建模在 `service`，工作量最大 | 草稿→发布→发起→审批→通过/驳回→撤回全链路走通 |
| C5 | IAM 快照三态一致性：`platform` / `iam` / `legacy_compatibility` 与旧表共存 | P2 | 待开始 | 后端 | C1–C4 | 1 工作单元 | 表缺失仍降级、不报错 | 三分支各自可达且不 5xx |

---

## 4. P3 · 阶段 D / E / F

| ID | 任务 | 优先级 | 状态 | 负责端 | 依赖 | 预计 | 备注 | 验收（完成判定） |
|---|---|---|---|---|---|---|---|---|
| D1 | 报表与仪表盘真实聚合（原生 SQL 走 `Raw()`，仅 mysql 档） | P3 | 待开始 | 后端 | B | W12 | 配置校验拒绝 sqlite | 聚合数与 Node 一致 |
| D2 | Excel 导入导出（引入 `excelize`） | P3 | 待开始 | 后端 | B | W13 | 像素级保真需求走独立服务，不进宿主子进程 | 导出文件与 Node 版逐单元格一致 |
| D3 | 文件中心（分块/续传、`Content-Range`） | P3 | 待开始 | 后端 | D2 | W14 | 本地磁盘布局需重写 | 断点续传用例通过 |
| D4 | SSE 推送（`text/event-stream`，绕过裸 JSON 序列化钩子） | P3 | 待开始 | 后端 | B | W15 | 序列化钩子要单独绕开 | 事件顺序与 Node 一致 |
| D5 | 邮件中心（`go-imap` + `go-smtp`） | P3 | 待开始 | 后端 | D6 | W16 | **已定：允许重设计**。`UID/UIDVALIDITY` 增量语义不必与 Node 一致，按 Go 侧更简洁的方案设计并写进契约；接受不做历史增量兼容 | 增量同步不重复不丢；契约登记与 Node 的差异 |
| D6 | `infra/scheduler`（cron），登记进 `apps/server/AGENTS.md` 分层表 | P3 | 待开始 | 后端 | 无 | W12 | GoodJob 有 18 个文件用 `setInterval` | 定时任务有幂等与失败重试；分层表已登记 |
| E1 | `internal/plugin` 宿主：manifest 校验、registry、builder、engine(goja)、node 子进程、bridge、static、sandbox | P3 | 待开始 | 后端 | 无（独立，风险最高） | W8–W11 | 设计正本 `apps/server/docs/plugins.md` | 设计正本的接口全部落地 |
| E2 | 宿主测试：plugins.md 第 14 节 16 条用例全绿 | P3 | 待开始 | 后端 | E1 | W11 | 坏哈希/死循环/越权/热重载回滚 | 16 条全部通过 |
| E3 | `whatsapp` 插件（`runtime: nodejs`） | P3 | 待开始 | 后端 | E2 | W12 | **已定：作为插件实现**，不另拆服务；协议部分保留在 Communication 服务，插件只做桥接 | 启用后行为与 Node 直连一致；禁用后核心不受影响 |
| E4 | `mcp` 插件（`nodejs` 或静态 + 独立 worker） | P3 | 待开始 | 后端 | E2 | W12 | stdio 型需子进程 | 禁用后路由消失（40401） |
| E5 | `ai` / `documents` / `agent-skills` 静态插件 | P3 | 待开始 | 后端 | E2 | W13 | 独立 worker 承载状态机/渲染 | 启用/禁用互不影响；`nodejs` 缺 Node 时 `degraded` 而非启动失败 |
| F1 | `/api/platform/v1/*`：overview / tenants / operators / support-requests / support-sessions / health / audit | P3 | 待开始 | 后端+契约 | C/D/E 基本完成 | W18–W20 | 仅平台管理员身份用到 | 平台管理员页面全通 |
| F2 | 契约收敛：删除不再被前端使用的兼容代码，三处文档同步 | P3 | 待开始 | 后端+契约 | F1 | W21 | 收尾清理 | 契约只剩一套；无 `legacy` 残留 |
| F3 | **GoodJob 退场**：旧 Node 后端停止运行并移出部署，只保留仓库作为历史存档 | P3 | 待开始 | 运维 | F2 | W22 | **总前提：最终只保留 GoWork**；退场后不再有回滚到 Node 的手段，前置条件是 F1/F2 全部验收通过 | 网关与 compose 中不再有 Node 服务；GoWork 独立承载全部流量；GoodJob 仓库保留但不部署 |

---

## 5. 已定决策（原 4 项待确认，2026-12-05 拍定）

这四条已不再是阻塞项，凡与下面冲突的旧描述一律以此为准；`.ai/` 下的计划文件若仍写「待确认」即为过时。

| # | 议题 | 决定 | 影响的任务 |
|---|---|---|---|
| 1 | GoWork 与 GoodJob 的关系 | **GoWork 是 GoodJob 的重构，最终只保留 GoWork。** 不存在长期双活，不为「两套并存」设计任何机制；GoodJob 仅在迁移期作为回滚手段临时运行 | 全局；F3 由「退居二线」升级为「退场」 |
| 2 | 邮件同步语义 | **允许重设计。** `UID/UIDVALIDITY` 增量不必与 Node 逐字一致，按 Go 侧更简洁的方案实现并写进契约，接受不做历史增量兼容 | D5 |
| 3 | WhatsApp 归属 | **作为插件实现。** 不另拆服务；协议部分留在 Communication 服务，`whatsapp` 插件只做桥接（`runtime: nodejs`） | E3 |
| 4 | OCR `GET` 语义 | **改只读，返回 `{job:null}`。** 不照搬 Node「缺失即新建并落库」，GET 不产生任何写入；差异写进契约 | A9 |

**由决策 1 派生的两条推论**（已并入任务表，勿重复问）：

- 不需要「双写灰度」：阶段 B 起按前缀切换，任一时刻只有一个写入口，F3 之后 Node 侧彻底消失。
- 不需要为 Node 保留兼容代码：F2 的收敛范围可以更彻底，契约只留 GoWork 一套。

---

## 6. 清理记录（合并来源与删除项）

本文件由以下分散记录合并而来，合并后原位置不再保留任务条目：

| 原位置 | 原内容 | 处理 |
|---|---|---|
| `.ai/plan/goodjob-migration.md` §3 | 阶段 A–F 任务拆分与验收 | 未完成项全部迁入本文件；该文件仅保留策略、风险、回滚、时间总览等背景 |
| `.ai/memory/02-task-plan.md` | T0–T16 任务单元与状态 | T0–T16 均已完成（对应 `dd25fa9`…`94e2adc`），按「已完成不入清单」删除；剩余 5 条兼容壳改由 A7–A11 承接，编号不再沿用 T 系 |
| `.ai/memory/04-next-phase-candidates.md` | 剩余兼容壳清单、候选排序 | 与 A7–A11 重叠，候选排序废止；该文件降为历史调研记录 |
| `.trae/documents/rebuild-clean-template-and-swap-frontend.md` §3.4 | 「登记后续：建 `docs/TODO.md` 清单」 | 该动作已由本文件完成，原条目作废 |
| `.ai/memory/03-execution-log.md` | 逐条执行流水 | 属历史日志，保留不动；其中「下一模块」类表述不作为待办来源 |

**去重规则**：同一端点只允许出现在一条任务里；跨阶段的同一能力（如「待办写端点」）只在 B3 出现，
不在 A 阶段重复登记。

**已确认删除的过时条目**（勿再翻回）：

- 「29 条首屏 GET 全部为空壳」——已真实化 24 条，仅剩 A7–A11。
- 「仪表盘摘要 / 导入导出任务 / 考试列表待做」——已由 `1659f0e`、`bc252f0`、`4d043d8` 完成。
- 「契约 6k 私有 `canSeeKnowledgeAsset`」——随 A10 提升为共享实现后消失，不再单列。
- 「4 项待确认阻塞 A9/D5/E3」——2026-12-05 已全部拍定，见 §5；不再有阻塞任务。
