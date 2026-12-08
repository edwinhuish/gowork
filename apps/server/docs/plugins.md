# 插件体系设计

**状态：设计已定，宿主已实现（`internal/plugin/` 九个子包），第 14 节测试用例已落测
（E2；ZIP 级哈希上传链路与用例 16 的双引擎自检随对应欠账补测，欠账清单见本端
`AGENTS.md` 插件一节）。插件路由已整体迁移到 `/x/<plugin>/...` 统一裁决（第 10 节），
旧段 `/api/x/<plugin>/...` 已废弃删除。coded 插件（default + entry）已切换到 onRequest
模型：宿主把 `/x/<name>/*` 整段交给插件自管 HTTP，不再做 routes→动作分派（第 8.6 节）。
nodejs 插件只保留 `httpProxy: "dynamic"` 形态。whatsapp 插件（E3）骨架已落地：
`runtime: nodejs` + `httpProxy: "dynamic"`，功能全在插件侧走 `/x/whatsapp/*`，真实协议通道未接入（欠账见本端
`AGENTS.md` 插件一节）。** 本文件是本端插件体系的唯一正本，自包含：只描述插件
体系本身，不引用本目录之外的任何文档；分层、错误码、配置前缀这些通用规则沿用本端
`AGENTS.md`，这里只写与插件相关的增量。

## 1. 定位

编译进二进制的是**核心**：认证、用户与权限、以及确定长期稳定、只跟本库打交道的业务。
下列能力做成**插件**：

1. 变化快、还在试错的业务域；
2. 绑定外部系统、有自己的连接与重试语义的（WhatsApp、邮件、外呼供应商）；
3. 只是把核心已有动作重新组合、不需要新代码的（技能包、路由别名），即**静态插件**。

三条目标，缺一条这套体系就不值得做：

- 新增能力不需要重新编译主程序；
- 单个插件崩溃、卡死、被禁用，不影响核心与其他插件；
- 插件**不能**绕过 `service` 层直接读写数据库——它只能调用宿主登记的动作。

非目标：不做第三方插件市场；不做插件间自由 import；**宿主默认不依赖 Node**。需要 Node
生态的插件必须显式声明 `runtime: nodejs`，并由部署方保证运行环境，见第 12 节。

## 2. 命名与分类

用**插件 / plugin**，不用「扩展 / extension」等别名：

| 候选 | 结论 | 理由 |
|---|---|---|
| `plugin` / 插件 | **采用** | 与 `plugin.json`、`internal/plugin` 一致；含义中立，能覆盖「一整个业务域」而不只是「给已有功能加东西」 |
| `extension` / 扩展 | 不用 | 与 OpenAPI extension、文件扩展名混淆；且「扩展」暗示可选增强，而这里的单元可以承载一整个业务域或一条外部连接 |
| `addon` | 不用 | 暗示第三方生态与宿主版本强耦合，本设计不承诺 |
| `module` | 不用 | 与 Go module 直接冲突 |
| `capability` | 不用 | 太泛；静态插件已经覆盖这个语义 |

**只有一个分类维度：`runtime`，只有两个取值。** 取值里**不出现引擎名**——插件写的是
「跑在宿主进程内的沙箱里」，不是「跑在 goja 里」，这样将来换 quickjs-go 时 manifest
一个字都不用改。

| `runtime` | 执行体 | 说明 |
|---|---|---|
| `default`（省略即此值） | 宿主进程内 | 有 `entry`：源码由 esbuild bundle 后进入**宿主内嵌引擎**（实现见第 8 节，可替换），对外走 **onRequest 模型**（第 8.6 节），`/x/<name>/*` 整段交给插件自管 HTTP；无 `entry`：静态插件，零代码，只暴露 `public/` 静态资源 |
| `nodejs` | Node 子进程 | 需要 Node 生态时才用，`entry` 必填；**只支持 `httpProxy: "dynamic"` 一种形态**（插件自起 HTTP 服务，第 8.5 节），宿主缺少 Node 时该插件 `degraded`，不拖垮其他插件 |

三条规则：

- **「有没有代码」只由 `entry` 决定，不由 `runtime` 表达。** `entry` 为空即静态插件，
  只暴露 `public/` 静态资源；`entry` 非空时再按 `runtime`
  分派到内嵌引擎或 Node 子进程。`runtime: nodejs` 却没有 `entry` 直接拒绝加载，不猜意图。
  `actions` / `routes` 字段已废除：manifest 里出现任一字段（含空数组）一律拒绝加载。
- 引擎名只出现在宿主实现里，不出现在 manifest、权限串、插件代码中。`default` 的语义是
  「受宿主约束的进程内 JS」，不是「某个特定引擎的特性集合」。
- `nodejs` 是**显式豁免**：默认构建与默认部署形态都不需要 Node，只有声明了它的插件才要求
  运行环境有 Node，见第 12 节。

`default` 这个名字是刻意的：它既是默认值，也说明它不是一个「能力档位」而是一份兜底——
省略 `runtime` 的插件就在这里跑。候选里 `embedded` 描述的是实现方式（会被误读成「绑死
某个引擎」）、`inproc` / `sandbox` 与 `internal/plugin/sandbox`（权限与配额）同名冲突，
都不如 `default` 直接。

不再设 `kind`（`feature` / `connector` / `ui`）这个维度：接入外部系统本身就是功能，同一个
插件会同时落在两类里；而「外观 / UI」在本端没有对应物——coded 插件自己决定响应形状
（onRequest 模型，第 8.6 节），静态插件只映射宿主动作，没有可扩展的界面层。

因此对外说「WhatsApp 是一个 `runtime: nodejs` 插件」，而不是「一个 connector 扩展」。

## 3. 宿主结构

```
internal/plugin/
  host.go        对外只有 Load / Reload / Disable / List / Handle
  manifest/      plugin.json 解析与校验，含 runtime 与 entry 的自洽判定
  registry/      安装、启用、禁用、依赖拓扑、版本
  builder/       esbuild 预构建：default→IIFE（进 goja）、nodejs→CJS（进 node 子进程），
                 产物统一写入 runtime/plugins/<plugin>/
  engine/        内嵌引擎适配层：Compile / NewVM / Drain / Interrupt / Close / Name
                 └── goja/ 当前唯一实现；换引擎只改这一层
  sdk/           内置插件侧 SDK 构建副本（@edwinhuish/gowork-plugin-sdk，见 8.6 节）  node/          nodejs 执行体：dynamic proxy 子进程、httpProxy 通知、心跳、回收
  bridge/        action 注册表、权限校验、按 runtime 分派
  static/        public/ 静态路由（ETag、配额、路径校验）
  sandbox/       权限、路径、配额
```

