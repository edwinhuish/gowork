# 插件开发指南

本指南回答三个问题：插件包长什么样、`definePlugin` 里写什么、宿主怎么把请求分发给插件。
宿主的装载管线、生命周期状态机、配置与部署见 [plugins.md](plugins.md)。
分层、错误码、配置前缀等通用规则沿用本端 `AGENTS.md`。

## 1. 快速上手：你的第一个插件

一个插件就是一个目录。新建 `hello/`，里面放一个 `index.ts`：

```ts
import { definePlugin } from "@edwinhuish/gowork-plugin-sdk";

export default definePlugin({
  name: "hello",
  version: "1.0.0",
  setup(app) {
    app.router.get("/greet", (ctx) => ctx.json({ message: "hello" }));
  },
});
```

放进宿主的插件目录，重启后访问 `GET /x/hello/greet`，得到：

```json
{ "message": "hello" }
```

就这么多。归纳一下，写插件只需要掌握四件事：

- 插件 = 一个目录 + 入口文件 `index.{ts|js|cjs|mjs}`；
- 入口 `export default definePlugin({...})`；
- `setup(app)` 里往 `app.router` 注册路由：handler 拿统一上下文 `ctx`，构造响应值并
  `return`，路由自动挂到 `/x/<插件名>/` 前缀下；
- 可选放一个 `public/` 目录，里面的文件按原路径直接对外可读（第 7 节）。

## 2. 插件包与 definePlugin

### 2.1 目录形态

```
<name>/
  index.{ts|js|cjs|mjs}    必填。入口文件
  public/                  可选。静态资源根，整个目录按原路径对外可读（第 7 节）
```

就这两项，没有别的约定文件。插件的全部元数据来自 `definePlugin` 的实参。

### 2.2 definePlugin 的字段

| 字段 | 必填 | 说明 |
|---|---|---|
| `name` | 是 | kebab-case，全局唯一；同时是对外路由段（`/x/<name>/...`）与日志字段 |
| `version` | 是 | semver |
| `setup(app)` | 否 | 拿到 `app`，注册路由、反代与生命周期钩子（第 6–8 节）；纯静态插件可以不写 |
| `runtime` | 否 | `default`（省略即此值）/ `nodejs`，语义见第 3 节 |
| `permissions` | 否 | 权限路径白名单（第 4 节）：声明即接口，路径与代码调用路径 100% 一致，未声明一律不授予 |
| `minHostVersion` | 否 | 宿主版本低于此值时不加载插件 |

三样东西**不在** definePlugin 里声明：

- `entry`：不声明。宿主按目录约定自动发现 `index.{ts,js,cjs,mjs}`，找不到即装载失败；
- 路由与反代清单：不声明。对外出口全部在 setup 里用 `app.router` 写出来（第 6、7 节）；
- 动作映射：不声明。需要业务数据时按 `permissions` 声明能力路径，在代码里直接调用
  （第 4、5 节）。

## 3. runtime：default 与 nodejs

插件只有一个分类维度：`runtime`，两个取值。

| `runtime` | 执行体 | 适合 |
|---|---|---|
| `default`（省略即此值） | 宿主进程内的沙箱 | 常规业务：注册路由、发静态资源、调用宿主动作 |
| `nodejs` | 独立 Node 子进程 | 需要常驻 socket / 长连接 / 流式响应（SSE），或依赖 Node platform API |

- `default` 的语义是「受宿主约束的进程内 JS」：请求经 `app.router` 分发，单次调用模型。
  内嵌引擎是纯计算沙箱，只注入 `console`、计时器桩、`btoa`/`atob`；Node 基础能力（`require` / `Buffer`）与 platform API（文件 / 网络 /
  子进程）都不提供，Node 内置模块构建期即报错。
- `nodejs` 是显式豁免：插件自起本机 HTTP 服务，用 `app.router.httpProxy` 把路由段交给它
  （6.5 节），部署方保证运行环境有 Node。

**流式与大文件边界。** `default` 的响应模型是内存级纯值描述符：handler 构造出完整响应
对象（6.6 节），宿主整体一次性写出，请求/响应体上限 1MB、调用超时 3s（6.7 节），不支持
流式写入。以下需求一律走 `nodejs` + `httpProxy` 模式——插件自起本机 Node HTTP 服务承接
传输（Node 原生流式能力），`httpProxy` 把路由段整条交给它：

