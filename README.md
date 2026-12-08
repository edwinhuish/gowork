# 项目名

Go 后端 + React 管理端的 monorepo 模板：分层清晰、零依赖即可启动、
存储与缓存可配置切换，命令入口由 Taskfile（全局派发）+ 各端 Taskfile 共同承担。

**这份 README 讲怎么跑起来**；编码规范按端分家，改哪端读哪份：

| 你改的是 | 先读 |
|---|---|
| 后端 | [`apps/server/AGENTS.md`](apps/server/AGENTS.md) |
| 后端插件体系 | [`apps/server/docs/plugins.md`](apps/server/docs/plugins.md) |
| 插件侧 SDK 包 | [`packages/sdk/README.md`](packages/sdk/README.md) |
| 前端 | [`apps/web/AGENTS.md`](apps/web/AGENTS.md) |
| 接口字段 / 错误码（跨端） | [`docs/contracts/api.md`](docs/contracts/api.md) |
| 想看全局 | [`docs/architecture.md`](docs/architecture.md) 与 [`AGENTS.md`](AGENTS.md) |

## 开始用这个模板

这是一个 GitHub template repository，三种起步方式选一种：

| 方式 | 做法 | 结果 |
|---|---|---|
| 网页 | 仓库页点 **Use this template → Create a new repository** | 新仓库，历史从一次提交开始 |
| `gh` | `gh repo create <你的项目> --template edwinhuish/go-app-template --public --clone` | 同上，本地已 clone 好 |
| 直接 clone | `git clone https://github.com/edwinhuish/go-app-template <你的项目>` | 保留模板的完整提交历史 |