依赖方向：

```
server ──> plugin.Host ──> manifest / registry / builder / engine / sdk / node / bridge / static / sandbox
                              │
                              ├──> infra（logger、cache）
                              └──> pkg/errs（错误只走这一处）
bootstrap ──> bridge.Registry   （把 service 方法注册成动作）
```

`host` 认识所有子包；子包之间只有 `bridge` 依赖 `engine` / `node` 的接口类型，其余互不依赖。
`sandbox` 是最底层的纯判断（权限串、路径、配额），不 import 其他子包。

硬性约束：

- `plugin` 不 import `service` / `repository` / `model`；它只认 `bridge.Action` 接口。
- `service` 不 import `plugin`；需要被插件调用的方法，在 `bootstrap` 里注册成动作。
- `handler` 不调 `plugin`；唯一接触点是 `server/router.go` 里挂的那组插件路由。
- 插件拿不到 `*gorm.DB`。没有 `db:*` 权限，数据只能过动作。
- **`engine` 之外不许出现具体引擎的类型**：`*goja.Runtime`、`*goja.Value` 不得越过
  `engine` 包边界；`bridge` 只认 `engine.VM` 接口。这是「插件对引擎无感」的落地点。

## 4. 插件包

一个插件是一个 ZIP：

```
<name>/
  plugin.json
  <entry>                  可选。省略即静态插件；有代码时必填
  public/                  可选。静态路由根，默认对外提供（见第 9 节）
  config.schema.json       可选。插件配置的 JSON Schema
```

`plugin.json`：

| 字段 | 必填 | 说明 |
|---|---|---|
| `name` | 是 | kebab-case，全局唯一，同时是路由段与日志字段 |
| `version` | 是 | semver |
| `runtime` | 否 | `default`（省略即此值）/ `nodejs`，见第 2 节与第 8 节 |
| `entry` | 条件 | 入口文件在包内的相对路径，不得逃出包根。省略即静态插件；`runtime: nodejs` 必填 |
| `permissions` | 否 | **请放行哪些调用**：权限串白名单（如 `action:call:crm.*`），沙箱在运行期按它判定每次 `__plugin.call` / `ctx.call` 是否放行（第 7 节）。未声明一律不授予；插件要调用的动作必须在此声明（前缀匹配，如 `action:call:crm.customer.get`） |
| `httpProxy` | 否 | http proxy 模式（第 8.5 节）：**只接受 `dynamic`**——插件自起 HTTP 服务并在启动时限内经 SDK 的 `notifyHTTPProxy(url)` 动态通知地址（只接受 `runtime: nodejs`，nodejs 插件也只允许 `dynamic`）；其他任何值（含旧静态 URL）拒绝加载。default + entry + 非空 httpProxy 也拒绝 |
| `minHostVersion` | 否 | 低于此版本拒绝加载，不降级 |

`actions` / `routes` / `requires` / `$schema` 字段已废除：manifest 里出现任一字段
（含空数组）一律拒绝加载——插件对外出口只有三种：coded 插件（default + entry）走
onRequest 自管 HTTP、`public/` 静态资源、httpProxy 反代；宿主动作映射由 coded 插件经
`__plugin.call` 实现。原 `requires`（我要用哪些动作）已并入 `permissions`：守门只看
permissions，要调用的动作以 `action:call:<name>` 前缀声明即可。`plugin.json` 没有
JSON Schema 供 IDE 补全，字段与取值以本节表格为准。

校验：规范化 ZIP 的 sha256 + 入口文件（若有）的 sha256，两者都记进 registry；任一不符即
拒绝加载。校验失败是「拒绝」，不是「警告后继续」。

下列写法一律拒绝加载，不猜意图：

- 出现已废除的 `actions` 或 `routes` 字段（哪怕只是空数组）；
- 没有 `entry`、没有 `public/`、也没有 `httpProxy`——没有任何可用的出口
  （三者任一即算出口），装了也没有效果；
- `runtime: nodejs` 却没有 `entry`；
- `entry` 指到包外（绝对路径、`..` 逃逸、符号链接穿出包根）；
- `runtime` 取值不在 `default` / `nodejs` 之内（含写成引擎名 `goja`、`quickjs`，以及被废弃的
  `none` / `embedded`——都不是 manifest 词汇）；
- `httpProxy: "dynamic"` 却不是 `runtime: nodejs`——内嵌引擎不能自起 HTTP 服务；
- `runtime: nodejs` 且 `httpProxy` 不是 `dynamic`（静态 URL 模式不拉起子进程，nodejs 插件
  的 entry 永不执行）；
- `default` + 有 `entry` 且 `httpProxy` 非空——反代模式下插件代码不参与请求处理，
  entry 永不执行；
- `httpProxy` 填了任何非 `dynamic` 的值（旧静态 URL 模式已废除）——拒绝加载，不猜意图。

两种带代码的 `runtime` 的 `entry` 都是**源码**入口（ES + TS，可带 `import`），
宿主在装载期用 esbuild **预构建**成单文件产物并写入 `runtime/plugins/<plugin>/`
（`.dist` 语义：插件源码目录保持纯源码，不落构建产物、不落 node_modules）：

- `default`：bundle 成 IIFE（`globalName: "__plugin_exports"`），进宿主内嵌引擎执行；
- `nodejs`：bundle 成 CJS（`platform: node`），`node <产物路径>` 执行，SDK 与
  依赖都在构建期 bundle 进产物，不走 Node 的模块解析。

原始文件不直接进引擎或子进程，也不允许在运行期再读源码；`entrySHA256`
防篡改口径仍是 entry 源文件。

### 4.1 内置插件的源码与装载期构建

内置插件（本端自带的 `ai` / `documents` / `mcp` / `whatsapp`）不走 ZIP 安装，其源码
正本就在本端 `plugins/<name>/`（`index.ts` + `plugin.json`，目录名即插件名；
纯 TS 源码目录，无 package.json、不注册 pnpm workspace、不落 node_modules；
`agent-skills` 是纯静态插件，没有 entry）。宿主装载期用 esbuild 把 entry
bundle 成产物（default→IIFE 进 goja、nodejs→CJS 进 node，写
`runtime/plugins/<plugin>/`）；SDK（`internal/plugin/sdk/sdk.ts`，go:embed 内嵌）
在装载期经 esbuild 注入，不随插件锁定。缺 node 时声明了 entry 的内置插件装载不到
（degraded），静态插件与核心路由不受影响。

