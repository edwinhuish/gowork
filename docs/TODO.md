# TODO · AI 代办任务清单

> **本文件是全部 AI 代办任务的唯一清单。** 不新增第二份任务表；每完成一项就删掉那一行，
> 全部清空时删掉本文件，并同步三处地图（根 `AGENTS.md` §2、`docs/architecture.md` 文档地图、
> `README.md` 目录树）。
>
> - 任务从哪里来、为什么这样排，属于背景资料，不写在这里；策略与排期讨论在 `.ai/plan/`（本地，不入库）。
> - 一条任务 = 一个可独立提交、可独立验证的单元；多条同类改动请拆行，不要合并成一行「做完某阶段」。
> - 基线：2026-12-05 · A11 完成后（已实现 34 条真实 GET + 2 条 POST；兼容层已删除；业务写端点 0 个）。
> - 进度：**阶段 A/B/C 全部完成**——B2 客户/供应商/线索/商机写端点（契约 5b/5c/6b 节）、B3 待办/计划任务/问题/案例/备忘/同行/提醒/订单写端点（6c–6i 节）、B4 errs 约束映射、B5 权限下沉 authz、B6 幂等重放中间件（4.4 节）、C1 成员与组织（6s）、C2 角色与权限（6t）、C3 临时授权与审计（6u）、C4 审批流（6v）、C5 IAM 快照三态。D6 `infra/scheduler` 定时任务调度器已完成（含提醒规则调度器移植）。E1 `internal/plugin` 插件宿主已完成（manifest/sandbox/registry/builder/engine(goja)/bridge/static/node/host 八个子包 + bootstrap/server/config 装配，设计正本接口已落地；插件路由已整体迁移到 `/x/{id}/*` 统一裁决——public 静态、动作调用、`httpProxy` 插件整段反代三种情况都由宿主在同一前缀下裁决，旧 `/api/x/` 段删除）。E2 宿主测试已完成（plugins.md 第 14 节 16 条用例落测；用例 1 的 ZIP 哈希与用例 16 的双引擎自检随对应欠账补测，见 `apps/server/AGENTS.md` 插件一节）。E3 `whatsapp` 插件骨架已落地（`runtime: nodejs` + `httpProxy: "dynamic"`，功能全在插件侧走 `/x/whatsapp/*`；真实 WhatsApp 协议库未接入，为骨架 + 单测，欠账见 `apps/server/AGENTS.md` 插件一节）。E4 `mcp` 插件骨架已落地（对拍结论：既有系统 MCP 是集成控制面的 `native_mcp` HTTP 端点型连接器而非 stdio 子进程，故选 `nodejs` + `httpProxy: "dynamic"` 独立 worker；health / catalog / rpc 形状已实现，真实 MCP 协议库未接入，欠账见 `apps/server/AGENTS.md` 插件一节）。E5 `ai` / `documents` / `agent-skills` 三个插件骨架已落地（对拍结论：ai 与 documents 有真实状态机/渲染 → `nodejs` + `httpProxy: "dynamic"` 独立 worker，agent-skills 无服务端状态 → 纯静态插件 public/；三插件启用/禁用互不影响、缺 Node 时 nodejs 型 degraded 而非启动失败均有测试；骨架欠账见 `apps/server/AGENTS.md` 插件一节）。F1 平台管理面已完成（`/api/platform/v1/*` 16 条端点全接：overview / tenants 列表·创建·启停·bootstrap-admin / operators / support-requests 列表·申请·审批·start-session / support-sessions 资源读取·终止 / health / audit；门禁查 `platform_operators`→`platform_operator_role_assignments`→`platform_roles`→`platform_role_permissions` 四表，平台身份且持对应权限码；**校验先于门禁、长度按字符数**对齐 Node zod 语义——`len()` 按字节会把中文一刀切错；审计写 `platform_audit_events`。契约 6w 节）。D4 SSE 推送已完成（`internal/infra/sse` 事件总线 + `GET /api/events/stream` 流式端点，绕开裸 JSON 序列化钩子与 RequestTimeout；真实事件源 `todo.created`（提醒规则调度生成待办），其余类别骨架常量登记；**与 Node 差异已拍定并写进契约 8b 节**：全局总线 + 按身份过滤替代 Node 的「一动作一流」，不支持 `Last-Event-ID` 续传）。D2 Excel 导入导出已完成（`internal/infra/excel` excelize 构建器 + `POST /api/customs-documents/export` 文件端点，绕开裸 JSON 序列化钩子；7 个 sheet 逐单元格对拍 Node customs-export.ts，422 缺项校验与 `import_export_jobs` 任务记录同步移植；Node 服务端无真实 xlsx 导入实现，不发明导入端点；高级模板/OCR/预览的像素级保真属独立服务欠账，契约 8c 节登记）。D3 文件中心已完成（`POST /api/files/upload-sessions` 分块上传协议（会话/分片/complete sha256 校验）+ `GET /api/files/:id/content` Range 断点续传下载（206/416/Content-Range），端点走旁路链绕开裸 JSON 序列化钩子与 RequestTimeout；存储布局按 Go 侧内容寻址方案重写（objects/<sha>/ + chunks/<sessionId>/），差异登记在契约 8d.5 节；Node 的 tenant/visibility/版本组/回收站等 M3-M4 列不建、不发明）；D5 邮件中心已完成（`internal/service/mail.go` + `internal/repository/mail.go`：账号设置、IMAP 同步（UID 游标方案：`mail_sync_state` 表 UIDVALIDITY+HighestUID，变化即清空重拉，幂等 upsert，首拉回看 7 天、单夹上限 150 封、正文截 20k）、SMTP 发件落库 + Sent 回写、连通性检查；`insecureTLS` 支持自签证书；增量差异登记在契约 8e 节；端到端测试用内存 imapserver/SMTP 桩）。剩余见 §4（阶段 D/E/F）。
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