拿到之后第一件事是把占位名换掉，清单见 [「占位内容」](#占位内容替换清单)。

## 前置

| 依赖 | 版本 | 说明 |
|---|---|---|
| Go | ≥ 1.26 | 见 `apps/server/go.mod` |
| Node | ≥ 20 | 前端与内置插件第一段构建 |
| pnpm | ≥ 9 | 版本锁在根 `package.json` 的 `packageManager`（workspace） |
| `task` | 任意近期版本 | 安装方式见文末 |

```bash
corepack enable pnpm        # 之后 pnpm 按 packageManager 自动取对应版本
```

## 快速开始

```bash
task install                  # 装依赖（pnpm workspace + Go mod + SDK 副本同步）
go install github.com/air-verse/air@v1.67.4   # 一次性：装后端热重载工具 air（不进 go.mod）
task server:dev               # 后端 :8080（air 热重载）—— 另开一个终端再跑 task web:dev
```

`task server:dev` 默认 **SQLite + 内存缓存**，零外部依赖、不需要 Docker。要连演示库
`gowork`（MySQL，GoodJob 既有库的真实导出，233 张表）用 `task server:dev -- --db=mysql`：
它会先用 `apps/server/docker-compose.yml` 拉起 mysql 与 redis 容器；只用 PostgreSQL
时用 `task server:dev -- --db=pg`。

根目录的命令入口是 **Taskfile**（全局派发）：

- **所有端**：`task install` / `build` / `lint` / `test` / `fmt` / `clean` / `release`，
  插件第一段构建挂在 `task build` 前面（`plugins:build`）。
- **单个端**：`task server:build`、`task web:dev` —— 任务名里带子项目名，参数原样透传。

打开 <http://127.0.0.1:5188>，登录账号来自 `users` 表：SQLite 档是全新空库、没有任何账号
（自行往 users 表插一行，或改用 `--db=mysql` 连 gowork 演示库）；演示库档用 GoodJob
开发环境的既有账号，口令与 GoodJob 开发库一致。演示库是既有结构，`auto_migrate: false`：
**不建表**，表结构与数据都按 `apps/server/gowork.schema.sql` / `gowork.data.sql` 初始化。

服务启动时读工作目录下的 `apps/server/.env`（godotenv，不存在则跳过），其值覆盖
`configs/config.yaml` 的同名字段（变量名 = yaml 路径大写，`DATABASE_DRIVER`、`JWT_SECRET`…，
详见「存储」一节）。`config.yaml` 本身是本地副本（已在 `.gitignore` 里）；
换机器只要端口、账号不同就改这份或 `.env`，不改入库模板。建表开关只有 `auto_migrate` 一个：
只有它为 true 时启动才同步表结构；连接既有库必须保持 false。

想推倒重来（重建演示库：数据目录清空后容器会重新执行两份 sql）：

```bash
task server:dev -- --down         # 停容器
rm -rf apps/server/.docker-data/mysql   # 删掉 bind mount 的数据目录
```

卷删掉后下次 `task server:dev` 会重新执行 `gowork.schema.sql` 与 `gowork.data.sql`，
回到初始的演示数据。

## 目录结构

```
.
├── apps/
│   ├── server/                   Go 服务
│   │   ├── AGENTS.md             后端规范正本（只此一份）
│   │   ├── cmd/server/           入口：解析参数 → 装配 → 启停
│   │   ├── configs/              配置模板（config.yaml 本地副本 / sqlite / mysql / postgres）
│   │   ├── internal/
│   │   │   ├── bootstrap/        依赖装配
│   │   │   ├── config/           配置加载（godotenv 读 .env、viper 读 yaml、环境变量覆盖）、默认值、校验
│   │   │   ├── dto/              请求/响应契约（不依赖 model）
│   │   │   ├── handler/          HTTP 适配层
│   │   │   ├── infra/            database / cache / logger
│   │   │   ├── model/            表结构
│   │   │   ├── pkg/              errs / response / dialect / role（叶子依赖）
│   │   │   ├── plugin/           插件宿主（manifest / registry / builder / engine / sdk / node / bridge / static / sandbox）
│   │   │   ├── repository/       数据访问（接口 + gorm 实现）
│   │   │   ├── server/           Fuego 引擎、路由表、middleware、OpenAPI 生成
│   │   │   └── service/          业务规则、事务、模型↔契约互转
│   │   ├── docker-compose.yml    本端开发容器（postgres / mysql / redis，按需拉起）
│   │   ├── gowork.schema.sql     演示库结构导出（mysql 容器 initdb 只读挂载）
│   │   ├── gowork.data.sql       演示库数据导出（同上）
│   │   ├── docs/plugins.md       插件体系设计（manifest、runtime、权限、public 静态路由）
│   │   ├── .air.toml             热重载配置
│   │   ├── Dockerfile            多阶段构建
│   │   ├── Taskfile.yml          后端任务（install/dev/build/test/lint/fmt/clean）
│   │   └── scripts/dev.sh        dev 任务背后的开发脚本（容器起停、air）
│   └── web/                      GoodJob CRM 前端（React 19 + Vite 6，从既有工程整体迁入）
│       ├── AGENTS.md             前端规范正本（只此一份；含取数与认证契约要点）
│       ├── src/{modules,integrations,tests}   业务模块、集成中心、自测与 e2e
│       └── Taskfile.yml          前端任务（install/dev/build/lint/clean）
├── packages/                     JS 共享真源工程（pnpm workspace；apps/server 的文件级同步来源）
│   ├── sdk/                      插件侧 SDK 正本包（@edwinhuish/gowork-plugin-sdk，ES + TS 单文件、零依赖）
│   └── builtin-plugins/          内置插件源码正本（ai/documents/mcp/whatsapp，目录名=插件名；
│                                 task plugins:build → 产物副本投递 apps/server/plugins/<name>/，随包提交）
├── AGENTS.md                    规范索引：改哪端读哪份 + 命名与维护规则
├── docs/
│   ├── architecture.md          跨端全景（不写单端规范）
│   └── contracts/api.md         接口协议与错误码正本（两端共用）
├── .github/workflows/
│   ├── ci.yml                   提交即跑的检查（编译、vet + staticcheck、gofmt、-race 单测、前端类型检查、文档自检）
│   └── release.yml              发版流水线（tag 触发：编译、打包、发 Release、推镜像）
├── scripts/
│   ├── task-entry.sh            全局入口：把全局命令派发到 apps/ 下所有子项目
│   ├── sync-sdk.mjs             插件 SDK 副本同步：packages/sdk/index.ts → apps/server/internal/plugin/sdk/sdk.ts
│   ├── build-plugin.mjs         内置插件第一段构建：builtin-plugins/* → apps/server/plugins/<name>/
│   ├── release.sh               本地发版：改版本号 → 提交 → 打 tag → 推送
│   ├── release-version.sh       解析本次发布的版本号（流水线用）
│   ├── release-previous-tag.sh  查找上一个版本标签（流水线用）
│   ├── release-notes.sh         生成 Release 正文（流水线用）
│   ├── customer-parity.sh       客户列表对拍：同一请求分别打 Node 与 Go，深比较 JSON
│   ├── lead-parity.sh           线索列表对拍：未回收 / 回收站两个分支分别深比较
│   ├── deal-parity.sh           商机列表对拍：deals 与 events 均按 id 排序后深比较
│   ├── todo-parity.sh           待办列表对拍：按 id 排序后深比较
│   ├── memo-parity.sh           备忘列表对拍：--trash 切换回收站，按 id 排序后深比较
│   ├── plan-task-parity.sh      计划任务对拍：按 id 排序后深比较
│   ├── plan-template-parity.sh  计划模板对拍：按 id 排序后深比较
│   ├── reminder-parity.sh       提醒列表对拍：按 id 排序后深比较（含可省略键）
│   ├── peers-parity.sh          同行/竞争/案例三端点对拍：含 peers 两个 scope 与三个计数
│   └── prospect-assignees-parity.sh  公海负责人下拉对拍：按 id 排序后深比较四字段
├── package.json                 pnpm workspace 根（packageManager 锁版本；esbuild 等构建工具 devDeps）
├── pnpm-workspace.yaml          workspace 清单：apps/web + packages/*
├── Taskfile.yml                 命令总入口：全局命令派发各端任务与插件构建；发版走 scripts/release.sh
└── VERSION.txt                  版本号正本
```

规范按端存放：`apps/server/AGENTS.md` 与 `apps/web/AGENTS.md` 各管一端，且**各自自包含**
——不链接根目录或其他子项目的文档，需要的接口形状就写在自己文件里；根目录的
[`AGENTS.md`](AGENTS.md) 只是索引。引用方向单向：根目录文档可以指向 `apps/`，反之不行。
两端共用的接口协议在 [`docs/contracts/api.md`](docs/contracts/api.md) 定稿（评审基准），
端级文档各留一份必要摘要，改契约时三处一起改。

## 存储：默认 SQLite，演示库一键切换

开发默认 **SQLite + 内存缓存**，零外部依赖即可启动；要连 GoodJob 既有结构的演示库
`gowork`（233 张表、真实行数据）用 `--db=mysql` 一键拉起。结构与数据是
`apps/server/gowork.schema.sql` / `gowork.data.sql`，首次创建容器时
由 MySQL 的 initdb 自动执行。`configs/config.yaml` 是本地副本（已在 `.gitignore` 里），
换机器改端口/账号只改这一份。

| 想跑的组合 | 执行 |
|---|---|
| SQLite + 内存缓存（默认） | `task dev`，或只起后端 `task server:dev` |
| MySQL 演示库 + Redis | `task server:dev -- --db=mysql`（自动拉起 mysql 与 redis 容器） |
| PostgreSQL + Redis | `task server:dev -- --db=pg`（容器由这条命令自己拉起） |
| 跑一次就退、不热重载 | `task server:dev -- --once` |
| 停掉上面拉起的容器 | `task server:dev -- --down`（数据卷保留） |

容器属于**后端自己的开发环境**：编排文件在 `apps/server/docker-compose.yml`，
由后端 `dev`（`--db=mysql` / `--db=pg`）负责启动，根目录不再有统一的 `infra:up` / `infra:down`
——哪个端需要什么容器，由那个端的 dev 命令自己管。演示库的 `gowork.*.sql` 只读挂载给容器，
宿主上的文件不会被导入过程改动。

切换只改配置，不改代码。也可以用环境变量整段覆盖：

```bash
DATABASE_DRIVER=postgres DATABASE_HOST=127.0.0.1 DATABASE_USER=app \
DATABASE_PASSWORD=app DATABASE_NAME=app \
CACHE_DRIVER=redis CACHE_REDIS_ADDR=127.0.0.1:6379 \
task -d apps/server run
```

优先级：**配置文件 < `.env` < 进程环境变量**。服务启动时先由 godotenv 读工作目录下的
`apps/server/.env`（不存在则跳过，它也不覆盖进程里已有的变量），再由 viper 读配置文件，
环境变量逐项覆盖。变量名由 yaml 路径推导（不需要登记）：层级与键名统一换下划线、全大写、
无前缀，`app` 段自然带出 `APP_`——`http.addr` → `HTTP_ADDR`、`database.dsn` → `DATABASE_DSN`、
`http.idempotency_ttl` → `HTTP_IDEMPOTENCY_TTL`、
`cache.memory.save_interval` → `CACHE_MEMORY_SAVE_INTERVAL`、`app.env` → `APP_ENV`。

配置结构体里的每个叶子字段都能覆盖，不必先在 yaml 里写出来；列表用逗号分隔，空值视为未设置，
取值非法会拒绝启动。`jwt.expire` 在环境变量里还接受时长写法（`JWT_EXPIRE=24h`）。
`app.name` 自己不能用环境变量改。模板：`configs/config.sqlite.yaml` / `config.mysql.yaml` /
`config.postgres.yaml`，生产配置走环境变量注入，不入库。

## 命令

入口有两层：**Taskfile**（习惯入口与发版）与各端自己的任务定义。
`--` 之后的参数原样透传给目标端。

**单个端** —— Taskfile 习惯入口（根 `includes` 直接转发那一端）：

| 命令 | 作用 |
|---|---|
| `task server:build` | 只构建后端 |
| `task server:test -- -run TestLogin` | 只跑后端测试 |
| `task server:dev -- --db=pg --once` | 只起后端，开关直达后端 |
| `task web:lint` | 只检查前端 |
| `task server:help` | 列出后端自己的任务（等价于 `cd apps/server && task`） |

**所有端** —— 全局命令（Taskfile 派发）：

| 命令 | 作用 | 参数 |
|---|---|---|
| `task install` | 装依赖（pnpm workspace + Go mod + SDK 副本同步） | `--ci`：严格按锁文件 |
| `task build` | 构建所有产物（插件第一段 → 后端二进制 + 前端静态产物） | 原样转给各子项目 |
| `task clean` | 清理所有构建产物 | 原样转给各子项目 |
| `task lint` | 检查所有子项目（格式化是 `task fmt`，不顺手做） | 原样转给各子项目 |
| `task fmt` | 格式化所有子项目代码 | 原样转给各子项目 |
| `task test` | 运行所有子项目测试 | 原样转给各子项目 |
| `task plugins:build` | 构建内置插件第一段产物（`scripts/build-plugin.mjs` 遍历 `packages/builtin-plugins/*`，投递 `apps/server/plugins/`） | 可接插件名列表；缺省全部 |
| `task release` | 发版：改版本号 → 提交打 tag → 问是否推送 | `--version=` / `--remote=` / `--push=` / `--dry-run`，其余原样转给各子项目的 `release` |

忘了有哪些命令就跑 `task help`（不带任何任务名也一样）。
`task help` 列出全部任务。

### 参数：`--` 之后原样往下传

规则只有两条：

1. **子项目名不进参数，它写在任务名里**（`task server:build`）。于是裸词（`TestLogin`、
   `1.2.3`、`dist`）只有一个身份：业务参数，不存在「这到底是 app 还是值」。
2. **`--` 之后的参数一个不改地转给子项目**：根不校验、不过滤、不重排、不猜含义，也不因为
   「没见过这个开关」报错。它们可能就是给旁边那个子项目的——认不认识、要不要用，由各端自己
   决定（不认识的一律忽略）。

```bash
task install -- --ci                      # 所有端，严格按锁文件
task server:install -- --ci              # 只装后端，严格模式
task server:dev -- --db=pg --once        # 只起后端，换 PostgreSQL 跑一次
task web:lint                        # 只检查前端
task test -- -run TestLogin               # 所有端的 test；只有后端有 test，参数照样到
task release -- 1.2.3 --dry-run          # 发版：第一个裸词是版本号
```

`release` 的取值也可以走环境变量：`VERSION=1.3.0 REMOTE=origin PUSH=false DRY_RUN=true task release`（CI 走这条通道）。

### 新增一个子项目

1. **JS 工程**（进 workspace）：建 `packages/<名字>/`（或 `apps/web` 级的应用），带
   `package.json`。pnpm workspace 通配 `packages/*` 自动收编。
2. **Go 端**：`apps/server` 不进 pnpm workspace，日常任务在 `apps/server/Taskfile.yml`。
3. **内置插件**：在 `packages/builtin-plugins/` 下建子目录（`index.ts` + `plugin.json`，
   目录名 = 插件名），跑 `task plugins:build` 即出产物副本——零配置增量。
4. **接进全局命令**：在根 `Taskfile.yml` 的 `includes` 加一行（`<名字>: ./apps/<名字>/Taskfile.yml`），
   然后那个端按需定义 `install` / `build` / `dev` / `lint` / `fmt` / `clean` / `test`
   任务名，全局命令就会派发到它。

## 发版

版本号正本是仓库根目录的 `VERSION.txt`（一行数字），`apps/web/package.json` 的 `version`
跟着一起改。产物不读这个文件，而是**构建期注进去** —— 二进制要能在任何目录自证：

```
app-server 0.1.0
  commit: 7b2b231
  built:  2026-11-06T10:18:49Z
  go:     go1.27.3
```

上面是**示例输出**：`go:` 那一行是构建时的工具链版本，不是这个仓库的最低要求（最低要求见前面的前置表）。

| 优先级 | 来源 | 用在哪 |
|---|---|---|
| 1（最高） | `-X main.version=…` 链接参数 | 发布流水线把 tag 名注进去；`docker build --build-arg VERSION=` 也走这条 |
| 2 | `cd apps/server && go build -ldflags "-X main.version=1.2.3" ...` | 本地试打某个号 |
| 3 | 根目录 `VERSION.txt` | `scripts/release.sh` 与 CI 构建没显式给号时的缺省值 |
| 4（兜底） | 代码里的 `"dev"` | 裸 `go build` / air 热重载不带 ldflags，一眼看出不是发布产物 |

```bash
task release                                  # 回车 = 当前版本 +1 patch，也可以敲 1.3.0
task release -- 1.3.0                         # 指定版本号（第一个裸词就是版本号）
task release -- 1.3.0 --push=false            # 只做本地部分（提交 + tag）
task release -- --dry-run                     # 只打印将要发生什么
```

版本号写在 `--` 之后（第一个裸词），也可以 `--version=1.3.0` 显式给；
其余取值一律 `--key=value`：`--remote=origin`、`--push=false`、`--dry-run`。
环境变量通道 `VERSION=1.3.0 REMOTE=origin PUSH=false DRY_RUN=true task release` 同样可用，
CI 走的就是它；两者都设时以命令行上的为准。

### 发布流水线

`task release` 负责本地这一半（改版本号、提交、打 tag、
问是否推送）；**tag 推上去之后由
[`.github/workflows/release.yml`](.github/workflows/release.yml) 接管**：

| 触发 | 说明 |
|---|---|
| 推送 `v1.2.3` 或 `1.2.3` 形式的 tag | 走完整流程 |
| Actions 里手动 Run workflow，填 `version` | 同上；留空 = 按仓库最新 tag 重发一次 |

四组 job，逻辑都在 `scripts/` 下，工作流只按顺序调用：

| job | 做什么 | 用到的脚本 |
|---|---|---|
| `build` | 交叉编译 5 个目标（windows x64、linux amd64/arm64、darwin amd64/arm64），版本号、提交、构建时间经 `-X` 注入；**不含 windows/386**，SQLite 驱动没有 386 实现，收了只会每次发版都红一次 | `release-version.sh` |
| `web` | 按锁文件装依赖、打包前端静态产物 | — |
| `release` | 汇总产物 + `checksums.txt`，按上一个标签生成变更日志，发 GitHub Release | `release-version.sh`、`release-previous-tag.sh`、`release-notes.sh` |
| `docker` | 构建 `linux/amd64,linux/arm64` 镜像并推送到 GHCR（`ghcr.io/<owner>/<repo>`） | `release-version.sh` |

三个脚本都能本地直接跑（不设 `GITHUB_OUTPUT` 时结果打到标准输出，提示信息走标准错误），
排查流水线时不必推 tag：

```bash
scripts/release-version.sh --tag v1.3.0        # -> version=1.3.0 / tag=v1.3.0 / commit / build_time
scripts/release-previous-tag.sh --minor v1.3.0 # -> previous_tag=v1.2.0（首次发版为空）
scripts/release-notes.sh v1.3.0 v1.2.0         # 第二个参数留空 = 首次发版，写出 release-notes.md
```

### 迁移对拍

从 Node 系统往本服务搬接口时，用它验证「同一请求两边返回的 JSON 一致」：

```bash
# 两边各起服务、各拿一个同权限账号的令牌
NODE_BASE_URL=http://127.0.0.1:3100 GO_BASE_URL=http://127.0.0.1:8080 \
  PARITY_TOKEN=<token> scripts/customer-parity.sh

scripts/customer-parity.sh --dry-run            # 只查连通性与鉴权，不比较
scripts/customer-parity.sh --scope mine --go http://127.0.0.1:8080 --node http://127.0.0.1:3100

# 线索列表：缺省比「未回收」与「回收站」两个分支
PARITY_TOKEN=<token> scripts/lead-parity.sh
scripts/lead-parity.sh --variant trash          # 只比回收站

# 商机列表：deals 与 events 两段都按 id 排序后逐字段比较
PARITY_TOKEN=<token> scripts/deal-parity.sh

# 待办列表：按 id 排序后逐字段比较（两边须用同一个用户的令牌，否则可见集合本就不同）
PARITY_TOKEN=<token> scripts/todo-parity.sh

# 备忘列表：缺省比「未回收」，--trash 比回收站
PARITY_TOKEN=<token> scripts/memo-parity.sh
scripts/memo-parity.sh --trash                  # 只比回收站

# 计划任务：按 id 排序后逐字段比较（只看本人，两边须用同一个用户的令牌）
PARITY_TOKEN=<token> scripts/plan-task-parity.sh

# 计划模板：按 id 排序后逐字段比较（只看本人，两边须用同一个用户的令牌）
PARITY_TOKEN=<token> scripts/plan-template-parity.sh

# 提醒列表：按 id 排序后逐字段比较（canSeeOwner 依身份，两边须用同一个用户的令牌）
PARITY_TOKEN=<token> scripts/reminder-parity.sh

# 同行池 / 竞争对手 / 案例：一次比四个请求
# （peers?scope=mine、peers?scope=shared、competitors、case-studies）
PARITY_TOKEN=<token> scripts/peers-parity.sh

scripts/peers-parity.sh --only peers-shared    # 只比共享池

PARITY_TOKEN=<token> scripts/prospect-assignees-parity.sh
```

依赖 `curl` 与 `jq`；退出码 `0` 一致、`1` 有差异、`2` 用法或环境问题。
客户列表比较时忽略 `updatedAt`、按客户 id 排序；`pendingIntelligence` 展示字段的已知缺失单独汇报、不判红。
线索列表按线索 id 排序、逐字段比对（线索无派生字段，出现差异即为真差异）。
商机列表的 `deals` 与 `events` 都按 id 排序、逐字段比对；排序只为抵消 Node `SELECT *` 的无序，不忽略任何字段。
待办列表按 id 排序、逐字段比对；待办只看本人，两边须用同一个用户的令牌。
备忘列表按 id 排序、逐字段比对；备忘序列化每个键恒存在（空值为空串），只看本人，两边须用同一个用户的令牌。
计划任务列表按 id 排序、逐字段比对；只看本人，两边须用同一个用户的令牌。
计划模板列表按 id 排序、逐字段比对；序列化口径同备忘（每个键恒存在），只看本人，
两边须用同一个用户的令牌。
同行/竞争/案例一次跑四个请求，列表按 id 排序后逐字段比对，`peers` 的三个计数一起比
（计数与列表同源，列表对但计数错同样判红）；可见性走 `canSeeOwner`，两边须用同一个用户的令牌。
公海负责人下拉按 id 排序后逐字段比对（`id`/`name`/`role`/`teamId`）；权限（`lead.assign`）与
团队过滤都以调用者身份为准，两边须用同一个用户的令牌。

## 替换前端 / 替换后端

`apps/` 下的每个子项目都是**独立工程**：它不 import 另一个子项目的代码，也不 import
总框架的代码或配置。所以替换一端 = 换掉一个目录 + 改几处框架侧的接线，**另一端的代码零改动**。

接线只有四处，先记住它们，后面每节都会回到这张表：

| 接线点 | 谁来改 | 为什么 |
|---|---|---|
| `apps/<端>/Taskfile.yml` 的**任务名** | 子项目 | 根 Taskfile 按任务名派发（见各节清单），名字不对就被跳过 |
| `scripts/release.sh` 的 `PKG_FILE` | 总框架 | 发版时同步前端 `package.json` 的 `version` |
| 端口与接口契约 | 两端各自 | 前端 `vite.config.ts` 的代理目标 ↔ 后端监听端口；契约见 [`docs/contracts/api.md`](docs/contracts/api.md) |

框架侧接线靠根 `Taskfile.yml` 的 `includes`：`server:` / `web:` 两个命名空间指向 `apps/` 下的
目录，全局命令（`task build` 等）按任务名派发到各端。所以换掉整个工程、或改名成
`apps/<新名字>` 时，只要根 Taskfile 的 `includes` 路径与任务名还对得上，`task build / lint / test`
立刻接上。

### 替换前端

**步骤**

1. 移走旧工程：`git rm -r apps/web`（想留后路就先 `git mv apps/web apps/web.old`）。
2. 把新前端工程**拷成 `apps/web`**（`cp -r` / `git clone` 到该路径）。换名成别的目录名也可以，
   但要同步改 `scripts/release.sh` 的 `PKG_FILE`、以及两份 `AGENTS.md` 与本文的路径引用。
3. 补 `apps/web/Taskfile.yml`，任务名对上根 Taskfile 的派发入口（定义哪个就跑哪个）：

  | 任务 | 根里由谁调用 |
  |---|---|
  | `build` | `task build`（派发各端同名任务） |
  | `lint` / `test` | `task lint` / `task test` |
  | `install` / `dev` / `clean` / `fmt` | 单端 `task web:<任务>` |

4. 调整下列配置（**只在新前端自己的目录里改**）：

   | 配置项 | 位置 | 改什么 |
   |---|---|---|
   | 包名、包管理器、版本字段 | `package.json` 的 `name` / `packageManager` / `version` | 包名换成自己的；`version` 字段**必须保留**，`scripts/release.sh` 靠它同步发版号 |
   | 脚本名 | `package.json` 的 `scripts` | 保证 `dev` / `build` / `typecheck` 脚本存在（Taskfile 任务转调它们） |
   | 开发端口 | `package.json` 的 `dev` 脚本 | 本工程固定 5188（`--port 5188`），本文与代理都引用它；改了就同步本文 |
   | 接口代理 | `vite.config.ts` 的 `server.proxy['/api'].target` | 指向后端实际端口（默认 `http://127.0.0.1:8080`） |
   | 接口形状与 CSRF | `src/modules/ui.ts`（请求封装）、`src/modules/models.ts`（类型） | 与 [`docs/contracts/api.md`](docs/contracts/api.md) 对齐；认证走 cookie + CSRF，不是 Bearer 令牌 |
   | 路径别名 | `tsconfig.json` 的 `paths` + `vite.config.ts` 的 `resolve.alias` | 两处必须同时改：`tsc` 只读 `tsconfig`，`vite` 只读自己的 alias |

5. 生效：`task install`（首次会生成锁文件，**把锁文件提交上去**）→ `task web:dev` 打开
   <http://127.0.0.1:5188> → `task web:lint` 与 `task build` 通过。

**后端不需要改**，除非新前端换了端口（那就改后端 `configs/config.yaml` 的监听端口，或改
Vite 的 proxy target，二选一，不要两边都改）。

### 替换后端

**步骤**

1. 移走旧服务：`git rm -r apps/server`（或 `git mv` 到 `apps/server.old`）。
2. 把新服务拷成 `apps/server`。换目录名要同步本文与 `docs/architecture.md` 里的路径引用，
   以及新工程自己的 `.gitignore`（现有的后端在自己的 `.gitignore` 里忽略 `configs/config.yaml`
   与 `.env`，前者是从模板复制出来的本机副本，后者是本机环境变量）。
   新工程要额外容器时，把自己的 compose 文件放在自己的目录里，由自己的 `dev` 负责拉起
   （现有后端就是这样做的：`apps/server/docker-compose.yml`）。
3. 补 `apps/server/Taskfile.yml`，任务名对上根 Taskfile 的派发入口：

   | 任务 | 根里由谁调用 |
   |---|---|
   | `build` | `task build` |
   | `test` | `task test` |
   | `lint` | `task lint` |
   | `install` / `fmt` / `clean` | `task install` / `task fmt` / `task clean` |
   | `dev` | `task server:dev`（开关走参数透传，如 `-- --db=pg`） |

4. 调整下列配置（只在新服务自己的目录里改）：

   | 配置项 | 位置 | 改什么 |
   |---|---|---|
   | 监听端口 | `configs/config*.yaml` | 与前端 `vite.config.ts` 的 proxy target 对上，默认 8080 |
   | 环境变量前缀 | `internal/config`（或新框架的对应位置） | 换了前缀要同步本文「存储」一节的环境变量示例与 `apps/server/AGENTS.md` 第 7 节（配置与密钥） |
   | 配置文件位置与文件名 | `configs/config.yaml` 等 | 本文、`.gitignore` 的 `configs/config.yaml`、`scripts/dev.sh` 的 `CONFIG_FILE` 都引用这个路径，换名要一起改 |
   | 数据目录 | `data/` | 缓存快照与插件目录落在这里，`.gitignore` 已忽略同名的 `data/` |
   | 二进制名 | `Taskfile.yml` 的 build 任务、`Dockerfile`、`.github/workflows/release.yml` 的 `APP_NAME` | 本文 `-version` 示例与 `docker build` 引用它 |
   | 热重载配置 | `.air.toml` 与 `scripts/dev.sh` | `dev` 任务走 `air -c .air.toml`；新工程不用 air 就改 `scripts/dev.sh`，别让 dev 任务直接挂掉 |
   | 接口契约 | 响应体、错误码、分页、鉴权头 | 必须满足 [`docs/contracts/api.md`](docs/contracts/api.md)。新服务自带另一套形状就是契约变更：先改契约，再改前端 |
   | 版本号来源 | CI 的 ldflags | 框架约定根目录 `VERSION.txt` 是正本，构建期用 `-X` 注入；独立使用（读不到 `VERSION.txt`）时必须能退化成 `dev`，不能报错 |

5. 生效：`task install` → `task server:dev -- --once`（单次启动，确认能连库、能起来）→
   `task test`、`task lint`、`task build` 全绿。

**前端不需要改**，除非新后端换了端口或改了契约形状。

### 替换之后

- **改那一端的规范**：`apps/server/AGENTS.md` / `apps/web/AGENTS.md` 是那一端的规范正本，
  旧的是 Fuego + gorm 分层、React + antd 约定；新工程换了框架，就把这份文件改成新工程的形状。
  留着过时的正本比没有更糟——AI 会照着它改。
  改的时候保持**自包含**：不链接根目录或另一端的文档，需要的接口形状、任务名直接写在里面。
- **保持契约单向**：新的一端只通过 `docs/contracts/api.md` 与另一端见面，不要为了省事让它
  直接 import / 读取另一端的代码或配置。
- **跑一遍仓库级自检**：`task fmt && task lint && task test && task build`。

## 占位内容替换清单

模板里的名字都是占位，按下面这张表改一遍即可：

| 占位 | 出现位置 | 替换为 |
|---|---|---|
| `example.com/app` | `apps/server/go.mod` 与所有 import | 你的模块路径（如 `github.com/you/project`） |
| `app` / `App` | `configs/*.yaml` 的 `app.name`（**它同时决定环境变量前缀**，`orders` → `ORDERS_*`）、缓存前缀、`index.html` 标题、`AppLayout` 里的品牌名 | 项目名 |
| `app-server` | `apps/server/Taskfile.yml`、`Dockerfile`、`main.go` 的 `-version` 输出、`.github/workflows/release.yml` 的 `APP_NAME` | 二进制名 |
| `admin@example.com` / `admin123` | `apps/server/internal/server/helpers_test.go`（`createAccount`） | 测试账号（邮箱即登录标识） |
| `app-postgres` / `app-mysql` / `app-redis` | `apps/server/docker-compose.yml` | 容器名与库名 |
| `0.1.0` | `VERSION.txt`、`apps/web/package.json` | 起始版本 |
| `https://app.example.com` | `configs/*.yaml` 的 `http.cors_origins`（生产用 `HTTP_CORS_ORIGINS` 注入） | 你的域名 |

前置依赖见「前置」一节：pnpm ≥ 9（带 corepack 可 `corepack enable`）、Go，以及 `task`
（[Taskfile 安装方式](https://taskfile.dev/installation/)，macOS 可 `brew install go-task`）。