插件源码 `import "@edwinhuish/gowork-plugin-sdk"` 的编辑器解析靠
`apps/server/tsconfig.json` 的 paths 别名指向本端根目录的 `sdk.d.ts`——该文件由仓库根的
`scripts/sync-sdk.mjs` 从 SDK 正本生成（server 的 dev / build / lint 前置刷新，
已 gitignore，缺失只影响类型提示，不影响编译）。

## 5. 生命周期与失败策略

```
installed → verified → built → loaded → initialized → ready
                                        ↘ degraded → stopped → quarantined
```

| 阶段 | 超时 | 失败处理 |
|---|---|---|
| 校验 | — | 拒绝加载，记审计日志 |
| 构建（带 `entry` 的 `default` / `nodejs`） | 30s | 标记 `build_failed`，保留上次成功产物 |
| `onStart`（初始化） | 10s | 视为加载失败；不注册路由 |
| 处理请求 / 动作 | 3s（动作默认 5s） | 中断本次调用，返回 `504` |
| `onStop`（销毁前清理） | 10s | 强制销毁，记 warn |

- 静态插件（`default` 且无 `entry`）跳过 `built` 与 `onStart`，`verified` 之后直接 `ready`。
- 插件间没有依赖排序：装载顺序即目录扫描顺序；单个插件装载失败不阻断其余插件。
- 连续 3 次启动失败进入 `quarantined`，路由按「不存在」处理（见第 10 节），不返回内部状态。
- 热重载仅非生产开启：重建 → 新建执行体 → 切换指针 → 旧执行体 `onStop` 后销毁；
  新版本任何一步失败都保留旧版本继续服务。
- 卸载顺序固定：停调度 → 摘路由 → `onStop` → 销毁执行体。顺序反了会出现「路由还在、
  执行体已经没了」。
- `runtime: nodejs` 且宿主找不到 Node 可执行文件：不阻塞加载，插件进 `degraded`，
  路由不注册（`404`）；日志给一条明确的「node not found」，不要报成插件 bug。

## 6. 桥接协议

- 动作名：`^[a-z][a-z0-9]*(\.[a-z][a-z0-9]*)+$`，如 `crm.customer.get`。
- 调用：`ctx.call(action, payload) -> Promise<string>`（或模块级 `__plugin.call`，同一函数）；
  `payload` 与结果只能是 JSON 可序列化的值，过桥一律 JSON 字符串，宿主侧限 1MB。
- 未知动作返回 `unknown action: <name>`，映射为 `500`（这是部署配置错误，不是调用方错了）。
  宿主没有动作注册表时（如纯 HTTP 插件场景），一切动作按未知动作拒绝。
- 只有 permissions 允许（前缀匹配，如 `action:call:crm.customer.get`）的动作可被调用；
  越权按 `403` 处理并记 warn。
- 动作在同一执行体内**串行**：一个执行体一把锁，所有进入引擎的调用互斥。
  并发由宿主在多个插件之间提供，插件内部不并发。
- 内嵌引擎的 Promise 需要宿主泵：宿主 resolve 后必须再进入一次执行才会 drain 微任务
  （onStart / onStop / onRequest 的 async 回调都由宿主在调用后 Drain 泵完）。
  泵的时机写在本节，实现里不要发明第二种。
- 插件之间不直接引用，只能通过动作；动作注册表在 `bootstrap` 构建，运行期只读。
- 只有 `public/` 的静态插件是完全合法的形态：`public/` 静态资源无须声明即可访问。
  宿主动作映射由 coded 插件经 `onRequest` + `__plugin.call` 实现（第 6.1 节）。
- 执行体的选择只看「`runtime` + 有没有 `entry`」，**不做运行期探测**：请求归属于哪个
  执行体在加载时确定，之后不变。原因见第 8.2 节。

## 6.1 宿主动作桥接（coded 插件侧）

coded 插件（default + entry）经宿主注入的 `__plugin.call(action, payloadJSON)`（或初始化
回调里的 `ctx.call`，两者同一函数）调用宿主动作：

- 入参 `payload` 是 JSON 字符串，返回 `Promise<string>`（resolve 值也是 JSON 字符串），
  由插件自行 `JSON.parse`。
- 受 permissions 守门（`sandbox.AllowsCall`）：manifest 未声明或越权的动作拒绝。
- payload 与结果各限 1MB（`sandbox.MaxPayload`）。
- 宿主没有动作注册表时，一切动作按 `unknown action: <name>` 拒绝。
- 宿主 resolve 后立即 Drain 一次微任务，插件侧的 `then` 回调同步跑完。

## 7. 权限

| 权限串 | 语义 |
|---|---|
| `net:http` | 允许任意出站 HTTP |
| `net:http:<host>` | 只允许该主机；按段边界匹配 |
| `net:tls:insecure` | 允许跳过证书校验，**不**由 `net:http` 隐含 |
| `fs:read:<dir>` / `fs:write:<dir>` | 只在该目录内，路径先规范化再判包含；**不含**包内 `public/` |
| `cache` | 读写宿主缓存命名空间 |
| `job:schedule` | 注册定时任务 |
| `action:call:<action 或前缀>` | 调用指定动作，如 `action:call:crm.customer.get` 或前缀 `action:call:crm.*` |
| `secrets:<key>` | 读取指定密钥；其余密钥不可见 |

规则：未声明的权限不授予；未知权限串 warn-only，不授权；前缀匹配按段边界，
`net:http:api.example.com` 不覆盖 `api.example.com.evil.test`。**没有数据库权限这一类**——
插件要数据只能走动作。新增权限串只改本节与 `internal/plugin/sandbox` 的判定，不进配置表。

`public/` 的读取不需要 `fs:*` 权限：它由宿主直接对外提供，不经过插件代码，见第 9 节。

## 8. 执行模型

有三种落地形态，由 `runtime` 与 `entry` 共同决定：无 `entry` 不执行任何代码（静态插件），
有 `entry` 时 `default` 走宿主内嵌引擎、`nodejs` 走子进程。本节按这个顺序展开。

### 8.1 `default`（有 `entry`）：内嵌引擎，插件对引擎无感