- 动态鉴权后下发大文件（超过 1MB 的下载与导出）；
- 长连接（WebSocket 类常驻 socket）；
- 直接输出 SSE 流媒体。

需要插件级前置校验（如按 query 验签）时，在声明 `httpProxy` 之前挂 `app.router.use`
中间件、按 `ctx.req.path` 拦截（6.3、6.5 节）。一个插件只有一个 runtime：轻量业务放
default 插件，流式出口放 nodejs 插件——需要「轻量部分在沙箱、重量部分在 Node」时，
拆成两个插件。

## 4. 权限：声明即接口（路径同构）

权限模型只有一条规则——**声明即调用**：`definePlugin` 的 `permissions` 数组里声明的权限
路径，与插件代码里 `app`（以及请求 `ctx` / 生命周期 `lctx`，第 5 节）上的调用路径
**100% 一致**。声明 `"crm.customer.read"`，代码里就可以直接 `await app.crm.customer.read(id)`；
未声明的路径在调用时直接抛权限拒绝异常。没有独立的权限串语法、没有映射表——permissions
里写什么，app 上就有什么。

**系统保留命名空间**：以下权限路径被系统内核能力占用，业务模块（`crm.*`、`erp.*` 等）
严禁占用。业务能力用自有路径命名（如 `crm.customer.*`），与保留段互不重叠：

| 权限路径 | 调用 | 功能 |
|---|---|---|
| `storage.read` | `await app.storage.read(key)` | 读插件私有存储：键值数据按插件自动隔离，插件只能看到自己写入的内容 |
| `storage.write` | `await app.storage.write(key, value)` | 写插件私有存储：宿主落库持久化，重启不丢；单值上限 64KB |
| `fs.read` | `await app.fs.read(path)` | 读插件专属隔离目录内的文件；path 是隔离目录内的相对路径，宿主用 `os.Root` 锁定，穿越即拒绝 |
| `fs.write` | `await app.fs.write(path, data)` | 写插件专属隔离目录内的文件（同上）；适合生成导出文件、缓存中间产物 |
| `exec.ffmpeg` | `await app.exec.ffmpeg(['-i', 'in.mp4', 'out.mp4'])` | 调用宿主白名单内的外部受控程序 ffmpeg；**必须传参数数组**，不支持 Shell 管道与命令拼接，路径类参数被宿主重写锁定在插件沙箱目录内 |
| `jsenv.create` | `const w = await app.jsenv.create('/workers/task.js')` | 创建独立 JS 运行环境：宿主平级托管（不在 QuickJS 里嵌套子实例），仅加载包内静态脚本路径；`postMessage` / `onMessage` 通信，用毕 `terminate()` 释放 |
| `websocket.connect` | `await app.websocket.connect(url)` | 建立对外 WebSocket 连接：仅允许公网域名（宿主防 SSRF 管控）；返回的实例（`send` / `close`）继承创建时权限 |
| `http.request` | `await app.http.request(options)` | 发起对外 HTTP 请求：仅允许公网域名，内网与云元数据地址一律阻断 |

规则：

- **白名单语义**：未声明的权限一律不授予。permissions 开放的是调用资格；宿主没有登记的
  能力路径，即使声明了也调不通——能力本身以宿主登记为准（第 5 节对照表）。
- **路径即方法路径**：逐条精确声明，没有通配符与前缀展开；声明 `"crm.customer.read"`
  只开放 `app.crm.customer.read` 这一个调用点。
- `public/` 的读取不需要任何权限：它由宿主直接对外提供，不经过插件代码（第 7 节）。

## 4.1 身份透传：`/x/` 已鉴权，身份在请求头里

宿主的 `/x/` 挂载点统一完成登录鉴权（与业务接口同一套 Bearer/cookie + CSRF 口径），
进插件之前把已鉴权身份写进请求头（`HTTPRequest.headers` 与反代目标看到同一组）：