## 1. P0 · 阶段 A 收口（只读真实化，已完成）

现状：首屏 GET 全部接真实查询，`router.go` 中 `compatGet` 为 0 条，
`handler/compat.go` 与 `dto/compat_empty.go` 已删除。本节无剩余任务，下一阶段见 §2、§3。

**阶段 A 整体收口判定**：`grep -c "compatGet(" apps/server/internal/server/router.go` 为 `0`，
且 `handler/compat.go`、`dto/compat_empty.go` 全部删除；首屏 `refreshAll` 在有数据的库上与 Node 逐字段对拍一致。

---

## 2. P1 · 契约与工程质量（已完成）

本节无剩余任务。`task -d apps/server lint` 的 staticcheck 零输出。

- Q1 契约章节重编号：`6i. 提成` → `6m`，`## 7. 兼容层` 保持第 7 节，
  IAM 能力快照 / 锚点 / 变更流程顺延为 8 / 9 / 10；`docs/architecture.md` 的
  「契约正本第 7 节」改为「第 10 节（变更流程）」（`fd2f6fe`）。
- Q2 删兼容层死代码：随 A11 一并完成，`handler/compat.go`、`dto/compat_empty.go` 整体删除。
- Q3 清 3 条既有 staticcheck U1000：`customer_test.go` 字段 `activitiesIn`、
  `iam_catalog.go` 变量 `platformPermissionCodes` 与函数 `sortedKeys`。

---

## 3. P2 · 阶段 B（写操作）与阶段 C（IAM / 审批）

写端点已完成客户域 4 条（创建 / PATCH / bulk-delete / activities）；`/api/v1/*` 全 404。
写事务骨架（原 B1）已完成：`repository.TxManager` 已有回滚/提交/嵌套三条用例，
本轮补 `tx_internal_test.go` 证明**跨仓储**共用事务；写端点的固定形状与两条硬约束
（结果经闭包外变量带出、错误不换型）写进 `apps/server/AGENTS.md` 第 3 节。

| ID | 任务 | 优先级 | 状态 | 负责端 | 依赖 | 预计 | 备注 | 验收（完成判定） |
|---|---|---|---|---|---|---|---|---|
| D1 | 报表与仪表盘真实聚合（原生 SQL 走 `Raw()`，仅 mysql 档） | P3 | 待开始 | 后端 | B | W12 | 配置校验拒绝 sqlite | 聚合数与 Node 一致 |
| F2 | 契约收敛：删除不再被前端使用的兼容代码，三处文档同步 | P3 | 待开始 | 后端+契约 | F1 | W21 | 收尾清理 | 契约只剩一套；无 `legacy` 残留 |
| F3 | **GoodJob 退场**：旧 Node 后端停止运行并移出部署，只保留仓库作为历史存档 | P3 | 待开始 | 运维 | F2 | W22 | **总前提：最终只保留 GoWork**；退场后不再有回滚到 Node 的手段，前置条件是 F1/F2 全部验收通过 | 网关与 compose 中不再有 Node 服务；GoWork 独立承载全部流量；GoodJob 仓库保留但不部署 |
| F4 | 线索 `POST /api/leads/{id}/send-email`：依赖出站邮件基础设施（SMTP 通道、模板、发送记录），随 D5 邮件中心一并实现 | P3 | 待开始 | 后端 | D5 | W16+ | Node 端该端点已存在但 GoWork 暂缺；前端未消费，无兼容负担 | 与 D5 一并验收；契约登记发送语义 |

---

## 5. 已定决策（原 4 项待确认，2026-12-05 拍定）

这四条已不再是阻塞项，凡与下面冲突的旧描述一律以此为准；`.ai/` 下的计划文件若仍写「待确认」即为过时。

| # | 议题 | 决定 | 影响的任务 |
|---|---|---|---|
| 1 | GoWork 与 GoodJob 的关系 | **GoWork 是 GoodJob 的重构，最终只保留 GoWork。** 不存在长期双活，不为「两套并存」设计任何机制；GoodJob 仅在迁移期作为回滚手段临时运行 | 全局；F3 由「退居二线」升级为「退场」 |
| 2 | 邮件同步语义 | **允许重设计。** `UID/UIDVALIDITY` 增量不必与 Node 逐字一致，按 Go 侧更简洁的方案实现并写进契约，接受不做历史增量兼容 | D5 |
| 3 | WhatsApp 归属 | **功能完全由 whatsapp 插件提供**（原「协议部分保留在 Communication 服务，插件只做桥接」的决策**作废**）：协议与业务逻辑全部在插件代码里，走 `/x/whatsapp/*`，核心不新增 whatsapp 业务服务 | E3（已完成骨架） |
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

- 「29 条首屏 GET 全部为空壳」——已全部真实化（A7–A11 完成，兼容层已删除）。
- 「仪表盘摘要 / 导入导出任务 / 考试列表待做」——已由 `1659f0e`、`bc252f0`、`4d043d8` 完成。
- 「契约 6k 私有 `canSeeKnowledgeAsset`」——随 A10 提升为共享实现后消失，不再单列。
- 「4 项待确认阻塞 A9/D5/E3」——2026-12-05 已全部拍定，见 §5；不再有阻塞任务。
