# 架构与跨端约定

这份文档回答「仓库怎么切、两端在哪交接、改一处要连带改什么」。
**它不写任何一端的编码规范**——那些在各自的工程目录里，见下面的文档地图。

## 1. 全景

```
.
├── apps/
│   ├── server/            Go 服务（Fuego + gorm）
│   │   ├── AGENTS.md      后端规范正本
│   │   ├── docs/          端内专项规范（现有：plugins.md 插件体系）
│   │   ├── docker-compose.yml  本端开发容器（postgres / mysql / redis，按需拉起）
│   │   └── gowork.*.sql        演示库 gowork 的 schema / data 导出（容器 initdb 只读挂载）
│   └── web/               GoodJob CRM 前端（React 19 + Vite 6，整体迁自既有工程）
│       └── AGENTS.md      前端规范正本
├── packages/              JS 共享真源工程（pnpm workspace）
│   ├── sdk/               插件侧 SDK 正本包（@edwinhuish/gowork-plugin-sdk，ES + TS 单文件、零依赖；
│   │                        server 端构建副本由其 install 任务从这里同步）
│   └── builtin-plugins/   内置插件源码正本（目录名=插件名；task plugins:build 产出副本到 apps/server/plugins/）
├── docs/
│   ├── architecture.md    本文件：跨端全景
│   └── contracts/api.md   接口协议与错误码正本（两端共用）
├── scripts/               SDK 副本同步（sync-sdk.mjs）、插件第一段构建（build-plugin.mjs）、
│                          发版与发布流水线脚本、迁移对拍（customer-parity.sh）
├── package.json           pnpm workspace 根（packageManager 锁版本；esbuild 等构建工具 devDeps）
├── pnpm-workspace.yaml    workspace 清单：apps/web + packages/*
├── Taskfile.yml           命令总入口：includes 派发各端任务 + 全局命令 + 插件第一段构建
└── VERSION.txt            版本号正本
```

前后端各自有 `Taskfile.yml`（端内任务）；根目录的全局入口是**根 Taskfile**：
`includes` 挂上 `server:` / `web:` 两个命名空间，全局命令 `build` / `lint` / `test` / `fmt` /
`clean` 按任务名派发各端（没有该任务的端被跳过），`install` 负责 pnpm workspace、
后端 Go 依赖与 SDK 副本同步，`release` 走 `scripts/release.sh`。
单端用 `task <端>:<任务>`（如 `task server:dev`）。
本地 `task build` / `task lint` / `task test` / `task fmt`
与 CI 里的编译、vet、单测、gofmt、前端类型检查是同一条链路，不存在「CI 里另有一套命令」。
`apps/` 下每个子项目都是独立工程（可单独拷出、单独构建），依赖方向见下一节。

## 2. 依赖方向：框架 → apps / packages，apps 与 packages 之间只有文件级同步

`apps/` 下每个子项目都是**独立工程**，不是总框架的模块：

```
总框架（根 Taskfile.yml、package.json、pnpm-workspace.yaml、scripts/、.github/workflows/、docs/、VERSION.txt、.gitignore）
   │  允许：框架读取 / 调用 / 引用 apps 与 packages
   │  禁止：apps / packages 反向读取框架的代码、模块、配置
   ▼
apps/server        apps/web        packages/{sdk,builtin-plugins}
      └────✗───────┘  子项目之间禁止 import；apps → packages 只允许
                       构建期文件级同步（SDK 副本、插件产物副本），
                       不是代码 import，pnpm workspace 也不含 Go 端
```

| 方向 | 允许 | 例子 |
|---|---|---|
| 框架 → apps / packages | 是 | 根 `Taskfile.yml` 按任务名派发各端任务（`plugins:build` 调 `scripts/build-plugin.mjs`）；`scripts/build-plugin.mjs` 读 `packages/builtin-plugins/*` 产出到 `apps/server/plugins/`；`scripts/release.sh` 写 `apps/web/package.json` 版本号；文档链接到 `apps/`、`packages/` 内文件 |
| apps → 框架 | 否 | 子项目 import 根目录实现；缺了根 `VERSION.txt` / 根变量就构建失败 |
| apps A → apps B | 否 | 前端 import 后端代码；后端读前端 `package.json` |
| apps → packages | 仅文件级同步 | `scripts/sync-sdk.mjs` 拷 `packages/sdk/index.ts` 为 server 构建副本（缺失即降级）；`builtin-plugins` 构建产物投递 `apps/server/plugins/`（副本随包提交）。禁止 Go import JS 源码 |
| packages A → packages B | 是（pnpm workspace） | `workspace:*` 依赖；这是 JS 生态内部的正常依赖 |

跨端唯一的合法通道是 HTTP + [`contracts/api.md`](contracts/api.md)。文档层面同理：
本文件与 `README.md` 可以链接到 `apps/` 内的文件，`apps/` 下的文档不反过来链接这里。

三条子项目的判据：

- 把这个目录单独拷到别处，`install` 与 `build` 还能跑通（降级可以，报错不行）；
- 子项目的源码、配置里不出现 `../../`（pnpm workspace 的 JS 工程引用 workspace 根的
  node_modules 不算）；
- 子项目的文档里不出现指向目录之外的链接
  （`grep -rn --exclude-dir=node_modules '](\.\./' apps/` 应当无输出）。

细节与「已知软读取」登记表在 [`../AGENTS.md`](../AGENTS.md) 第 3 节，自检命令也在那里。

## 3. 两端的边界

