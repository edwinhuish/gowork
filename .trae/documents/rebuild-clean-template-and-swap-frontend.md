# 清除模板残留 + 前端整端替换为 GoodJob 原前端

## Context

用户目标：**重构既有 GoodJob 系统**。`gowork` 库（233 张表）就是本系统未来的真实库，不是「别人的库」；脚手架模板自带的示例数据库（biz_note + notes 页面）没有用。

已确认的决策：

1. Note 示例模块整体删除（前后端 + 测试 + 文档）
2. `database.legacy` 字段**删除**——结构不由 gorm 管理由 `auto_migrate=false` 直接表达
3. 种子账号逻辑（`bootstrap/seed.go` + `app.seed_admin_*`）**删除**——账号一律由 gowork 库提供
4. 迁移机制**暂不引入**，等真有新表需求再决定
5. **项目终局**：GoWork 是 GoodJob 的重构，最终只保留 GoWork；GoodJob 仅迁移期作为回滚手段临时运行（待办正本见 `docs/TODO.md` §5）
5. **apps/web 整体替换**为 `/home/edwin/Code/GoodJob/packages/frontend`（GoodJob 原前端），前端怎么跳转保持原样，**由后端适配前端契约**

关键调查结论（决定阶段三的方向）：

- GoodJob 前端：React 19 + Vite 6，dev 端口 **5188**，vite 代理 `/api` → `http://127.0.0.1:4190`（原后端端口）
- 认证是 **cookie session + CSRF**（`gj_csrf` cookie → `x-csrf-token` header，`credentials: same-origin`，401 清登录态），**不是** Bearer JWT——见 `packages/frontend/src/modules/ui.ts:72-105`
- 登录 `POST /api/auth/login` → `{ user, mfaRequired, setupToken, challengeId }`，登录后走 `completeLogin()` → `refreshAll()` 拉 `/api/iam/capabilities` + 几十个业务端点——见 `src/modules/auth.ts:104-132`、`src/modules/dashboard.ts:132-229`
- `User` 模型字段（`src/modules/models.ts:43-80`）：`id/name/email/role/expiresAt/iamRoleNames/iamSource/iamPermissions/teamId/avatar` + 邮件配置扩展，对应 gowork `users` 表的真实列（team_id/avatar/expires_at 等）与 `member_role_assignments`/`member_permission_grants` 表
- 契约正本以 **GoodJob 原后端（GoodJob 仓库 backend）+ 前端 models.ts** 为准，Go 后端逐模块对齐

---

## 阶段一：后端清除模板残留

### 1.1 删除 Note 模块

删除文件：

- `apps/server/internal/model/note.go`、`dto/note.go`、`repository/note.go`、`repository/note_test.go`、`service/note.go`、`handler/note.go`

清理引用（删完 `go build ./cmd/... ./internal/...` 定位残留）：

- `bootstrap/app.go`：`models` 清单去 `&model.Note{}`；去 `noteRepo`/`noteSvc`/`Handlers.Note`
- `server/router.go`：`Handlers` 结构去 `Note` 字段；删 `registerNoteRoutes` 与 `legacy` 参数、`if !legacy` 分支
- 测试清理：`server/access_test.go`（主体是 note 隔离/乐观锁用例——删除或重写为 users 用例）、`repository/tx_test.go`（依赖 NoteRepository——改用 UserRepository 或删）、`repository/integration_test.go`（以 Note 为样本——改用 User 或删）、`pkg/response/response_test.go:67` 的 `/api/v1/notes` 路径改 `/api/v1/users`
- 通用工具随删除移动：`service.Option[T]`（note.go 引用，auth.go 也用——若定义在 note.go 则移到 auth.go 或独立文件）；`dto.PageResult`、`repository.Pagination/Base[T]` 若无其他使用方则一并删除

### 1.2 删除 `database.legacy`

- `config.go`：删 `Legacy` 字段；`Validate` 中 legacy 校验改为 **`seed=true 必须 auto_migrate=true`**（seed 依赖表存在）；其他不变
- `bootstrap/app.go`：连通验证条件从 `cfg.Database.Legacy` 改为 `!cfg.Database.AutoMigrate`（结构不是本服务建的库，启动时真读一次 users）
- `.env` / `.env.example`：删 `DATABASE_LEGACY=true`
- 文档：`apps/server/AGENTS.md` 第 7 节配置表 legacy 行改为 auto_migrate/seed 的关系说明

### 1.3 删除 seed

- 删 `bootstrap/seed.go`；`app.go` 去掉 seed 调用
- `config.go`：删 `App.SeedAdminEmail/SeedAdminPassword` 字段与默认值
- `configs/config.yaml` / `config.sqlite.yaml`：删 `seed` 与 `seed_admin_*`（sqlite 档成为空库启动，文档注明「本地 sqlite 档无账号，登录需自行往 users 表插数据或用 mysql 档」）；`config.mysql.yaml`/`config.postgres.yaml` 删 `seed: false` 行
- `docs/contracts/api.md` 如有 seed 相关表述一并清理

### 1.4 文档同步

