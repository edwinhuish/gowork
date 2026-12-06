# 插件体系设计

**状态：设计已定，宿主已实现（`internal/plugin/` 八个子包），第 14 节测试用例已落测
（E2；用例 1 的 ZIP 哈希与用例 16 的双引擎自检随对应欠账补测，欠账清单见本端
`AGENTS.md` 插件一节）。插件路由已整体迁移到 `/x/<plugin>/...` 统一裁决（第 10 节），
旧段 `/api/x/<plugin>/...` 已废弃删除。whatsapp 插件（E3）骨架已落地：`runtime: nodejs`
+ `httpProxy: "dynamic"`，功能全在插件侧走 `/x/whatsapp/*`，真实协议通道未接入（欠账见本端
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
| `default`（省略即此值） | 宿主进程内 | 有 `entry`：源码由 esbuild bundle 后进入**宿主内嵌引擎**（实现见第 8 节，可替换）；无 `entry`：静态插件，零代码，`routes` 可选（映射到宿主已有动作） |
| `nodejs` | Node 子进程 | 需要 Node 生态时才用，`entry` 必填；宿主缺少 Node 时该插件 `degraded`，不拖垮其他插件 |

三条规则：

- **「有没有代码」只由 `entry` 决定，不由 `runtime` 表达。** `entry` 为空即静态插件，
  `actions` 必须为空，`routes` **可选**——静态插件可以只有 `public/` 静态资源；
  `entry` 非空时再按 `runtime` 分派到内嵌引擎或 Node 子进程。`runtime: nodejs` 却没有
  `entry` 直接拒绝加载，不猜意图。
- 引擎名只出现在宿主实现里，不出现在 manifest、权限串、插件代码中。`default` 的语义是
  「受宿主约束的进程内 JS」，不是「某个特定引擎的特性集合」。
- `nodejs` 是**显式豁免**：默认构建与默认部署形态都不需要 Node，只有声明了它的插件才要求
  运行环境有 Node，见第 12 节。

`default` 这个名字是刻意的：它既是默认值，也说明它不是一个「能力档位」而是一份兜底——
省略 `runtime` 的插件就在这里跑。候选里 `embedded` 描述的是实现方式（会被误读成「绑死
某个引擎」）、`inproc` / `sandbox` 与 `internal/plugin/sandbox`（权限与配额）同名冲突，
都不如 `default` 直接。

不再设 `kind`（`feature` / `connector` / `ui`）这个维度：接入外部系统本身就是功能，同一个
插件会同时落在两类里；而「外观 / UI」在本端没有对应物——插件只返回业务数据，路由、响应形状、
字段名全由核心统一生成（第 10 节），没有可扩展的界面层。

因此对外说「WhatsApp 是一个 `runtime: nodejs` 插件」，而不是「一个 connector 扩展」。

## 3. 宿主结构

```
internal/plugin/
  host.go        对外只有 Load / Reload / Disable / List / Handle
  manifest/      plugin.json 解析与校验，含 runtime 与 entry 的自洽判定
  registry/      安装、启用、禁用、依赖拓扑、版本
  builder/       esbuild：bundle → IIFE → sha256 缓存（仅 default 且有 entry）
  engine/        内嵌引擎适配层：Compile / NewVM / Drain / Interrupt / Close / Name
                 └── goja/ 当前唯一实现；换引擎只改这一层
  node/          nodejs 执行体：子进程、NDJSON 帧、心跳、退避、回收
  bridge/        action 注册表、权限校验、按 runtime 分派
  static/        public/ 静态路由（ETag、配额、路径校验）
  sandbox/       权限、路径、配额
```

依赖方向：