宿主把 JS 引擎藏在 `internal/plugin/engine` 之后，插件代码只接触标准全局与 `ctx`，
**manifest、权限串、插件源码里都不出现引擎名**。当前实现是 `github.com/dop251/goja`：
纯 Go、无 CGO，`CGO_ENABLED=0` 的静态二进制照常成立，六平台交叉编译不受影响。
构建用 `github.com/evanw/esbuild/pkg/api`，进程内调用，不需要外部 Node。

适配层只挡三种引擎差异，不做逐属性包装：

```go
type Engine interface {
    Compile(entry string, src []byte) (Program, error) // 引擎私有的编译产物
    NewVM(p Program) (VM, error)
    Drain(vm VM) error                                  // 微任务 / 计时器泵
    Interrupt(vm VM)                                    // 超时中断
    Close(vm VM)
    Name() string                                       // 仅供日志与健康检查
}
```

`Program` / `VM` 是接口，`*goja.Program`、`*goja.Runtime`、`*goja.Value` 不得越过
`engine` 包边界。换 quickjs-go 只是一次 `engine/quickjs` 的实现，加上 build tag，
调用方与插件都不改。

保证「可替换」靠两条可验证的约束，而不是靠抽象本身：

- **编译目标定在最低公共子集**：`bundle: true`，单文件 IIFE，`globalName: "__plugin_exports"`，
  入口导出 `onStart(ctx)` / `onStop()` / `onRequest(req)`（第 8.6 节）；默认 `es2020`，报
  `Async generators are not supported` 时回退 `es2017`。这份产物在 quickjs 上也能跑，
  反过来不成立，所以以它为准。产物同时写入 `runtime/plugins/<plugin>/`（预构建落盘，
  与 nodejs 的 CJS 产物同一目录约定）。
- **插件不得依赖引擎私有特征**：`Error.stack` 的具体格式、引擎名、隐式类型转换行为都不可
  依赖。测试里断言错误只看 `code` 与 `message` 前缀，不看 stack 文本。

管线细节：拒绝 `import` / `export` / `import.meta` / 动态 `import()` 进入引擎，顶层 `await`
由构建器包一层；磁盘只缓存 bundle 源码（key = sha256），编译产物只在进程内缓存；
**不要提「编译成 ES5」**，esbuild 不支持降级到 ES5，也没有引入 Babel 的计划。

宿主注入的全局：`console`（带 `[plugin:<name>]` 前缀走宿主 slog）、
`setTimeout` / `setInterval` / `clearTimeout` / `clearInterval`（**桩**：句柄自增，回调不执行——
内嵌引擎没有计时器泵，长驻任务不该出现在请求路径里）、`btoa` / `atob`（latin1 语义，纯 JS
注入）、`ctx`（`name` / `version` / `permissions` / `call`）、`__plugin`
（`call`、`httpProxy` 拒绝桩）。**没有注入的全局就是不存在**：`fetch` / `URL` /
`TextEncoder` / `TextDecoder` / `structuredClone` / `queueMicrotask` / `crypto` / `process`
都不注入，插件代码引用即 `ReferenceError`；不要假设 `require` 可用，插件里出现 `node:*`
或 `require(` 在构建期即报错。

超时用 `Interrupt` + wall-clock deadline（中断后 `ClearInterrupt` 复位闸门）。goja 没有
内存硬上限，接受这一风险，靠 payload 上限、调用超时与「插件只装可信来源」控制；引擎适配层
保留可选的 `SetMemoryLimit`，goja 实现返回 `ErrUnsupported`，将来换实现即可生效。

### 8.2 不做运行期引擎探测

「让 goja 自己判断哪段代码需要 Node、再把那段转给 Node」不可行，原因按重要性排序：

1. **状态分裂。** 一个执行体实例的堆只属于一个引擎。闭包、class 实例、`Map`、socket 句柄
   在另一个引擎里没有对应物，过桥只能传 JSON。一旦「同一份状态被两个引擎各持一半」，
   每次过桥都要整体序列化，比直接走 Node 更慢。
2. **判定依据不可靠。** 静态扫描 `import 'node:crypto'` 能查到直接引用，但 `import(name)`、
   条件 require、被 bundler 内联的间接引用都会漏；靠运行期捕获「变量未定义」再转 Node，
   无法区分「缺能力」与「业务逻辑本来就会抛错」。
3. **结果不可复现。** 同一个动作这次走 A、下次走 B，线上无法复现、测试无法覆盖、日志上
   也看不出差异。
4. **模型错位。** baileys 要的是常驻 socket 与事件回调，不是「某个函数缺一个原语」。
   自动派发假定的是「缺能力」，真实需求是「这条连接必须长驻在 Node 里」。

所以执行体由 manifest 的 `runtime` 与 `entry` 在**加载时**定死，运行期不切换。

### 8.3 `nodejs`：显式的 Node 子进程（只支持 httpProxy: dynamic）

只有确实需要 Node 生态的插件才写 `runtime: nodejs`，它是**显式豁免**，不是默认路径。
nodejs 插件**只有一种可用形态**：`httpProxy: "dynamic"`——插件自起 HTTP 服务并经
SDK 的 `notifyHTTPProxy(url)` 通知宿主（第 8.5 节），`/x/<plugin>/*` 整段反代给插件进程。
旧的「routes→动作」nodejs 分派已删除；manifest 校验拒绝 nodejs 声明静态 URL 的
`httpProxy`。

- 子进程模型：`node <entry>` 常驻进程（dynamic proxy worker），插件代码自己起 HTTP 服务；
  stderr 逐行进宿主日志（warn 级）。
- 环境：显式给出全部需要的环境变量（宿主配置 `HTTPProxyEnv`），**不继承宿主环境**；
  Windows 按进程组回收。
- 宿主找不到 Node 可执行文件：插件 `degraded`（见第 5 节），不在启动期报硬错误；
  每 30s 重试一次探测，二进制就位即重新装载，连续失败进 `quarantined`。
- 同一个插件不要同时声明内嵌入口和 `nodejs` 入口：`runtime` 单值，一个插件一个执行体。
  需要「轻量部分在沙箱、重量部分在 Node」时，**拆成两个插件**。

### 8.4 为什么不用 quickjs-go / qjs

换引擎解决不了本端的问题，还会破坏静态二进制：

- `github.com/buke/quickjs-go` 用 cgo 直接编译 vendored quickjs-ng 源码，`CGO_ENABLED=0`
  下编不出来；本端 release 是六目标交叉编译（linux/darwin/windows × amd64/arm64），
  在 ubuntu 上交叉编译 cgo 到 darwin/windows 需要各自工具链，成本远大于收益。