| 头 | 语义 |
|---|---|
| `x-user-id` / `x-user-name` / `x-user-role` | 登录用户 id / 姓名 / legacy 角色 |
| `x-team-id` | 所属团队（users.team_id）；插件取团队键用它，缺省 `default` |
| `x-iam-source` | IAM 来源（platform / iam / legacy_compatibility） |
| `x-iam-permissions` | IAM 权限码，multi-value；宿主合并为**逗号分隔**，插件侧 split + trim |

凭据不下发：会话 Cookie 被宿主剥除，原始 JWT 不进插件——插件拿到的是判定结果。
权限判定示例（ai / documents 同款）：`canManage = x-iam-permissions 含 system.settings.manage`
（与宿主服务端同码表）。测试直调宿主 Handler（未包 Auth）时没有这些头，插件按匿名处理。

## 5. 调用能力：app.<权限路径>(...)

声明了权限路径，就可以在插件代码里按同路径调用对应 API。三处入口拿到的是**同一套能力
命名空间**，签名与行为完全一致：

| 入口 | 用在哪 |
|---|---|
| `app.<路径>(...)` | 手上只有 app 的场合：setup 内、后台定时器 `setInterval` 等无请求上下文的异步回调 |
| `ctx.<路径>(...)` | 路由 handler、中间件与 error 钩子内。宿主自动绑定当前请求的追踪与鉴权上下文（`X-Request-ID`、用户身份），业务函数之间不需要层层透传任何对象 |
| `lctx.<路径>(...)` | start / stop 生命周期钩子内：LifecycleContext 挂载同一套能力（9.2 节） |

规则：

- **路径同构**：调用路径与 `permissions` 声明的路径逐字一致——
  `permissions: ["crm.customer.read"]` ↔ `await app.crm.customer.read(id)`；
- **未声明即拒绝**：调用未声明的路径直接抛权限拒绝异常（try/catch 处理；未经声明的
  命名空间在 app 上不存在，值为 `undefined`）；
- payload 与返回值各限 1MB；返回值为 JSON 对象（`Promise`）；
- 动作调用串行执行：同一插件内多个并发调用排队处理，不需要也不应该在插件内自建锁；
- 失败抛错（能力不存在、参数无效、无权限等），用 `try/catch` 处理。

宿主已登记的业务能力（正本清单在宿主 `bootstrap.registerPluginActions`，加能力先改那里）：

| 权限路径 | 调用 | 返回 | 语义 |
|---|---|---|---|
| `crm.customer.list` | `app.crm.customer.list(scope?)` | `{customers: [...], mineCount, publicCount}` | 客户只读清单（宿主可见性口径） |
| `crm.customer.get` | `app.crm.customer.get(id)` | 客户对象 | 单客户；不存在 / 无权 → 404（catch 到） |
| `crm.customer.read` | `app.crm.customer.read(id)` | 客户对象 | `crm.customer.get` 的路径同构别名 |
| `storage.read` | `app.storage.read(key)` | 值 | 插件私有存储读（按插件自动隔离；未落库 → 404） |
| `storage.write` | `app.storage.write(key, value)` | `{ok: true}` | 插件私有存储写（value ≤ 64KB） |

```ts
// 路由内：ctx.crm.customer.get 自动带上本次请求的追踪与鉴权上下文
app.router.get("/customers/{id}", async (ctx) => {
  const customer = await ctx.crm.customer.get(ctx.req.param("id"));
  return ctx.json(customer);
});
```

### 5.1 系统能力入参约定

| 能力 | 调用 | 说明 |
|---|---|---|
| `fs.read` / `fs.write` | `await app.fs.read(path)` / `await app.fs.write(path, data)` | 仅限插件专属隔离目录；path 是隔离目录内相对路径，宿主 `os.Root` 锁定，穿越即拒绝 |
| `exec.ffmpeg` | `await app.exec.ffmpeg(['-i', 'in.mp4', 'out.mp4'])` | **必须传参数数组**；不支持 Shell 管道符或任意命令拼接；路径类参数由宿主锁定在插件沙箱目录内 |
| `jsenv.create` | `const worker = await app.jsenv.create('/workers/task.js')` | 仅支持加载包内静态脚本路径（禁止动态代码字符串）；`postMessage` / `onMessage` 通信，用毕 `terminate()` 释放 |
| `http.request` | `await app.http.request(options)` | 仅允许外部公网域名；内网 / 云元数据地址一律阻断 |
| `websocket.connect` | `await app.websocket.connect(url)` | 同上；返回的实例（`send` / `close`）继承创建时权限，无需额外声明 |