```
server ──> plugin.Host ──> manifest / registry / builder / engine / node / bridge / static / sandbox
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
| `actions` | 否 | 本插件对外提供的动作名，格式见第 6 节；静态插件（无 `entry`）必须为空 |
| `requires` | 否 | 依赖的宿主或别的插件的动作，用于拓扑与校验 |
| `permissions` | 否 | 见第 7 节；未声明的权限一律不授予 |
| `routes` | 否 | 声明的 HTTP 路由，见第 10 节 |
| `httpProxy` | 否 | http proxy 模式（第 8.5 节）：填合法 `http`/`https` URL 时宿主把 `/x/<plugin>/*` 全部反代到该地址（外部进程承载服务，宿主直连）；填 `dynamic` 时插件自起 HTTP 服务并在启动时限内经 `__plugin.httpProxy(url)` 动态通知地址（只接受 `runtime: nodejs`）；空串 = 非 proxy 模式；其他非法 URL 拒绝加载 |
| `minHostVersion` | 否 | 低于此版本拒绝加载，不降级 |

校验：规范化 ZIP 的 sha256 + 入口文件（若有）的 sha256，两者都记进 registry；任一不符即
拒绝加载。校验失败是「拒绝」，不是「警告后继续」。

下列写法一律拒绝加载，不猜意图：

- 没有 `entry` 却填了 `actions`——静态插件没有执行体，动作无法实现；
- 没有 `entry`、没有 `routes`、也没有 `public/`——没有任何可用的出口，装了也没有效果；
- `runtime: nodejs` 却没有 `entry`；
- `entry` 指到包外（绝对路径、`..` 逃逸、符号链接穿出包根）；
- `runtime` 取值不在 `default` / `nodejs` 之内（含写成引擎名 `goja`、`quickjs`，以及被废弃的
  `none` / `embedded`——都不是 manifest 词汇）；
- `httpProxy: "dynamic"` 却不是 `runtime: nodejs`——内嵌引擎不能自起 HTTP 服务；
- `httpProxy` 填了既不是 `dynamic`、也不是合法 `http`/`https` URL 的值（如 `ftp://...`）——拒绝加载，不猜意图。

`default` 的 `entry` 是**源码**入口（可带 `import`），宿主用 esbuild 就地 bundle 成单文件
IIFE 后再进引擎；原始文件不直接进引擎，也不允许在运行期再读源码。
`runtime: nodejs` 的 `entry` 不 bundle，交给 `node <entry>` 直接执行，走 Node 自己的模块解析。

## 5. 生命周期与失败策略

```
installed → verified → built → loaded → initialized → ready
                                        ↘ degraded → stopped → quarantined
```

| 阶段 | 超时 | 失败处理 |
|---|---|---|
| 校验 | — | 拒绝加载，记审计日志 |
| 构建（`default` 且有 `entry`） | 30s | 标记 `build_failed`，保留上次成功产物 |
| `init` | 10s | 视为加载失败；不注册路由 |
| 处理请求 / 动作 | 3s（动作默认 5s） | 中断本次调用，返回 `504` |
| `deinit` | 10s | 强制销毁，记 warn |

- 静态插件（`default` 且无 `entry`）跳过 `built` 与 `init`，`verified` 之后直接 `ready`。
- 依赖顺序按 `requires` / `actions` 拓扑排序；有环直接拒绝并点名参与的插件，不做「尽力启动」。
- 连续 3 次启动失败进入 `quarantined`，路由按「不存在」处理（见第 10 节），不返回内部状态。
- 热重载仅非生产开启：重建 → 新建执行体 → 切换指针 → 旧执行体 `deinit` 后销毁；
  新版本任何一步失败都保留旧版本继续服务。
- 卸载顺序固定：停调度 → 摘路由 → `deinit` → 销毁执行体。顺序反了会出现「路由还在、
  执行体已经没了」。
- `runtime: nodejs` 且宿主找不到 Node 可执行文件：不阻塞加载，插件进 `degraded`，
  路由不注册（`404`）；日志给一条明确的「node not found」，不要报成插件 bug。

## 6. 桥接协议

- 动作名：`^[a-z][a-z0-9]*(\.[a-z][a-z0-9]*)+$`，如 `crm.customer.get`、`whatsapp.send_text`。
- 调用：`ctx.call(action, payload) -> Promise`；`payload` 与结果只能是 JSON 可序列化的值，
  过桥一律 JSON 字符串，宿主侧限 1MB。
- 未知动作返回 `unknown action: <name>`，映射为 `500`（这是部署配置错误，不是调用方错了）。
- 只有 `requires` 里声明过、且权限允许的动作可被调用；越权按 `403` 处理并记 warn。
- 动作在同一执行体内**串行**：每个插件一个 goroutine 消费自己的邮箱，一个执行体一把锁。
  并发由宿主在多个插件之间提供，插件内部不并发。
- 内嵌引擎的 Promise 需要宿主泵：宿主 resolve 后必须再进入一次执行才会 drain 微任务。
  泵的时机写在本节，实现里不要发明第二种。
- 插件之间不直接引用，只能通过动作；动作注册表在 `bootstrap` 构建，运行期只读。
- 静态插件可以不声明 `routes`：`routes[].action` 映射宿主动作，`public/` 静态资源无须声明
  即可访问，只有 `public/` 的插件是完全合法的形态。
- 执行体的选择只看「`runtime` + 有没有 `entry`」，**不做运行期探测**：一个动作归属于哪个
  执行体在加载时确定，之后不变。原因见第 8.2 节。

## 7. 权限

| 权限串 | 语义 |
|---|---|
| `net:http` | 允许任意出站 HTTP |
| `net:http:<host>` | 只允许该主机；按段边界匹配 |
| `net:tls:insecure` | 允许跳过证书校验，**不**由 `net:http` 隐含 |
| `fs:read:<dir>` / `fs:write:<dir>` | 只在该目录内，路径先规范化再判包含；**不含**包内 `public/` |
| `cache` | 读写宿主缓存命名空间 |
| `job:schedule` | 注册定时任务 |
| `action:call:<action 或前缀>` | 调用指定动作（仍需在 `requires` 里声明） |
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

- **编译目标定在最低公共子集**：`bundle: true`，单文件 IIFE，`globalName: "__plugin"`，
  入口导出 `onInit(ctx)`；默认 `es2020`，报 `Async generators are not supported` 时回退
  `es2017`。这份产物在 quickjs 上也能跑，反过来不成立，所以以它为准。
- **插件不得依赖引擎私有特征**：`Error.stack` 的具体格式、引擎名、隐式类型转换行为都不可
  依赖。测试里断言错误只看 `code` 与 `message` 前缀，不看 stack 文本。

管线细节：拒绝 `import` / `export` / `import.meta` / 动态 `import()` 进入引擎，顶层 `await`
由构建器包一层；磁盘只缓存 bundle 源码（key = sha256），编译产物只在进程内缓存；
**不要提「编译成 ES5」**，esbuild 不支持降级到 ES5，也没有引入 Babel 的计划。

宿主注入的全局：`fetch`、`URL`、`TextEncoder`、`structuredClone`、`queueMicrotask`、
`setTimeout`、`console`、`crypto`、`atob`、`process`（裁剪版）。**没有注入的全局就是不存在**，
不要假设 `require` 可用；插件里出现 `node:*` 或 `require(` 在构建期即报错。

超时用 `Interrupt` + wall-clock deadline。goja 没有内存硬上限，接受这一风险，靠 payload
上限、调用超时与「插件只装可信来源」控制；引擎适配层保留可选的 `SetMemoryLimit`，
goja 实现返回 `ErrUnsupported`，将来换实现即可生效。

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

### 8.3 `nodejs`：显式的 Node 子进程

只有确实需要 Node 生态的插件才写 `runtime: nodejs`，它是**显式豁免**，不是默认路径。

- 帧协议：NDJSON over stdio，请求 `{"id":1,"method":"init","params":{}}`，响应
  `{"id":1,"ok":true,"result":{}}`，通知 `{"method":"log","params":{}}`。
- 生命周期：心跳 15s，连续 3 次失败重启，退避 1s/2s/4s…上限 60s，连续 5 次失败进 `quarantined`。
- 环境：显式给出全部需要的环境变量，**不继承宿主环境**；Windows 按进程组回收。
- 宿主找不到 Node 可执行文件：插件 `degraded`（见第 5 节），不在启动期报硬错误。
- 同一个插件不要同时声明内嵌入口和 `nodejs` 入口：`runtime` 单值，一个插件一个执行体。
  需要「轻量部分在沙箱、重量部分在 Node」时，**拆成两个插件**，通过 `action:call:` 互相调用。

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
的模型（第 8.3 节）装不下。这类插件进入 **http proxy 模式**：宿主把 `/x/<plugin>/*`
整段反代到一个 HTTP 目标地址（`httputil.ReverseProxy`），忽略 `public/` 与 `routes`。
进入方式有两条，语义一致：

**路径一（静态配置）**：manifest 声明 `httpProxy: "<url>"`。目标由**外部进程**承载
服务（可以是任意语言写的独立服务），宿主直连该地址，不为本插件拉起任何子进程——
插件代码完全不参与请求处理。

**路径二（动态通知）**：manifest 声明 `httpProxy: "dynamic"`（只接受 `runtime: nodejs`）。
插件的 `entry` 自起 HTTP 服务（监听 `127.0.0.1` 的任意端口），在**启动时限内**经
宿主注入的 `__plugin.httpProxy(url)` 把服务地址通知宿主：

  ```js
  const server = app.listen(0, '127.0.0.1', () => {
    __plugin.httpProxy(`http://127.0.0.1:${server.address().port}`);
  });
  ```

**共同语义**：

- 反代前缀已剥掉（`/x/<plugin>/api/x` → `/api/x`，原前缀记在 `X-Forwarded-Prefix`）；
  反代前宿主已完成统一登录 / CSRF 鉴权，会话 cookie 不透传。
- **通知时限**（仅路径二）：插件启动后必须在时限内（配置 `plugins.http_proxy.notify_timeout`，
  默认 15s）通知，超时未通知或启动即退出 → `degraded`，走 degraded 重试链路恢复；
  通知只接受 `http://127.0.0.1` / `http://localhost` 目标，其他协议或主机一律拒收。
- **空闲回收**（仅路径二）：连续无请求超过时限（`plugins.http_proxy.idle_timeout`，
  默认 10 分钟）的子进程被停掉并落 degraded，下一次请求重新拉起——长驻进程不是常驻
  成本。路径一没有子进程，不参与空闲回收。
- **失败语义**：路径二的子进程意外退出 → 立即 degraded（路由 404），不拖垮其他插件；
  路径一目标不可达按反代自身的 502 语义透出。
- **不支持退出 proxy 模式**：`__plugin.httpProxy(url)` 通知后地址固定，插件进程退出
  即 degraded；空串不退出。要换实现就升级插件整包重载。
- `__plugin.httpProxy` 是**按协议分发的入口**：动作名与 manifest 配置项同名，将来支持
  其他协议（如 stdio、unix socket）时按协议分发，当前只支持 `http`，参数是 URL 字符串。
- 内嵌引擎（`default`）注入的 `__plugin.httpProxy` 是**显式拒绝桩**——调用即抛
  「内嵌引擎不支持」；manifest 校验（第 4 节）会先拒绝 `default` + `dynamic` 的组合。

## 9. 包内静态资源（`public/`）

宿主只约定一个目录：`public/`，随包分发并计入 ZIP 的 sha256。只要包内有这个目录，宿主就
按插件 ID 把它挂到 `/x/<plugin>/public/`，**直接可读**——不声明 `routes`、没有
`entry`、静态插件，都能读。插件自己的其他资源（模板、提示词、i18n 等）由作者自行处理——
内联进 bundle，或放进 `public/`；宿主不提供私有只读目录，也不为它设计任何读接口。

`public/` 的挂载与限制：

- 路径：`/x/<plugin>/public/<path>`，**永远可读，不需要在 `routes` 里声明**，
  也不需要插件有 `entry` 或任何代码。`public` 因此是插件内的保留段，manifest `routes`
  不得再声明以它开头的路径。
- 只允许 `GET` / `HEAD`；其他方法 `405`。
- 路径以 `/` 结尾时取 `index.html`；不存在则 `404`。**禁止目录列表。**
- `Content-Type` 按扩展名推定，未知用 `application/octet-stream`；不允许按内容嗅探。
- 响应带 `ETag`（文件 sha256）与 `Cache-Control: no-cache`——升级插件后 URL 不变，
  不能让客户端吃到旧的 bundle。
- 静态响应**是本体系唯一不套成功 JSON 的出口**，但仍写 `X-Request-ID`；错误仍按 `{message, code?}` 形状。

配额（超限拒绝加载，不静默截断）：单文件 8MB、文件数 512、`public/` 合计 32MB。

## 10. 路由与对外契约

- 插件路由统一挂在 `/x/<plugin>/...`，`x` 是保留段，任何核心资源都不得占用。
  **旧段 `/api/x/<plugin>/...` 已整体废弃删除**，不要与 `/x/` 混淆。
- **裁决统一由宿主在同一前缀下完成**，按 manifest 的 `httpProxy` 字段分三种情况：
  1. httpProxy 插件（`httpProxy` 是合法 URL 或 `dynamic` 且已通知）：忽略 `public/` 与
     `routes`，`/x/<plugin>/*` **整段反代**到目标地址（第 8.5 节）。宿主反代前已完成
     统一登录 / CSRF 鉴权，插件收到的是已鉴权请求；宿主会话 cookie 不透传。反代剥掉
     `/x/<plugin>` 前缀（原前缀记在 `X-Forwarded-Prefix`）；`dynamic` 未通知或进程不在
     → `404`（与未启用同形）。
  2. 其余插件：`/x/<plugin>/public/<path>` 是包内静态出口（第 9 节）；
  3. `/x/<plugin>/<path>` 按 manifest `routes` 匹配后分派到动作；未声明的路径按 404 处理。
- 只有 manifest `routes` 里声明过的路径会被注册（`public/` 与 httpProxy 反代除外）；
  `public/` 是唯一不需要声明、也无须插件代码参与就能读的出口：只要包内有 `public/`，
  `/x/<plugin>/public/<path>` 立即可读，与 `runtime`、有无 `entry`、有无 `routes` 都无关。
- 插件只返回业务数据，状态码仍由 `envelope` 与 `pkg/errs` 统一生成，成功为裸 JSON；
  插件自己写 JSON 或挑状态码一律视为 bug（httpProxy 反代插件除外：整段转发后响应
  形状由插件自己负责，错误仍按 `{message, code?}`）。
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

宿主实现必须覆盖（缺一条就不算完成）：

1. 哈希不符、包结构非法 → 拒绝加载；
2. `runtime` 与 `entry` 不自洽（`nodejs` 缺 `entry`、无 `entry` 却填 `actions`、
   `runtime` 写成引擎名或废弃的 `none` / `embedded`）→ 拒绝加载；
3. `entry` 逃出包根、无 `entry` 且 `routes` 与 `public/` 都为空 → 拒绝加载；
4. 插件被禁用 → 路由 404、动作不可调用；
5. `onInit` 抛错 → 不注册路由，核心可用；
6. `while(true){}` 被中断，`504` 在超时预算内返回；
7. 未声明的动作 → `unknown action: <name>`；
8. 越权动作 / 越权网络 / 越界路径 → 拒绝并记 warn；
9. 热重载失败 → 旧版本继续服务；
10. 路由未在 manifest 声明 → 404；
11. 插件路由的错误与核心同为 `{message, code?}` 形状；
12. `public/` 下 `..` 逃逸 → 拒绝；目录路径无 `index.html` → `404`；
13. `public/` 超配额 → 拒绝加载；
14. 插件源码出现 `node:*` / `require(` 的 `default` 插件 → 构建期报错（不能留到运行期）；
15. `runtime: nodejs` 且 `plugins.node.binary` 不可执行 → 插件 `degraded`，核心与其他插件
    正常服务；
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