- `modernc.org/quickjs` / `qjs`（QuickJS-NG → WASM → wazero）确实无 CGO，但当前没有必须
  换的理由；适配层已经留好位置，真需要时按 build tag 加实现即可。

真正的瓶颈从来不是引擎，而是 **Node platform API**：`net`/`tls` 长连接、`Buffer`、
`stream`、`zlib`、`async_hooks`、`child_process`。任何嵌入式引擎（含 quickjs）都没有这些，
要跑 baileys 得先把这套 API 用 JS 或 Go 重新实现一遍——那已经不是「换个引擎」，是写一个
Node 兼容层。所以这类能力走 `runtime: nodejs`，不进内嵌引擎。

已核实的具体证据（不是推测）：baileys 的 `package.json` 把 `whatsapp-rust-bridge` 列在
**`dependencies`**（非 optional），`lib/Utils/crypto.js` 直接 `export { md5, hkdf } from
'whatsapp-rust-bridge'`；该包 `dist/index.js` 是 2MB 的打包产物，内含 WebAssembly 实例化
与 `atob` 解码，运行时用 `WebAssembly` 全局。即便换一个支持 WASM 的 JS 引擎，还缺
`WebAssembly` 之外的一整套 Node 宿主 API，换引擎这一步没有意义——这类插件直接走 `nodejs`。

### 8.5 `httpProxy` 插件：宿主整段反代

需要常驻 socket / 长连接 / 流式响应（SSE）的插件，单次「调用一次起一个进程」
的模型装不下。这类插件进入 **http proxy 模式**：宿主把 `/x/<plugin>/*`
整段反代到一个 HTTP 目标地址（`httputil.ReverseProxy`），忽略 `public/`。
**只有一种进入方式（动态通知）**：manifest 声明 `httpProxy: "dynamic"`（只接受
`runtime: nodejs`，nodejs 也只接受 dynamic）。
插件的 `entry` 自起 HTTP 服务（监听 `127.0.0.1` 的任意端口），在**启动时限内**经
SDK 导出的 `notifyHTTPProxy(url)`（`@edwinhuish/gowork-plugin-sdk`，与 default
共用同一份 ES + TS 实现；宿主装载插件时把源码预构建成 CJS 产物写入
`runtime/plugins/<plugin>/`，node 执行的是产物，插件包内不需要 node_modules）
把服务地址通知宿主。**推荐写法**：插件本体是 `definePlugin` 声明式定义（与
default 形态同一份 CompiledPlugin 契约），HTTP 服务由 SDK 的通用外壳
`startNodeServer(plugin)` 承担——监听 `GOWORK_PLUGIN_PORT`（缺省 0 随机）、
init/start、notifyHTTPProxy 握手、SIGTERM/SIGINT 优雅停机全部内置，插件不再
手写 `http.createServer`：

  ```ts
  import { definePlugin, startNodeServer } from '@edwinhuish/gowork-plugin-sdk';

  export default definePlugin({
    name: "my-plugin",
    version: "1.0.0",
    setup(app) {
      const r = app.createRouter();
      r.get("/api/hello", () => jsonResponse({ message: "hello" }));
      app.onFallback(() => jsonResponse({ message: "nope" }, { status: 404 }));
    },
  });

  // nodejs 产物（CJS）末尾调一次通用外壳；宿主构建的产物格式保证 module 存在。
  if (typeof module !== "undefined" && module.exports?.default) {
    startNodeServer(module.exports.default);
  }
  ```

仍可直接手写 `http.createServer` + `notifyHTTPProxy`（Express 等框架形态）：

  ```ts
  import { notifyHTTPProxy } from '@edwinhuish/gowork-plugin-sdk';
  const server = app.listen(0, '127.0.0.1', () => {
    notifyHTTPProxy(`http://127.0.0.1:${server.address().port}`);
  });
  ```

**共同语义**：

- 反代前缀已剥掉（`/x/<plugin>/api/x` → `/api/x`，原前缀记在 `X-Forwarded-Prefix`）；
  反代前宿主已完成统一登录 / CSRF 鉴权，会话 cookie 不透传。
- **通知时限**（动态通知）：插件启动后必须在时限内（配置 `plugins.http_proxy.notify_timeout`，
  默认 15s）通知，超时未通知或启动即退出 → `degraded`，走 degraded 重试链路恢复；
  通知只接受 `http://127.0.0.1` / `http://localhost` 目标，其他协议或主机一律拒收。
- **空闲回收**（动态通知）：连续无请求超过时限（`plugins.http_proxy.idle_timeout`，
  默认 10 分钟）的子进程被停掉并落 degraded，下一次请求重新拉起——长驻进程不是常驻
  成本。
- **失败语义**：动态通知的子进程意外退出 → 立即 degraded（路由 404），不拖垮其他插件。
- **不支持退出 proxy 模式**：`notifyHTTPProxy(url)` 通知后地址固定，插件进程退出
  即 degraded；空串不退出。要换实现就升级插件整包重载。
- 内嵌引擎（`default`）注入的 `__plugin.httpProxy` 是**显式拒绝桩**——调用即抛
  「内嵌引擎不支持 httpProxy」；manifest 校验（第 4 节）会先拒绝 `default` + `dynamic`
  的组合。nodejs 插件的正规入口是 SDK 的 `notifyHTTPProxy`，`__plugin.httpProxy` 全局
  只是为误用兜底的可诊断痕迹。

### 8.6 onRequest 模型（default + entry：coded 插件自管 HTTP）

`default` 且有 `entry` 的插件对外走 **onRequest 自管 HTTP**：宿主把 `/x/<name>/*` 整段
（`public/` 段除外）交给插件，路由、状态码、响应形状全部由插件自己负责。
宿主只做鉴权（统一登录 / CSRF 在插件段之前完成）、形状与资源治理（下述上限与头规则）。
推荐入口是 `definePlugin`（下方）；内置 `documents`/`mcp`/`whatsapp` 的 nodejs 形态
插件由 SDK 的 `startNodeServer` 承担 HTTP 外壳（第 8.5 节）。