## 6. 路由与请求分发

### 6.1 一个前缀，两级裁决

插件对外统一挂在 `/x/<name>/...`（`x` 是保留段，核心资源不得占用）。setup 里注册的路由
路径都相对这个前缀：`app.router.get("/greet", ...)` 对外就是 `GET /x/<name>/greet`。

每个请求按固定顺序裁决：

1. **静态优先**：`/x/<name>/<path>` 在包内 `public/` 下有对应文件 → 直接返回文件（第 7 节），
   不再进路由；
2. **路由匹配**：静态未命中 → 在 setup 注册的路由里匹配。普通路由与反代路由
   （6.5 节）在同一个匹配池里、优先级相同，按注册顺序先命中先得；
3. 未命中 → `fallback`；未注册 fallback 默认 `404 {message:'not found', code:'NOT_FOUND'}`。

### 6.2 普通路由

```ts
app.router.get("/notes/{id}", (ctx) => ctx.json({ id: ctx.req.param("id") }));
```

- 方法注册器：`get` / `post` / `put` / `patch` / `delete` / `all`（`all` 任意方法命中）。
- handler 签名统一 `(ctx) => ResponseValue | Promise<ResponseValue>`：`ctx` 是本次请求的
  统一上下文（6.6 节），构造响应值并 `return` 它。
- 路径参数用 `{param}` 语法，匹配后经 `ctx.req.param(name)` 取；query 不参与匹配（只看路径段）。
- 同一路径方法不符返回 `405`（带 `Allow` 头，收集该路径全部已注册方法）。

### 6.3 中间件：use(ctx, next)

```ts
app.router.use((ctx, next) => { ... });
```

`use(fn)` 注册中间件，两参 `(ctx, next)`，在路由匹配**之前**执行（此时未命中具体路由，
`ctx.req.param(name)` 全部返回 `undefined`），按注册顺序串链：

- `next()` 放行到链上剩余部分，**返回内层产出的响应值**（`ResponseValue |
  Promise<ResponseValue>`，含后续中间件与路由 handler 的产出）——不是无内容的
  `Promise<void>`；
- 前置短路：不调 `next()`，直接 `return` 自己的响应（如 OPTIONS 预检
  `return ctx.empty(204)`、鉴权失败 `return ctx.status(401).json(...)`）；
- 后置改写：`const res = await next()` 拿到内层响应值——它是纯数据对象（6.6 节），
  可整体复制修改，改完 `return` 新对象（统一追加响应头、包装 JSON 信封）。不存在
  Web `Response` 流一次性消费导致的 `Body is unusable` 问题；
- 链上任何同步 throw 或 Promise reject 均终止本次分发，进错误处理（6.4 节）。

没有路径限定、没有子路由器挂载：需要「只对某段路径生效」时在中间件里用 `ctx.req.path`
自行判断；需要分组路由时用 `createRouter(prefix)`（9.3 节）。handler 与中间件共享同一个
`ctx`（6.6 节）：中间件要向下游传请求侧信息（如解析出的用户身份），直接写
`ctx.req`（约定私有字段前缀 `_`）即可，不需要经 `next()` 传参。

### 6.4 错误处理：app.on("error", ...)

```ts
app.on("error", (err, ctx) => { ... });
```

链上任何同步 throw 或 Promise reject 均终止本次分发，交给 `app.on("error", fn)`
注册的**全局错误处理**（注册在 app 上，不在路由器上）：

- `fn` 第二个参数是本次请求的 `ctx`（Context，6.6 节）：直接
  `ctx.status(500).json(...)` 构造错误响应，或读 `ctx.req.path` 记录错误现场；
- 返回响应值即作为本次 HTTP 响应；未返回合法响应值（如返回 `undefined` / `null`）或
  再抛错 → 宿主兜底 `500 {message:'internal error'}`，真实原因只进日志；