| 边界 | 由谁定义 | 正本位置 |
|---|---|---|
| 接口形状与错误码 | 后端实现、两端共同遵守 | [`contracts/api.md`](contracts/api.md) |
| 字段命名 | 后端 dto 的 json tag，前端照抄 | `apps/server/internal/dto` ↔ `apps/web/src/modules/models.ts` |
| 开发期连通 | Vite 把 `/api` 代理到 `127.0.0.1:8080` | `apps/web/vite.config.ts` |
| 部署期连通 | 网关按 `/api` 前缀转发 | 部署侧（仓库不含网关配置） |

跨越这条边界的改动只有一种：**契约变更**。它必须在同一个提交里闭合 ——
先改契约文档，再改后端，同一个提交里改前端。流程见契约正本第 10 节（变更流程）。

## 4. 一次请求的跨端链路

以一次登录（`POST /api/auth/login`）为例：

1. **前端**：`apps/web/src/modules/auth.ts` 的 `loginWithPassword` → `modules/ui.ts` 的 `api()`
   发 `fetch('/api/auth/login')`，`credentials: 'include'`，写方法带 `x-csrf-token`（取自 `gj_csrf`）。
2. **代理**：开发期 Vite 把 `/api` 转发到 `127.0.0.1:8080`；部署期由网关转发。
3. **中间件**：`RequestID` 生成/透传 `X-Request-ID`，`Recovery` 兜 panic，`AccessLog`
   记结构化日志，`BodyLimit` 给请求体设上限，`RequestTimeout` 给 ctx 加截止时间，
   `Auth` 校验令牌（Bearer 优先、`gj_session` cookie 兜底）、cookie 来源的写方法校验 CSRF，
   并把 `Principal` 写进 context。
4. **后端**：`handler` 绑定并校验 → `service` 做业务校验与事务选择 → `repository` 写库
   （唯一约束冲突由 `infra/database` 的回调统一翻成 409）。
5. **回程**：handler 只返回业务数据，统一序列化器把返回值**原样写成裸 JSON**（无信封）；
   登录时另外下发 `gj_session` / `gj_csrf` 两枚 cookie。
6. **前端**：`api()` 按 HTTP 状态码判断成败，成功直接返回 JSON，失败把 `message` 放进
   `Error.message`；页面按 `err.message` / `err.code`（`TEAM_EXPIRED` / `INVALID_CREDENTIALS`）处理展示。

错误只在两处翻译：后端 service 返回 `errs.*Error`，handler 把它原样 `return` 出去，
统一错误序列化器再折叠成 HTTP 状态码（非业务错误一律 500，真实原因只进日志）；
前端 `api()` 把非 2xx 折成异常。两端都不在业务代码里拼状态码、解析数字错误码。

同一个动作里还会生成 OpenAPI 文档：路由注册时同步写入 spec，`GET /openapi.json` 与
`GET /docs` 可读（仅非 release 环境暴露）。既是给消费方的接口说明，也让「代码改了文档没改」
这种中间状态不存在。

## 5. 分层

- **后端分层**（`handler → service → repository → model`，依赖单向）：
  落点表、硬性约束、存储与配置约定 = [`../apps/server/AGENTS.md`](../apps/server/AGENTS.md)。
- **前端分层**（`modules`（取数与状态）→ 页面组件 → `modules/ui.ts` 的 `api()`）：
  目录职责、取数与错误处理、组件与命名 = [`../apps/web/AGENTS.md`](../apps/web/AGENTS.md)。

分层图与目录职责只写在各自的正本里，本文件不复述——复述就会漂移。
某一端被整体替换（换成别的框架 / 别的工程）时，端级正本要跟着换成新工程的形状，
步骤见 [`../README.md`](../README.md)「替换前端 / 替换后端」。

## 6. 新增一个业务模块的跨端顺序

这是**协作顺序**，不是编码规范；每一步的细则看对应端的正本。

1. 后端 `model`：表结构与索引。
2. 后端 `bootstrap/app.go`：`models` 清单里登记。
3. 后端 `repository` → `dto` → `service` → `handler` → `router`。
4. **契约对齐**：`dto` 定下的字段名同步到 `docs/contracts/api.md` 与两端 `AGENTS.md` 的摘要。
5. 前端 `modules/<域>.ts`（取数与状态）→ 页面组件 → 导航（`modules/navigation.ts`）。
6. 测试：后端至少覆盖 service 的校验分支；前端靠 `tsc` 兜住类型，交互密集的页面再补测试。

账号（`users` 表）就是这条链路的样板：model 定义列映射（不嵌入通用 Base）、
repository 只接 ctx 与 *gorm.DB、service 依赖仓储接口、handler 只做绑定转发。

## 7. 文档地图

| 想知道 | 看 |
|---|---|
| 怎么跑起来、命令、占位替换 | [`../README.md`](../README.md) |
| 怎么把前端 / 后端整端换成别的工程 | [`../README.md`](../README.md)「替换前端 / 替换后端」 |
| 后端怎么改 | [`../apps/server/AGENTS.md`](../apps/server/AGENTS.md) |
| 插件怎么设计、怎么加 | [`../apps/server/docs/plugins.md`](../apps/server/docs/plugins.md) |
| 插件侧 SDK 包（正本与导出清单） | [`../packages/sdk/README.md`](../packages/sdk/README.md) |
| 前端怎么改 | [`../apps/web/AGENTS.md`](../apps/web/AGENTS.md) |
| 接口形状、错误码、分页、鉴权 | [`contracts/api.md`](contracts/api.md) |
| 改哪端、读哪份、命名规则、自治边界 | [`../AGENTS.md`](../AGENTS.md) |