- `README.md`：L16 示例模块说明、L458-475「示例模块删除清单」章节改写（模板不再自带示例模块）；快速开始的登录账号描述改口径
- `docs/architecture.md`：L80-84「一次请求」链路示例从 `POST /api/v1/notes` 换成 `POST /api/v1/auth/login`（或阶段三完成后的 `/api/auth/login`）、L124-125 样板说明删除
- `apps/server/AGENTS.md`：L105（按身份隔离资源）、L212（软删除示例引用 model/note.go）等 note 引用改写；「示例模块」相关段落删除

---

## 阶段二：apps/web 整端替换

1. `git rm -r apps/web`；`cp -r /home/edwin/Code/GoodJob/packages/frontend apps/web`（排除 node_modules）
2. 接线（按 README「替换前端」既定步骤）：
   - 补 `apps/web/Taskfile.yml`：`install`（支持 `-- --ci`）/ `dev` / `build` / `lint`（`tsc --noEmit`）/ `clean`；根 Taskfile 的 `includes` 里 `web:` 行核对（任务名不变则不改）
   - dev 端口是 **5188**：`README.md` 快速开始里的 5173 链接改为 5188
   - `vite.config.ts` proxy target 从 `http://127.0.0.1:4190` 改为 `http://127.0.0.1:8080`（README 规则：proxy target 与后端监听端口只改一处，改 proxy）
   - `package.json` name 改掉（避免与原包重名）
3. `.gitignore`：确认新前端的产物目录（dist）被忽略
4. `apps/web/AGENTS.md` 按新工程形状重写（自包含：写清它消费的接口形状、目录结构、命令）——先写骨架，阶段三实现端点后补充

---

## 阶段三：后端适配前端契约——本轮先做「最小可登录闭环」

策略：**前端原样，后端对齐**。以 GoodJob 原后端源码 + 前端 `models.ts` 为契约正本。实现前先读 GoodJob 仓库 backend 的 auth/iam 实现，对齐 cookie 名、响应字段、错误形状。

### 3.1 认证体系改为 cookie session + CSRF

- 会话：JWT 改为 **HttpOnly session cookie**（服务端会话仍存现有 cache；`sessionKeyPrefix` 复用）
- CSRF：中间件签发 `gj_csrf` cookie（非 HttpOnly），写请求校验 `x-csrf-token` header 与 cookie 一致；CORS 中间件改为同源模式（same-origin 下 CORS 基本不需要）
- 路由前缀：新增 `/api` 路由组（`/api/auth/login`、`/api/auth/logout`、`/api/iam/capabilities`、`/api/dashboard/summary` 等）；旧 `/api/v1` 组随阶段一清理后迁移
- 登录：`POST /api/auth/login` 入参 `{email,password}` 不变；响应改为 `{ user, mfaRequired: false }`（不实现 MFA，恒 false），`user` 按 `models.ts:43-80` 的 User 形状输出（camelCase、含 teamId/avatar/role/expiresAt/iam*）
- `auth.go` 的 Login/Logout/Verify 改造 + `auth_test.go` 同步；`dto/auth.go` 响应形状重写
- `docs/contracts/api.md` 重写受影响章节（响应体、鉴权头 → cookie+CSRF、登录时序）

### 3.2 User 模型与 IAM 最小实现

- `model.User` 补齐前端消费的字段映射（列已存在：`team_id`/`avatar`/`expires_at` 等；iam* 字段在响应层组装，不进 model）
- `/api/iam/capabilities`：从 `member_role_assignments` + `member_permission_grants` 读权限快照，返回 `{ snapshot }`（形状对照原后端；这两张表的结构以 gowork 实际列为准）
- 首屏其余端点（`/api/dashboard/summary`、`/api/customers`、`/api/leads`、`/api/todos`、`/api/deals`、`/api/reminders`、`/api/trade-documents` 等）：本轮先返回**空结构体兼容响应**（形状对照前端 models），让前端能进主界面、空数据不报错

### 3.3 验收口径

- `task server:dev -- --db=mysql` 起后端 + `task web:dev` 起前端（5188）
- 浏览器登录 `super@goodjob.com / goodjob123` → 进入主界面，无 401 循环、无白屏；登出回到登录页
- 后端 `task test` / `task lint` 全绿；`docs self-check` 两处 grep 通过

### 3.4 登记后续（不在本轮）

- ~~`docs/TODO.md` 建「逐模块实现 GoodJob 后端契约」清单~~ **已完成**：清单已建立并成为全部 AI 代办任务的唯一正本，见 [`../../docs/TODO.md`](../../docs/TODO.md)。

---

## 执行顺序与提交

1. 阶段一（后端清残留）→ 自检 + 提交
2. 阶段二（前端替换接线）→ `tsc`/dev 起得来 + 提交
3. 阶段三（cookie session + 最小登录闭环）→ 浏览器端到端 + 提交
4. 每个提交内代码与文档同改（AGENTS 铁律）

## 验证方式

- 后端：`task -d apps/server test` / `lint` / `build`；`--db=mysql --once` 冒烟
- 前端：`task -d apps/web lint`（tsc）、`dev` 起服务
- 端到端：浏览器走登录 → 主界面 → 登出（用 chrome-devtools MCP 验证）