- 多次注册以最后一次为准——error 是兜底责任人，覆盖而非叠加；未注册 → 同样默认 500。

### 6.5 反代路由：app.router.httpProxy

需要桥接外部系统，或（nodejs 插件）把请求交给自己的常驻服务时，把某段路径整条交给一个
HTTP 目标——反代是**路由级**出口：

```ts
app.router.httpProxy(route: string, targetUrl: string)
```

```ts
app.router.httpProxy("/db", "http://127.0.0.1:5433");
```

- 第一个参数是与普通路由同一套规则的 route（可含 `{param}`），第二个参数是目标 URL。
  反代路由与普通路由同优先级、同一匹配池；**命中即整条转发，不再进入插件的任何代码**。
- 转发按命中路径进行：目标收到 `targetUrl + 命中 route 之后的剩余路径`。上例请求
  `/x/<name>/db/query` → 转发 `http://127.0.0.1:5433/query`；原插件前缀记在
  `X-Forwarded-Prefix`。
- targetUrl 必须是合法的 `http://` / `https://` URL；端口可省略，省略时按协议取缺省值
  （http → 80，https → 443）。端口 0 是无效值，拒绝。
- 一个插件可声明多条反代路由指向不同目标；同一 route 重复声明以最后一次为准。
- 反代前宿主已完成统一登录 / CSRF 鉴权，会话 cookie 不透传。
- 插件级前置校验必须在 `app.router.use` 中间件里做：中间件在路由匹配之前执行（6.3 节），
  按 `ctx.req.path` 判定是否放行——命中反代后插件代码不再参与，事后拦不住。

两种典型用法：

```ts
// default 插件：桥接外部系统（服务由外部进程承载）
export default definePlugin({
  name: "grafana-bridge",
  version: "1.0.0",
  setup(app) {
    app.router.httpProxy("/grafana", "https://grafana.internal.example.com:3000");
  },
});

// nodejs 插件：把某段路径交给自己在 start 钩子里起的本机服务
export default definePlugin({
  name: "relay",
  version: "1.0.0",
  runtime: "nodejs",
  setup(app) {
    app.router.httpProxy("/stream", "http://127.0.0.1:24331");
    let server;
    app.on("start", () => {
      server = createServer((req, res) => { /* SSE / 长连接 / 大文件下载 */ });
      server.listen(24331, "127.0.0.1");
    });
    app.on("stop", () => server?.close());
  },
});
```

大文件下载、长连接、SSE 都属于第二种模式：nodejs 插件用 Node 原生流式能力承接传输，
宿主只负责把路由段转发进来（第 3 节）。

### 6.6 统一上下文 ctx

`ctx` 是按请求新建的统一上下文（类型 `Context`），路由 handler、中间件与
error 钩子拿到的是同一个对象：请求收拢在 `ctx.req` 下，响应构造器平铺在 `ctx` 顶层，
能力命名空间同样挂载（`ctx.crm.customer.get(...)` 等，与 `app` 同路径，第 5 节）。

`ctx.req`（类型 `Request`，hono 风格；宿主组装下发，便捷方法由 SDK 注入）：

| 成员 | 说明 |
|---|---|
| `path` / `url` / `method` | 属性仅这三个：路径（无 query）、完整地址（含 query）、方法 |
| `param(name)` | 取单个路径参数（`{param}` 匹配后注入），不存在返回 `undefined` |
| `query(name)` | 取单个查询参数（多值取第一个），不存在返回 `undefined` |
| `queries(name)` | 取查询参数全部值 `string[]`，不存在返回 `undefined` |
| `header(name)` | 大小写不敏感读请求头，不存在返回 `undefined` |
| `json()` | 请求体按 JSON 解析；空体 / 非法 JSON 返回 `undefined`（不抛错） |

原始过桥记录（headers / 原始 query / params / body 文本）不对插件暴露——一律经上述
取值方法访问。

响应构造器（终端构造器直接产出响应值，handler `return` 它）：