**入口约定**：宿主先探测 **CompiledPlugin**（definePlugin 的 default 导出，形状
`{init, start, stop, dispatch}` 四方法）——存在即按它对接，不再走约定导出：
装载期调 `init(ctx)` + `start()`（`ctx = {basePath, pluginDir, logger}`），请求期调
`dispatch(req)`，销毁期调 `stop()`。无 CompiledPlugin 则回落三级查找
`__plugin_exports`（esbuild 的 `globalName`，entry 导出）→ `__plugin`（顶层直接登记）
→ 全局，三个入口一致：

- `onStart?(ctx)`：初始化，可 async；抛错或超时（10s）视为加载失败，不注册路由。
- `onStop?()`：销毁前清理，可 async；预算 10s，失败只 warn 不阻塞销毁。
- `onRequest?(req)`：HTTP 处理，可 async，返回 `HTTPResponse` 或 `Promise<HTTPResponse>`；
  返回 JSON 字符串也可以（宿主归一化）。无实现视为「插件未实现 onRequest」。

新插件一律用 `definePlugin`（见下）；约定导出链保留给存量插件与顶层登记用法。

**内置 SDK**：`@edwinhuish/gowork-plugin-sdk`（正本在 `internal/plugin/sdk/sdk.ts`；
ES + TypeScript 单文件，实现与类型合一，default 与 nodejs 两种 runtime 共用
**同一份实现**——没有第二份 shim。go:embed 内嵌进二进制，宿主装载期 esbuild
注入，不发布 npm——插件作者不需要安装，SDK 随宿主二进制升级；插件源码的类型解析
见 4.1 节的本端根目录 `sdk.d.ts`）。导出：

- `createRouter(prefix?)`：插件侧路由器。`get/post/put/patch/delete(path, handler)` 注册路由，
  `handle(req): HTTPResponse | Promise<HTTPResponse>` 分发。路径参数 `{param}`；
  未匹配时先走 `fallback(fn)` 注册的兜底 handler（未注册则返回 404
  `{message:'not found', code:'NOT_FOUND'}`），方法不符返回 405（带 `Allow` 头，
  收集同路径全部已注册方法；形状 `{message:'method not allowed', code:'METHOD_NOT_ALLOWED'}`）。
  `use(fn)` 注册中间件（洋葱序，先注册的在最外层；全同步链保持同步
  返回，任一中间件返回 Promise 时整体异步化），`fallback(fn)` 注册未匹配兜底。
  签名：`handler(req, params)`、`middleware(req, res)`、`fallback(req)`，均返回
  `HTTPResponse | Promise<HTTPResponse>`。
  `createRouter(prefix)` 派生带前缀的子路由器：继承当前中间件链（注册时快照，
  之后父级追加的中间件不作用于既有子路由器），子路由未命中逐级回落到父级的
  fallback / 默认 404。路由匹配只看 path 的路径段（query 已剥离）。
- `binaryResponse(bytes, init?)`：二进制响应，body 直接 base64 编码字节序列（不走
  UTF-8 文本编码），`Content-Type` 默认 `application/octet-stream`。
- `redirectResponse(location, status?)`：重定向响应，默认 302，带 `Location` 头。
- `emptyResponse(status?)`：空响应体（默认 204）。
- `jsonResponse(data, init?)`：序列化 data 为 JSON，`Content-Type` 默认
  `application/json; charset=utf-8`（插件自己带了 Content-Type 则不覆盖），
  `status` 默认 200。
- `decodeBase64(s)`：把 HTTPRequest.body / HTTPResponse.body 的 base64（UTF-8 文本）
  解码回字符串；非 UTF-8 序列按 latin1 原样返回。内嵌引擎（goja）没有
  TextDecoder/TextEncoder，SDK 内部用 `encodeURIComponent`/`atob` 等价实现，
  宿主另在 goja 全局注入了 `btoa`/`atob`（latin1 语义）。
- `definePlugin(definition)`：声明式插件工厂（纯数据、零副作用——不探测环境、
  不自起服务，运行方式完全由外部运行器决定）。`definition = { name, version?, setup }`，
  `setup(app)` 里通过 `PluginApp` 注册一切：`createRouter(prefix?)`、`use`、
  `onStart`/`onStop` 生命周期钩子、`onFallback` 兜底。返回标准
  `CompiledPlugin` 契约对象：`init(ctx)`（绑定 basePath/pluginDir/logger 并执行
  setup，只能调一次）/ `start()` / `stop()`（逆序 onStop）/ `dispatch(req)`。
  同步链全程无 Promise 微任务（全同步 hooks 与同步中间件下 dispatch 同步返回）。
  **宿主直接识别 default 导出为 `CompiledPlugin`**（探测形状 `{init, dispatch}`）：
  装载期调 `init({basePath, pluginDir, logger})` + `start()`，请求期调 `dispatch(req)`，
  销毁期调 `stop()`；default 插件不需要再写 `onStart/onStop/onRequest` 约定导出
  （参考 `plugins/ai/index.ts`，纯 `export default definePlugin(...)`）。
  nodejs 形态插件同样用 definePlugin 定义（HTTP 外壳 `startNodeServer` 见 8.5 节；
  参考 `plugins/documents/index.ts`）。
  `PluginContextInfo.logger` 为宿主注入的结构化日志（default 形态注入 console 形状，
  nodejs 外壳注入 JSON 行）。

**HTTP 过桥协议**（宿主 ↔ 插件）：

```
HTTPRequest = {
  method:  string,
  path:    string,                        // /x/<name> 之后的段，如 "/customers/42"
  query:   Record<string, string[]>,      // 多值查询参数，与 r.URL.Query() 一致
  headers: Record<string, string>,        // 小写键；Cookie 已被宿主剥除（凭据不出宿主）
  body:    string                         // 请求体 UTF-8 文本的 base64；空体为空串
}
HTTPResponse = {
  status:  number,                        // 200–599；越界由宿主折叠为 500（原因只进日志）
  headers?: Record<string, string>,
  body:    string                         // 响应体 UTF-8 文本的 base64
}
```

治理规则（全部由宿主强制，插件无法绕过）：

- **请求体上限 1MB**（`sandbox.MaxPayload`）：超出返回 `413`。
- **调用超时 `CallTimeout`**（默认 3s）：超时中断执行体，返回 `504`。
- **响应体**解码后同样不得超过 1MB，超出按插件 bug 折叠 `500`。
- **`X-Request-ID` 归宿主**：入站有则回显，否则宿主生成 16 字节 hex；插件写的同名头被覆盖。
- **`Set-Cookie` 被丢弃**并记 warn——插件不下发会话凭据。
- **`Content-Type` 缺省 `application/octet-stream`**（插件带了则原样透出）。
- **框架层错误（413 / 504 / 500）仍走 `{message}` envelope**；其余状态码与响应体形状
  全由插件自定——coded 插件是自己 HTTP 服务的唯一责任人。