- 终端构造器：`ctx.json(data, init?)`（Content-Type 默认 `application/json; charset=utf-8`）、
  `ctx.html(html, init?)`、`ctx.text(str, init?)`（Content-Type 默认
  `text/plain; charset=UTF-8`）、`ctx.binary(bytes, init?)`（二进制，`bytes` 为
  `Uint8Array | ArrayBuffer`，宿主按字节直通，默认 `application/octet-stream`）、
  `ctx.file(path, init?)`（文件引用：`path` 是插件包内相对路径，宿主按插件目录读盘
  直写客户端——字节不进沙箱，因此**不受 1MB 响应体配额约束**：小文件整写，大文件
  流式下发，是 default 插件下发包内大文件的合规出口；路径穿越 / 缺文件折叠 `500`，
  Content-Type
  缺省按扩展名推定）、`ctx.redirect(location, status?)`（默认 302）、
  `ctx.empty(status?)`（默认 204）、`ctx.send(body?)`（对象 → json、字符串 → text/html、
  空 → 空响应体）、`ctx.sendStatus(code)`（code + 状态短语，`text/plain`）。
- 链式草稿：`ctx.status(code)` / `ctx.header(name, value)`（设置响应头）/ `ctx.type(ct)`
  （短名自动展开），返回新草稿，终端构造器收口；每次链式调用新建草稿，互不污染。
- 请求级变量（Hono Context 对齐）：`ctx.set(key, value)` 存、`ctx.get(key)` 取
  （不存在返回 `undefined`），仅在本次请求生命周期内有效（中间件 → handler → 错误链
  共享同一存储，请求间隔离）。`ctx.set` 返回 `ctx` 自身可链式调用。**与响应头无关**：
  设头用 `ctx.header(name, value)`。

**响应值是纯数据对象**：`{status, headers?, body?, file?}`，其中 `body` 为 `string`
（UTF-8 文本直通）或 `Uint8Array` / `ArrayBuffer`（字节直通，`ctx.binary` 产出——宿主
按字节过桥，零膨胀，不经 base64）；`file` 为插件包内相对路径（`ctx.file` 产出，与
`body` 互斥）。它是内存级描述符而非流——中间件后置改写（6.3 节）与 error 钩子
（6.4 节）直接读写它，宿主拿到后一次性写出。

`ctx` 随请求结束失效：不要把它存进模块级变量，也不要在生命周期钩子里引用。生命周期
钩子（`start` / `stop`）的入参是另一个轻量类型 **`LifecycleContext`**：仅挂载能力
命名空间（第 5 节），没有 `req` 与响应构造器——类型层面挡住「在生命周期里碰请求」
的误用（9.2 节）。

### 6.7 宿主管治

- **请求体上限 1MB**：超出 `413`；响应体（`body` 为 string / `Uint8Array` /
  `ArrayBuffer`）同样不得超过 1MB，超出折叠 `500`——这条配额保护的是过桥进宿主内存
  的帧体 / Export 字节。`ctx.file` 引用的文件字节不经过沙箱（帧里只有路径），**不受
  此限**：≤1MB 整写、>1MB 流式下发。其余响应是内存级纯值描述符（6.6 节），不支持
  流式写入——大文件下发用 `ctx.file`（包内文件）或 `nodejs` + `httpProxy`（动态
  生成 / 包外文件）（第 3 节、6.5 节）。
- **调用超时**（默认 3s）：超时中断执行体，返回 `504`。
- **`X-Request-ID` 归宿主**：入站有则回显，否则宿主生成；插件写的同名头被覆盖。
- **`Set-Cookie` 被丢弃**并记 warn——插件不下发会话凭据。
- **`Content-Type` 缺省 `application/octet-stream`**（ctx 构造器都带默认值，通常触不到这条）。
- **框架层错误（413 / 504 / 500）走 `{message}` envelope**；其余状态码与响应体形状
  全由插件自定——插件是自己路由的唯一责任人。

## 7. 包内静态资源（`public/`）

宿主只约定一个目录：`public/`。包内有这个目录，宿主就把它整个挂到插件前缀的根部：
`/x/<name>/<path>` 直接对应 `public/<path>`，**不需要插件写任何路由或声明**：

```
public/index.html        →  GET /x/<name>/                    （路径以 / 结尾取 index.html）
public/logo.png          →  GET /x/<name>/logo.png
public/css/app.css       →  GET /x/<name>/css/app.css
```

- 纯静态优先级最高：静态命中即返回文件，不再进路由匹配（6.1 节）。
- 只允许 `GET` / `HEAD`，其他方法 `405`；目录列表禁止；文件不存在 → 落到路由匹配（6.1 节），
  路由也未命中才 404。
- `public/` 是插件内的保留段——**对外 URL 里没有 `public` 这一级**。插件自己注册的路由
  不要与 `public/` 下的实际文件同名：静态优先，同名路由永远到不了。
- 静态响应带 `ETag` 与 `Cache-Control: no-cache`——升级插件后 URL 不变，
  客户端不会吃到旧 bundle。
- `Content-Type` 按扩展名推定，未知用 `application/octet-stream`；静态响应原样吐出文件，
  不套 JSON；仍写 `X-Request-ID`，错误按 `{message, code?}` 形状。
- 配额超限时插件无法加载：单文件 8MB、文件数 512、`public/` 合计 32MB。
- 插件自己的其他资源（模板、提示词、i18n 等）由作者自行处理——内联进 bundle，或放进
  `public/`；宿主不提供私有只读目录，也不为它设计任何读接口。

## 8. 对外契约汇总（作者视角）

| 事项 | 约定 |
|---|---|
| 路由前缀 | `/x/<name>/...`，`x` 是保留段，核心资源不得占用 |
| 裁决顺序 | public/ 静态（最高优先）→ 路由匹配（普通 route 与 `httpProxy` 反代 route 同级同池）→ fallback / 默认 404 |
| 静态出口 | 包内有 `public/` 即自动对外，URL 无 `public` 路径段（第 7 节） |
| 响应形状 | 静态外的所有出口由插件负责；宿主只做头治理与框架层错误 envelope（6.7 节） |
| 未启用 / 已卸载 / 已隔离 / 已降级 | 一律 `404`，与「路由不存在」不可区分——不要用 403 暴露内部管理状态 |
| 插件内部错误 | `500`，真实原因只进日志；插件超时 `504` |
| 白名单 | 生产环境只加载 `plugins.enabled` 白名单里的插件，开发环境加载 `plugins.dir` 下全部已安装项——插件装上了却 404，先查这张白名单 |

## 9. SDK API

SDK 以 npm 包 `@edwinhuish/gowork-plugin-sdk` 提供：类型随包自带，import 即有完整补全；
SDK 随宿主升级，插件侧不需要锁版本。

### 9.1 顶层导出：只有 definePlugin

SDK 顶层只导出 `definePlugin` 一个函数——没有路由器工厂、没有反代工具：需要路由器就用
setup 注入的 `app.router`，需要反代就用 `app.router.httpProxy`（6.5 节）。

### 9.2 definePlugin / PluginApp

`definePlugin(definition)` 接收插件定义并返回插件对象，字段表见 2.2 节。
`setup(app)` 里通过 `PluginApp` 注册一切——核心成员只有三项：

| `PluginApp` 成员 | 说明 |
|---|---|
| `app.router` | 路由器（9.3 节）：`use` / 方法注册 / `httpProxy` / `fallback` / `createRouter(prefix)` 派生子路由器 |
| `app.<权限路径>(...)` | 能力命名空间（第 4、5 节）：与 permissions 声明路径同构；setup 内或无请求上下文的异步回调里使用，有 ctx 之处用 `ctx.<路径>(...)`（同一套能力） |
| `app.on(event, handler)` | 统一事件入口，生命周期与全局错误处理都从这里注册（下表） |

`app.on` 的事件一览：

| event | 时机 | handler 签名 | 语义 |
|---|---|---|---|
| `"start"` | 插件加载完成后 | `(ctx: LifecycleContext) => void \| Promise<void>` | 可多次注册，按注册顺序串行执行；抛错或 reject 即装载失败 |
| `"stop"` | 卸载或宿主关闭前 | `(ctx: LifecycleContext) => void \| Promise<void>` | 可多次注册，按注册顺序串行执行；失败记 warn，不阻塞销毁 |
| `"error"` | 请求链上任何错误（6.4 节） | `(err, ctx: Context) => ResponseValue \| Promise<ResponseValue> \| void` | 以最后一次注册为准；返回响应值即生效，未返回合法响应值（如返回 `undefined` / `null`）或再抛错 → 默认 500 |