- async `onRequest` 的微任务由宿主在调用后 Drain 泵完；`onRequest` 内部经
  `__plugin.call` 调宿主动作时由宿主同步 resolve + Drain（第 6.1 节）。

最小示例（TypeScript，esbuild alias 指向宿主内置 SDK；definePlugin 声明式形态）：

```ts
import { definePlugin, jsonResponse, decodeBase64 } from "@edwinhuish/gowork-plugin-sdk";

export default definePlugin({
  name: "my-plugin",
  version: "1.0.0",
  setup(app) {
    app.use((req, res) => ({ ...res, headers: { ...res.headers, "X-Plugin": "my-plugin" } })); // 中间件
    const router = app.createRouter();
    router.get("/items/{id}", (req, params) =>
      jsonResponse({ id: params.id, echo: decodeBase64(req.body) }),
    );
    router.post("/items", (req) => jsonResponse(JSON.parse(decodeBase64(req.body)), { status: 201 }));
    app.onFallback(() => jsonResponse({ message: "nope" }, { status: 404 }));
    app.onStart(() => console.info("started"));
    app.onStop(() => { /* 清理 */ });
  },
});
// 宿主直接识别 default 导出为 CompiledPlugin，无需约定导出胶水。
```

约定导出形态（仍然支持，definePlugin 之前的写法）：

```ts
import { createRouter, jsonResponse, decodeBase64 } from "@edwinhuish/gowork-plugin-sdk";

const router = createRouter();
router.use((req, res) => ({ ...res, headers: { ...res.headers, "X-Plugin": "ai" } })); // 中间件
router.get("/items/{id}", (req, params) =>
  jsonResponse({ id: params.id, echo: decodeBase64(req.body) }),
);
router.post("/items", (req) => jsonResponse(JSON.parse(decodeBase64(req.body)), { status: 201 }));

export async function onStart(ctx) {
  console.info("started", ctx.name, ctx.version);
}
export function onStop() { /* 清理 */ }
export function onRequest(req) {
  return router.handle(req);
}
```


## 9. 包内静态资源（`public/`）

宿主只约定一个目录：`public/`，随包分发并计入 ZIP 的 sha256。只要包内有这个目录，宿主就
按插件 ID 把它挂到 `/x/<plugin>/public/`，**直接可读**——不需要插件有任何代码。
插件自己的其他资源（模板、提示词、i18n 等）由作者自行处理——
内联进 bundle，或放进 `public/`；宿主不提供私有只读目录，也不为它设计任何读接口。

`public/` 的挂载与限制：

- 路径：`/x/<plugin>/public/<path>`，**永远可读，不需要声明**，
  也不需要插件有 `entry` 或任何代码。`public` 因此是插件内的保留段，插件自己的
  onRequest 路由不得与它冲突（SDK 路由收到的 path 已剥去 `public/` 前缀段）。
- 只允许 `GET` / `HEAD`；其他方法 `405`。
- 路径以 `/` 结尾时取 `index.html`；不存在则 `404`。**禁止目录列表。**
- `Content-Type` 按扩展名推定，未知用 `application/octet-stream`；不允许按内容嗅探。
- 响应带 `ETag`（文件 sha256）与 `Cache-Control: no-cache`——升级插件后 URL 不变，
  不能让客户端吃到旧的 bundle。
- 静态响应不套成功 JSON（文件原样吐出），但仍写 `X-Request-ID`；错误仍按 `{message, code?}` 形状。

配额（超限拒绝加载，不静默截断）：单文件 8MB、文件数 512、`public/` 合计 32MB。

## 10. 路由与对外契约

- 插件路由统一挂在 `/x/<plugin>/...`，`x` 是保留段，任何核心资源都不得占用。
  **旧段 `/api/x/<plugin>/...` 已整体废弃删除**，不要与 `/x/` 混淆。
- **裁决统一由宿主在同一前缀下完成**，按插件形态分三种情况：
  1. httpProxy 插件（`httpProxy` 是合法 URL 或 `dynamic` 且已通知）：忽略 `public/` 与
     `routes`，`/x/<plugin>/*` **整段反代**到目标地址（第 8.5 节）。宿主反代前已完成
     统一登录 / CSRF 鉴权，插件收到的是已鉴权请求；宿主会话 cookie 不透传。反代剥掉
     `/x/<plugin>` 前缀（原前缀记在 `X-Forwarded-Prefix`）；`dynamic` 未通知或进程不在
     → `404`（与未启用同形）。
  2. coded 插件（`default` + 有 `entry`，onRequest 模型）：`/x/<plugin>/public/<path>` 是
     包内静态出口（第 9 节），`/x/<plugin>/<rest>` 整段交给插件的 `onRequest` 自管 HTTP
     （第 8.6 节）；插件未实现 onRequest 或执行体不在 → `404`。
  3. 静态插件（无 `entry`）：只有 `/x/<plugin>/public/<path>` 一个出口（第 9 节）；
     其余路径一律 404。宿主动作映射由 coded 插件经 `onRequest` + `__plugin.call`
     实现（第 6.1 节），不再有 manifest 声明式的动作路由。
- `public/` 是唯一不需要声明、也无须插件代码参与就能读的出口：只要包内有 `public/`，
  `/x/<plugin>/public/<path>` 立即可读，与 `runtime`、有无 `entry` 都无关。
- **静态插件没有 HTTP 出口，也就没有响应形状问题**。**coded 插件（onRequest 模型）与
  httpProxy 反代插件：响应形状、状态码、404/405 全由插件自己负责**，宿主只补头治理
  （第 8.6 节）与框架层错误 envelope。
- 插件未启用、已卸载、已隔离、已降级：一律 `404`，与「这条路由不存在」不可区分——
  不要用 403 暴露内部管理状态。
- 插件内部错误：折叠成 `500`，真实原因只进日志；插件超时：`504`。
- 生产环境默认只加载 `plugins.enabled` 白名单；开发环境可以加载 `plugins.dir` 下全部已安装项。

## 11. 配置