上下文类型分两档（6.6 节）：**`Context`**（路由、中间件、error 钩子——含 `req`、
响应构造器、能力命名空间）与 **`LifecycleContext`**（start / stop——仅挂载能力命名空间）。

宿主只认 default 导出为 `definePlugin` 的产物。

### 9.3 路由器

- `get/post/put/patch/delete/all(path, handler)` 注册路由（6.2 节）：handler 统一
  `(ctx) => ResponseValue | Promise<ResponseValue>`；`{param}` 路径参数经
  `ctx.req.param(name)` 取；query 不参与匹配。
- `use(fn)` 两参 `(ctx, next)` 中间件（6.3 节）：没有路径限定、没有子路由器挂载。
  需要「只对某段路径生效」时在中间件里用 `ctx.req.path` 自行判断；需要分组路由时用
  `createRouter(prefix)`。
- `httpProxy(route, targetUrl)` 反代路由（6.5 节）：route 与普通路由同级同池。
- `fallback(fn)` 注册未匹配兜底，handler 同样拿 `ctx`；未注册默认 404
  `{message:'not found', code:'NOT_FOUND'}`。路由匹配只看路径段（query 已剥离）。
- `createRouter(prefix)` 派生带前缀的子路由器：子路由器不继承本层中间件，子路由未命中
  逐级回落到父级 fallback / 默认 404。

### 9.4 最小完整示例

```ts
import { definePlugin } from "@edwinhuish/gowork-plugin-sdk";

export default definePlugin({
  name: "my-plugin",
  version: "1.0.0",
  permissions: ["crm.customer.get", "crm.customer.list", "storage.read", "storage.write"],
  setup(app) {
    // 中间件：两参 (ctx, next)。OPTIONS 预检短路 + 统一追加头。
    app.router.use(async (ctx, next) => {
      if (ctx.req.method === "OPTIONS") return ctx.empty(204); // 前置短路：预检直接应答
      const res = await next(); // 后置改写：拿到内层响应值（纯数据，可整体复制）
      return { ...res, headers: { ...(res.headers || {}), "X-Plugin": "my-plugin" } };
    });
    // 路径限定在中间件里自行判断。
    app.router.use((ctx, next) => {
      if (!ctx.req.path.startsWith("/admin/")) return next();
      if (ctx.req.header("x-admin-key") === "secret") return next();
      return ctx.status(401).json({ message: "unauthorized" }); // 前置短路
    });
    // 全局错误处理：第二参是当前请求 ctx（6.6 节），直接构造响应。
    app.on("error", (err, ctx) => {
      console.error(ctx.req.path, err);
      return ctx.status(500).json({ message: String(err?.message || err) });
    });
    // 路由：ctx 构造响应值，handler return 它。
    app.router.get("/items/{id}", (ctx) =>
      ctx.json({ id: ctx.req.param("id"), echo: ctx.req.json() }));
    app.router.get("/teapot", (ctx) => ctx.status(418).header("X-Why", "teapot").send("short and stout"));
    app.router.post("/items", (ctx) =>
      ctx.json(ctx.req.json(), { status: 201 }));
    // 请求内调能力：路径与 permissions 声明一致，追踪与鉴权上下文由宿主绑定（第 5 节）。
    app.router.get("/customers/{id}", async (ctx) => {
      const customer = await ctx.crm.customer.get(ctx.req.param("id"));
      return ctx.json(customer);
    });
    // 子路由器分组 + 任意方法路由。
    const api = app.router.createRouter("/api");
    api.get("/whoami", (ctx) => ctx.json({ ua: ctx.req.header("user-agent") || null }));
    app.router.all("/ping-any", (ctx) => ctx.json({ method: ctx.req.method }));
    app.router.fallback((ctx) => ctx.json({ message: "nope" }, { status: 404 }));
    // 生命周期钩子：入参是 LifecycleContext（仅能力命名空间，无 req 与响应构造器）。
    app.on("start", async (lctx) => {
      const saved = await lctx.storage.read("state"); // 与 app / ctx 同一套能力
    });
    app.on("stop", () => { /* 清理 */ });
  },
});
```