| 项 | 默认 | 说明 |
|---|---|---|
| `plugins.dir` | `data/plugins` | 安装目录，落在已被忽略的 `data/` 下，不新增 `.gitignore` 规则 |
| `plugins.enabled` | 空 | 空 = 加载目录下全部（仅非生产）；生产必须显式列出 |
| `plugins.watch` | 非生产 `true` | 监听 manifest 变化触发热重载；生产必须 `false` |
| `plugins.node.binary` | `node` | 取 PATH；仅 `runtime: nodejs` 的插件使用，缺失时这些插件 `degraded` |
| `plugins.http_proxy.notify_timeout` | `15s` | `httpProxy: dynamic` 插件启动后通知服务地址的时限；超时 `degraded` |
| `plugins.http_proxy.idle_timeout` | `10m` | dynamic proxy 子进程连续无请求的回收时限 |

最后三项只在存在 `nodejs` / httpProxy 插件时才有意义，核心与 `default` 插件不读它们。

新增配置项的流程与本端 `AGENTS.md` 配置一节相同：结构体 + 默认值 + 校验 + 文档表格，四件事一起做。

## 12. 部署形态

`default` 插件不引入任何运行时依赖，纯静态二进制即可；`nodejs` 插件是唯一的额外前提：

| 形态 | 核心 | `default` | `nodejs` | `public/` |
|---|---|---|---|---|
| 容器 / 服务端 | 有 | 有 | 需镜像内装 Node（或连外部 Node 服务） | 有 |
| Windows portable | 有 | 有 | **无**（产物不含 Node；启用即 `degraded`） | 有 |
| 单机开发 | 有 | 有 | 有（开发机通常有 Node） | 有 |

因此发版说明必须写明：portable 产物里声明了 `runtime: nodejs` 的插件不可用。想让某能力在
portable 上可用，只有两条路——改成 `default` 能实现的形式（内嵌引擎或静态映射），或拆成
独立服务、由静态插件把路由指过去（第 15 节）。不要为了 portable 给宿主捆绑 Node。

## 13. 可观测性

- 日志固定字段：`plugin`、`version`、`runtime`、`engine`（仅 `default` 且有 `entry` 时有值）、
  `action`、`duration`、`outcome`。
- `engine` 字段只从 `Engine.Name()` 取，用于将来切换引擎时对比行为，不参与任何业务判断。
- 健康检查聚合：核心健康与插件健康分开报告，插件异常不把整个服务标成不健康。
- 启用、禁用、隔离、热重载、校验失败都要有审计日志（谁、何时、哪个版本）。

## 14. 测试要求

宿主实现必须覆盖（缺一条就不算完成；对应 `internal/plugin/host/host_test.go` 的现用例）：

1. 哈希不符、包结构非法 → 拒绝加载；
2. `runtime` 与 `entry` 不自洽（`nodejs` 缺 `entry`、manifest 出现废除的 `routes` 字段拒绝
   （`TestDeprecatedRoutesFieldRejected`，空数组同样拒绝）、manifest 出现废除的 `actions`
   字段拒绝（`TestDeprecatedActionsFieldRejected`，空数组同样拒绝）、`runtime` 写成引擎名
   或废弃的 `none` / `embedded`）→ 拒绝加载；
3. `entry` 逃出包根、无 `entry` 且无 `public/` / httpProxy → 拒绝加载；
4. coded 插件 onRequest E2E（`TestCodedHTTPModelE2E`）：`/x/<name>/*` 整段进 onRequest，
   路由参数、query、状态码与响应体按插件返回原样写出；
5. 头治理（`TestCodedHTTPHeadersGovernance`）：`X-Request-ID` 归宿主（入站回显否则生成）、
   插件写的 `Set-Cookie` 丢弃并 warn、`Content-Type` 缺省 `application/octet-stream`；
6. 请求体 base64 往返（`TestCodedHTTPRequestBodyBase64`）：非 GET 请求体经 base64 进插件、
   解码正确；请求体超 1MB → `413`（`TestCodedHTTPBodyTooLarge413`）；
7. `while(true){}` 被中断，`504` 在超时预算内返回（`TestInfiniteLoopInterrupted504`）；
8. `onStart` 抛错 → 不注册路由，核心可用（`TestOnStartThrowsNoRoutes`）；
9. 禁用插件 → 路由 404、动作不可调用（`TestStopPluginRoutes404`）；
10. 静态插件：`public/` 可读、运行期新增文件 404、错误形状与核心同为 `{message}`
    envelope（`TestStaticPluginLifecycle` / `TestPluginErrorShape`）；
11. 未声明的动作 → `unknown action: <name>`；越权动作 / 越权网络 / 越界路径 → 拒绝并记 warn；
12. `public/` 下 `..` 逃逸 → 拒绝；目录路径无 `index.html` → `404`；超配额 → 拒绝加载；
13. 插件源码出现 `node:*` / `require(` 的 `default` 插件 → 构建期报错（不能留到运行期）；
    构建失败 → `build_failed` 降级（`TestBadBuildDegrades`）；
14. entry sha256 登记：verify 与 build 两侧摘要一致才装载（`TestEntrySHA256Recorded`）；
15. `runtime: nodejs` 且 Node 二进制不可执行 → 插件 `degraded`，核心与其他插件正常服务
    （`TestNodeJSDegradedWithoutNode`）；httpProxy 各分支：dynamic 通知成功服务、
    静态 URL 反代外部地址、通知超时 degraded、进程退出 degraded、default+dynamic 拒绝、
    非法 URL 拒绝（`TestDynamicHTTPProxyServes` 等）；
16. 引擎替换自检：同一份 `default` 插件在 `engine` 的两个实现下产出相同结果；错误只断言
    `code` 与 `message` 前缀，不断言 stack 文本。

## 15. 与既有系统的边界

- 兼容层（空数据占位、旧字段名、无信封的裸 JSON）属于 `server` 层，**不进**插件体系。
  插件只服务新契约；给旧前端兜底是另一件事，混在一起会让两套契约都不可维护。
- WhatsApp 是 `runtime: nodejs` + `httpProxy: "dynamic"` 插件（第 8.5 节）：协议实现与业务逻辑
  **全部在插件代码里**，走 `/x/whatsapp/*`；核心不新增 whatsapp 业务服务。**不建议**在
  Go 进程里重写 baileys，也不要把 baileys 塞进 `default` 的内嵌引擎——它需要一整套
  Node platform API 与常驻 socket。
- 同一份代码不要既当主后端又当插件：接进来的是「能力」，不是「另一个完整服务」。
  进程边界一旦确定，就只通过动作与 RPC 交互。
