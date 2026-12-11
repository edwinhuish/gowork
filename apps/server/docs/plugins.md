# 插件实现原理

面向宿主维护者：插件体系的宿主实现——目录结构、装载管线、执行模型、生命周期、路由裁决、
配置、可观测性与测试要求。插件怎么写（包形态、manifest 字段表、权限串表、SDK API、
HTTP 过桥协议、示例）见 [plugin-dev-guide.md](plugin-dev-guide.md)「插件开发指南」。分层、错误码、
配置前缀这些通用规则沿用本端 `AGENTS.md`，这里只写与插件相关的增量。

## 1. 定位

编译进二进制的是**核心**：认证、用户与权限、以及确定长期稳定、只跟本库打交道的业务。
下列能力做成**插件**：

1. 变化快、还在试错的业务域；
2. 绑定外部系统、有自己的连接与重试语义的（WhatsApp、邮件、外呼供应商）；
3. 只是把核心已有动作重新组合、不需要新代码的（技能包、路由别名），声明最少元数据的
   插件即可承载（只暴露 `public/` 的插件见第 9 节）。

三条目标，缺一条这套体系就不值得做：

- 新增能力不需要重新编译主程序；
- 单个插件崩溃、卡死、被禁用，不影响核心与其他插件；
- 插件**不能**绕过 `service` 层直接读写数据库——它只能调用宿主登记的动作。

非目标：不做第三方插件市场；不做插件间自由 import；**宿主不依赖 Node**。全部插件都在
宿主进程内的沙箱里执行，不需要部署 Node 运行时。

## 2. 执行模型：宿主进程内的沙箱

所有插件共用同一执行模型：装载期 esbuild bundle 成 IIFE，进宿主内嵌引擎
（QuickJS）求值与执行——manifest 没有 `runtime` 字段，没有 Node 子进程与回环桥，
也不需要部署 Node。

三条规则（作者视角详见 [plugin-dev-guide.md](plugin-dev-guide.md) 第 3 节）：

- **entry 对所有插件必填**（目录约定 `index.{ts,js,cjs,mjs}`）：这是「有没有代码」的
  唯一判据——插件包没有 entry 就无法装载，不存在零代码插件。「对外的出口形态」由
  setup 内的 `app.router.httpProxy` 声明决定：未声明的路由走 ctx 统一上下文模型
  （第 8.6 节），声明了的 route 整段反代（第 8.5 节）。manifest 里出现
  `actions` / `routes` 字段（含空数组）一律拒绝加载。
- 引擎名只出现在宿主实现里，不出现在 manifest、权限串、插件代码中。「进程内沙箱」
  的语义是「受宿主约束的进程内 JS」，不是「某个特定引擎的特性集合」，将来换引擎时
  manifest 一个字不用改。
- 资源管控由宿主统一实施：每个执行体内存硬上限 `plugin.mem_limit_mb`（默认 64MB，
  见第 11 节），超限即熔断，不拖垮宿主与其他插件。

## 3. 宿主结构

```
internal/plugin/
  host.go        对外只有 Load / Reload / Disable / List / Handle
  manifest/      manifest 提取与校验（definePlugin 源码求值：entry 自动发现 +
                 quickjs 求值顶层读 __manifest），含 entry 存在性校验
  registry/      安装、启用、禁用、依赖拓扑、版本
  builder/       esbuild 预构建：统一 bundle 成 IIFE（进内嵌引擎），
                 产物写入 runtime/plugins/<plugin>/
  engine/        内嵌引擎适配层：Compile / NewVM / Drain / Interrupt / Close / Name
                 └── quickjs/ 当前唯一实现；换引擎只改这一层
  sdk/           内置插件侧 SDK 构建副本（@edwinhuish/gowork-plugin-sdk，见 plugin-dev-guide.md 第 9 节）
  capabilities/  能力目录（单一事实源）：命名空间 / 方法 / 权限串的登记与授权清单
  bridge/        action 注册表、权限校验、能力动作分派
  static/        public/ 静态路由（配额、路径校验）
  sandbox/       权限串、路径、配额
```

依赖方向：

```
server ──> plugin.Host ──> manifest / registry / builder / engine / sdk / capabilities / bridge / static / sandbox
                              │
                              ├──> infra（logger、cache）
                              └──> pkg/errs（错误只走这一处）
bootstrap ──> bridge.Registry   （把 service 方法注册成动作）
```

`host` 认识所有子包；子包之间只有 `bridge` 依赖 `engine` 的接口类型，其余互不依赖。
`sandbox` 是最底层的纯判断（权限串、路径、配额），不 import 其他子包。

硬性约束：

- `plugin` 不 import `service` / `repository` / `model`；它只认 `bridge.Action` 接口。
- `service` 不 import `plugin`；需要被插件调用的方法，在 `bootstrap` 里注册成动作。
- `handler` 不调 `plugin`；唯一接触点是 `server/router.go` 里挂的那组插件路由。
- 插件拿不到 `*gorm.DB`。没有 `db:*` 权限，数据只能过动作。
- **`engine` 之外不许出现具体引擎的类型**：`*qjs.VM`、`*qjs.Value` 不得越过
  `engine` 包边界；`bridge` 只认 `engine.VM` 接口。这是「插件对引擎无感」的落地点。

## 4. 插件包

一个插件是一个目录（内置插件 = 源码目录；外置插件 = ZIP 安装包解出的目录），形态统一：

```
<name>/
  index.{ts|js|cjs|mjs}    必填。入口文件，无论内置还是外置都一样（按此顺序探测）
  public/                  可选。静态路由根，默认对外提供（见第 9 节）
  config.schema.json       可选。插件配置的 JSON Schema
```

manifest 唯一来源是 `definePlugin` 定义的装载期求值：事实源是插件源码
`definePlugin({ name, version, permissions, setup })`，
装载期 esbuild bundle + quickjs 求值顶层，读 default 导出挂载的 `__manifest` 生成
（流程见 4.1）。包内存在 `plugin.json` 一律拒绝加载，不猜意图。manifest 字段表
（`name` / `version` / `permissions`；`entry` 与反代
出口不在 manifest 里）以 [plugin-dev-guide.md](plugin-dev-guide.md) 2.2 节为准。

装载校验：规范化 ZIP 的 sha256 + entry 源文件的 sha256，两者都记进 registry；任一不符即
拒绝加载。校验失败是「拒绝」，不是「警告后继续」。

宿主在装载期拒绝的写法（全部不猜意图）：

- 包内存在 `plugin.json`（声明唯一来源是 definePlugin 求值）；
- manifest 出现 `actions` / `routes` / `requires` / `$schema` 任一字段
  （哪怕只是空数组——均为已废除字段，出现即拒绝；其他未知字段如遗留的
  `runtime` 键被宽松解析静默忽略，不做检测）；
- 没有 entry 约定文件 `index.{ts,js,cjs,mjs}`；
- `entry` 指到包外（绝对路径、`..` 逃逸、符号链接穿出包根）；
- default 导出不是 `definePlugin` 结果（缺 `__manifest`——manifest 只认这个工厂的产物）。

`entry` 是**源码**入口（ES + TS，可带 `import`），宿主在装载期用 esbuild **预构建**
成单文件 IIFE（`globalName: "__plugin_exports"`）写入 `runtime/plugins/<plugin>/`
并进内嵌引擎执行（`.dist` 语义：插件源码目录保持纯源码，不落构建产物、不落
node_modules）。原始文件不直接进引擎，也不允许在运行期再读源码；`entrySHA256`
防篡改口径仍是 entry 源文件。

bundle 还会经 QuickJS 编译成字节码并落盘缓存（阶段 2）：
缓存目录 `runtime/plugins/bytecode-cache/`，文件名
`<sha256(bundle 源码) + quickjs.Version() + 引擎桥接实现版本 的 sha256>.jsc`，
文件首行是字节码自身的 sha256。装载时三键全部匹配且完整性校验通过才用字节码
（`EvalBytecode`），否则回退源码编译并原子重写缓存（tmp + rename）——缓存损坏
或引擎升级都不影响装载结果。manifest 求值自建一次性 VM 直跑源码，不经该缓存；`Host.Close`
时清空整个缓存目录。

### 4.1 内置插件的源码与装载期构建

内置插件（本端自带的 `ai` / `documents` / `mcp` / `whatsapp` / `agent-skills`）不走
ZIP 安装，与外置 ZIP 包形态完全一致：源码正本就在本端 `plugins/<name>/`
（`index.ts`，目录名即插件名；纯 TS 源码目录，无 package.json、不注册 pnpm
workspace、不落 node_modules）。manifest 的事实源是源码里的 `definePlugin` 定义
（`name` / `version` / `permissions`），宿主装载期
按目录约定发现 entry（`index.{ts,js,cjs,mjs}`）→ esbuild bundle 成 IIFE
（Node 内置模块白名单 buffer/util/url/events/assert 经 SDK 构建插件标 external，
保留构建产物的兼容形态——求值环境与内嵌引擎都没有 require，顶层真执行到即失败；
白名单外模块构建期即报错）
→ quickjs 求值**模块顶层**（`definePlugin` 是零副作用纯工厂，setup 不执行；求值环境
是最小裸环境，不注入任何宿主能力——没有 console / ctx / `__plugin` / require /
Buffer，顶层引用未注入全局即求值失败）→ 读 default 导出挂载的
`__manifest` → 经统一校验生成 Manifest → 走正常装载分支。agent-skills 只有元数据
声明、无 `setup`，对外只暴露 `public/`（其余路径 SDK 路由未匹配，404）。SDK
（`internal/plugin/sdk/sdk.ts`，go:embed 内嵌）在装载期经 esbuild 注入，不随插件
锁定。

反代出口的声明：插件在 `setup` 内调 `app.router.httpProxy(route, targetUrl)`
（路由级），声明的路由由宿主直连反代（语义见第 8.5 节）。声明发生在运行期
（init 之后的执行体内），不在 manifest 里。

插件源码 `import "@edwinhuish/gowork-plugin-sdk"` 的编辑器解析靠
`apps/server/tsconfig.json` 的 paths 别名**直接指向 SDK 正本**
`internal/plugin/sdk/sdk.ts`（基础类型零生成时差）；能力命名空间的类型成员
（storage / crm / secret / job / http 挂 PluginApp / Context / LifecycleContext）
由仓库根的 `scripts/sync-sdk.mjs` 从 Go 能力目录生成到本端根目录的
`sdk-caps.d.ts`（declare module 增强段；server 的 dev / build / lint 前置刷新，
已 gitignore，缺失只影响能力成员的类型提示，不影响编译）。

## 5. 生命周期与失败策略

```
installed → verified → built → loaded → initialized → ready
                                        ↘ degraded → stopped → quarantined
```

| 阶段 | 超时 | 失败处理 |
|---|---|---|
| 校验 | — | 拒绝加载，记审计日志 |
| 构建 | 30s | 标记 `build_failed`，保留上次成功产物 |
| `start` 钩子（初始化） | 10s | 视为加载失败；不注册路由 |
| 处理请求 / 动作 | 3s（动作默认 5s） | 中断本次调用，返回 `504` |
| `stop` 钩子（销毁前清理） | 10s | 强制销毁，记 warn |

- 插件间没有依赖排序：装载顺序即目录扫描顺序；单个插件装载失败不阻断其余插件。
- 连续 3 次启动失败进入 `quarantined`，路由按「不存在」处理（见第 10 节），不返回内部状态。
- **degraded 自动重试**：进 `degraded` 的插件（瞬时故障，如引擎资源临时受限）每 30s
  自动重试装载，成功后回 `ready`；`quarantined` 不重试——连续失败是确定性缺陷，需要
  人工介入（修源码 / 改配置 / 重启）。
- 热重载仅非生产开启：重建 → 新建执行体 → 切换指针 → 旧执行体 `stop` 钩子后销毁；
  新版本任何一步失败都保留旧版本继续服务。
- 卸载顺序固定：停调度 → 摘路由 → `stop` → 销毁执行体。顺序反了会出现「路由还在、
  执行体已经没了」。

### 5.1 懒加载与空闲驱逐

- **懒加载**：启动期扫描只做 manifest 求值 + 校验 + `public/` 快照登记，registry 落
  `ready`（路由可命中）；执行体的构建与 `start` 钩子延迟到**路由首命中**（含反代段
  首命中），经 singleflight 合并并发首命中——同一插件的并发首命中只装载一次，其余
  请求等同一结果。装载失败的语义与启动期一致（计失败、连续 3 次进 `quarantined`，
  不反复重试）。
- **不参与懒加载的形态**：声明了 `httpProxy` 的插件在启动期即全量装载（路由级反代表
  是装载期求值的，懒加载无法在请求前判定反代命中）。
- **空闲驱逐**：执行体连续无请求命中超过 `plugins.idle_timeout` 即销毁
  （先 `stop` 钩子）并回退到未装载态——registry 保持 `ready`、`public/` 快照保留、
  权限与状态重置到与冷启动一致；下次命中按懒加载路径重新装载（`start` 重跑）。
  声明了 `httpProxy` 的插件不驱逐。驱逐扫描用低频 ticker（时限的一半，最少 1s），
  不为每个插件起常驻 goroutine。

## 6. 桥接协议

- 动作名：`^[a-z][a-z0-9]*(\.[a-z][a-z0-9]*)+$`，如 `crm.customer.get`。
- 调用：`ctx.call(action, payload)` 返回 `Promise<T>`（SDK 自动 parse/serialize；
  或模块级 `__plugin.call`，JSON 字符串进出）；
  `payload` 与结果只能是 JSON 可序列化的值，过桥一律 JSON 字符串，宿主侧限 1MB。
- 未知动作返回 `unknown action: <name>`，映射为 `500`（这是部署配置错误，不是调用方错了）。
  宿主没有动作注册表时（如纯 HTTP 插件场景），一切动作按未知动作拒绝。
- 只有 permissions 允许的动作可被调用（动作名逐条精确声明，如 `crm.customer.get`；
  能力命名空间的动作同样按权限串判权——`secret.get` 额外逐 key 判权、`http.request`
  额外查出站白名单，见第 7 节）；越权按 `403` 处理并记 warn。
- 动作在同一执行体内**串行**：一个执行体一把锁，所有进入引擎的调用互斥。
  并发由宿主在多个插件之间提供，插件内部不并发。
- 内嵌引擎的 Promise 需要宿主泵：宿主 resolve 后必须再进入一次执行才会 drain 微任务
  （start / stop 钩子与 ctx 模型 async handler 都由宿主在调用后 Drain 泵完）。
  泵的时机写在本节，实现里不要发明第二种。
- 插件之间不直接引用，只能通过动作；动作注册表在 `bootstrap` 按能力目录装配
  （`registerPluginActions`，唯一实现登记处），运行期只读。已登记的能力动作：
  `storage.read` / `storage.write` /
  `secret.get` / `http.request` / `job.schedule`（占位 501）/
  `crm.customer.list` / `crm.customer.get` / `crm.customer.read` /
  `crm.customer.activity.create` / `crm.customer.activity.update` / `crm.lead.create`
  ——命名空间与权限串的单一事实源是 `internal/plugin/capabilities`（第 7 节）。
- 只有 `public/`、无 setup 路由的插件（如 `agent-skills`）是完全合法的形态：
  `public/` 静态资源无须声明即可访问，其余路径 404。
  宿主动作映射由插件经 ctx 模型路由 + `ctx.call` 实现（第 6.1 节）。
- 请求的出口形态只看插件 setup 内有无 `httpProxy` 路由声明，**不做运行期探测**：
  请求走反代还是 ctx 模型在加载时确定，之后不变。原因见第 8.2 节。

### 6.1 宿主动作桥接（插件侧）

插件经 `ctx.call(action, payload)`（或模块级 `__plugin.call(action, payloadJSON)`，
同一桥接函数；ctx.call 的对象出入参由 SDK 自动 parse/serialize）调用宿主动作：

- 底层入参 `payload` 是 JSON 字符串，返回 `Promise<string>`（resolve 值也是 JSON 字符串）；
  `ctx.call` 的 `payload` 是对象、结果已反序列化为 `T`。
- 受 permissions 守门（`sandbox.AllowsCall`）：manifest 未声明或越权的动作拒绝。
- payload 与结果各限 1MB（`sandbox.MaxPayload`）。
- 宿主没有动作注册表时，一切动作按 `unknown action: <name>` 拒绝。
- 宿主 resolve 后立即 Drain 一次微任务，插件侧的 `then` 回调同步跑完。
- 能力命名空间（`app.storage` / `app.secret` / `app.crm` / `app.http` 等）由 SDK 在
  运行期按宿主注入的授权清单（`__capabilities`）挂载——未声明的命名空间不存在
  （`undefined`），声明了但宿主未登记的动作按「能力不存在」拒绝。

## 7. 权限

权限串的使用者视角说明（权限路径表）见 [plugin-dev-guide.md](plugin-dev-guide.md) 第 4 节；
权限的单一事实源是能力目录 `internal/plugin/capabilities`。宿主侧规则：

- 未声明的权限不授予；未知权限串 warn-only，不授权；前缀匹配按段边界，
  `api.example.com` 不覆盖 `api.example.com.evil.test`。
- **`secret` 是唯一的参数化权限**：`secret:<key>` 逐 key 声明，逐 key 授权；
  宽声明（只写 `secret` 或旧词汇 `action:call:secret`）不授权任何 key。判定在
  动作层做——bridge 按 `secret.get` payload 里的 key 与 manifest 声明精确匹配。
- **`http.request` 在 Perm 之外还查宿主级域名白名单**（`plugin.allowed_http_hosts`，
  第 11 节）：白名单为空时一律拒绝；配置了也只放行精确命中的 host（按段边界，
  不覆盖子域），私网与云元数据地址在宿主拨号层二次阻断。
- **没有数据库权限这一类**——插件要数据只能走动作。新增权限串先改能力目录
  `internal/plugin/capabilities`（单一事实源），再同步 plugin-dev-guide.md 第 4 节的
  权限路径表；判定在 `internal/plugin/sandbox`。
- `public/` 的读取不需要 `fs:*` 权限：它由宿主直接对外提供，不经过插件代码（第 9 节）。

### 7.1 新增插件权限的完整操作步骤

以「给插件开放一个新的宿主能力」为目标（例：新增命名空间 `erp.order.query`）。权限的
单一事实源是能力目录 `internal/plugin/capabilities`，全部改动围绕它展开；漏掉任何一步
都会出现「能声明但调不通」或「类型提示缺失」的中间态。

1. **登记能力目录**（单一事实源）：在 `internal/plugin/capabilities/capabilities.go` 的
   `Catalog` 里追加一个 `Capability`：`NS`（命名空间，如 `erp`）、`Perm`（权限要求键，
   如 `erp.order`）、`Doc`，以及 `Methods`（每个方法登记 `Action` 动作名、`Name` 方法名、
   `Params` 位置参数名、`Sig` TS 签名文本、`Doc`）。命名空间不得与 `Reserved` 保留字
   撞名（撞上装配期 panic，init 自检兜底）。参数化权限（逐值声明）另设 `Param` 字段
   （参照 `secret` 的 `secret:<key>` 形态）。
2. **装配动作实现**：在 `internal/bootstrap/app.go` 的 `registerPluginActions` switch
   里为每个新动作补实现分支（把 service 方法注册成动作）。目录与 switch 有覆盖关系
   的结构性保证：**漏挂即装配 panic**——这是故意设计的，不要绕过。
3. **重生成 SDK 能力类型段**：仓库根执行
   `node scripts/sync-sdk.mjs`（或直接跑任意 `task server:dev / build / lint`，三者都
   前置刷新）。脚本经 `go run ./cmd/dumpcaps` 读目录生成 `apps/server/sdk-caps.d.ts`
   （已 gitignore），插件源码里 `app.erp.order.query(...)` 才有类型提示。跳过也能编译，
   但编辑器失去能力成员补全。
4. **同步权限文档**：更新 `plugin-dev-guide.md` 第 4 节的权限总表（全文唯一的权限
   清单）——加一行：权限路径、调用签名、返回、语义。同步本文件第 6 节「已登记的能力
   动作」清单与本节第 1 步的例名。
5. **补测试**：`internal/plugin/host/host_test.go`（或 bridge / capabilities 测试）
   覆盖三条断言：未声明权限串调用 → 403；声明后调用 → 走通且返回形状正确；
   参数化权限（如有）逐值判权、宽声明拒绝。
6. **验证**：`task -d apps/server test` 全绿后写一个最小插件声明新权限串、按同路径
   调用一次，确认「声明即调用」链路成立。

固定顺序是「目录 → 装配 → 类型段 → 文档 → 测试」：目录先行，其余四步都从它派生。
反过来做（先写插件代码再补目录）会得到一个签名对不上的中间态。

## 8. 执行模型

执行体只有一个形态：宿主内嵌引擎。插件按 setup 内
`app.router.httpProxy(route, targetUrl)` 声明分出两种出口：声明了的 route 整段反代，
其余请求走 ctx 统一上下文模型。本节按这个顺序展开。

### 8.1 内嵌引擎，插件对引擎无感

宿主把 JS 引擎藏在 `internal/plugin/engine` 之后，插件代码只接触标准全局与 `ctx`，
**manifest、权限串、插件源码里都不出现引擎名**。当前实现是 `modernc.org/quickjs`
（QuickJS-NG → WASM → wazero）：纯 Go、无 CGO，`CGO_ENABLED=0` 的静态二进制照常
成立，六平台交叉编译不受影响。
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

`Program` / `VM` 是接口，`*qjs.VM`、`*qjs.Value` 不得越过 `engine` 包边界。换引擎只是
换一个 `engine/<实现名>` 子包（init 时注册进工厂表），调用方与插件都不改。

保证「可替换」靠两条可验证的约束，而不是靠抽象本身：

- **编译目标定在最低公共子集**：`bundle: true`，单文件 IIFE，`globalName: "__plugin_exports"`；
  默认 `es2020`，报 `Async generators are not supported` 时回退 `es2017`。这份产物在
  quickjs 上也能跑（quickjs 本身支持 ES2023，但构建目标维持 es2020 不动），产物同时
  写入 `runtime/plugins/<plugin>/`（预构建落盘）。
- **插件不得依赖引擎私有特征**：`Error.stack` 的具体格式、引擎名、隐式类型转换行为都不可
  依赖。测试里断言错误只看 `code` 与 `message` 前缀，不看 stack 文本。

管线细节：拒绝 `import` / `export` / `import.meta` / 动态 `import()` 进入引擎，顶层
`await` 由构建器包一层；磁盘只缓存 bundle 源码（key = sha256），编译产物只在进程内缓存；
esbuild 不支持降级到 ES5，也没有引入 Babel 的计划。

宿主注入的全局：`console`（带 `[plugin:<name>]` 前缀走宿主 slog）、
`setTimeout` / `setInterval` / `clearTimeout` / `clearInterval`（**桩**：句柄自增，回调不
执行——内嵌引擎没有计时器泵，长驻任务不该出现在请求路径里）、`btoa` / `atob`（latin1
语义，纯 JS 注入）、`__plugin`（`call`；manifest 与路由表也挂在这里）、
`__capabilities`（授权清单 JSON，SDK 据此挂载能力命名空间）。
**没有注入的全局就是不存在**：`fetch` / `process` / `Buffer` / `require` 都不注入，
插件代码引用即 `ReferenceError`；白名单外的 Node 内置模块（`fs` / `http` / `crypto` /
`child_process` 等）在构建期被 SDK 构建插件的 OnResolve 拦下即报错，不留到运行期。
插件需要这些能力面时走宿主登记的能力命名空间（第 6 节），快照式值语义见第 8.6 节。

超时用 `Interrupt` + wall-clock deadline（中断后 `ClearInterrupt` 复位闸门）。内存用
quickjs 的 `SetMemoryLimit` 硬上限（真实生效；wrapper 内部对过小值钳到 128KB），上限
来自宿主配置 `plugin.mem_limit_mb`（默认 64MB，第 11 节），超限按内存错误中断执行；
控制面仍靠 payload 上限、调用超时与「插件只装可信来源」。

### 8.2 不做运行期引擎探测

「让引擎自己判断哪段代码需要哪些能力、再把那段转给别的执行环境」不可行，原因按重要性排序：

1. **状态分裂。** 一个执行体实例的堆只属于一个引擎。闭包、class 实例、`Map`、socket 句柄
   在另一个引擎里没有对应物，过桥只能传 JSON。一旦「同一份状态被两个引擎各持一半」，
   每次过桥都要整体序列化，比直接走宿主通道更慢。
2. **判定依据不可靠。** 静态扫描 `import 'node:crypto'` 能查到直接引用，但 `import(name)`、
   条件 require、被 bundler 内联的间接引用都会漏；靠运行期捕获「变量未定义」再换实现，
   无法区分「缺能力」与「业务逻辑本来就会抛错」。
3. **结果不可复现。** 同一个动作这次走 A、下次走 B，线上无法复现、测试无法覆盖、日志上
   也看不出差异。
4. **模型错位。** 常驻连接型插件要的是常驻 socket 与事件回调，不是「某个函数缺一个原语」。
   自动派发假定的是「缺能力」，真实需求是「这条连接必须长驻在独立的常驻进程里」。

所以出口形态由插件 setup 内有无 `httpProxy` 路由声明在**加载时**定死，运行期不切换。
需要常驻 socket / 独立进程承载的能力，由外部服务承接、插件用 `httpProxy` 反代过去
（第 8.5 节）；在沙箱内则走能力命名空间向宿主申请（第 6 节）。

### 8.3 资源管控与失败语义

- 子执行体没有独立进程，全部在宿主进程内；崩溃面被引擎隔离层兜住——单个插件执行体的
  致命错误（内存超限、超时中断）只影响该插件调用，不影响宿主与其他插件。
- 执行体内存硬上限：宿主配置 `plugin.mem_limit_mb`（默认 64MB），经引擎
  `SetMemoryLimit` 生效；超限分配直接失败，调用按插件错误折叠，反复失败走
  degraded → quarantine 链路（第 5 节）。
- 需要常驻 socket / 独立进程承载的能力（长连接网关、重协议栈），由外部服务承接，
  插件用 `httpProxy` 反代过去（第 8.5 节）；沙箱内需要的能力面向宿主申请
  （能力命名空间，第 6 节）。

### 8.4 为什么不换其他 JS 引擎

当前已经落在无 CGO 的 quickjs（modernc.org/quickjs）上；其余选项仍不取，理由如下：

- `github.com/buke/quickjs-go` 用 cgo 直接编译 vendored quickjs-ng 源码，
  `CGO_ENABLED=0` 下编不出来；本端 release 是六目标交叉编译（linux/darwin/windows ×
  amd64/arm64），在 ubuntu 上交叉编译 cgo 到 darwin/windows 需要各自工具链，成本远大于收益。
- 换到其他无 CGO 嵌入式引擎（wazero 直跑 WASM 等）当前没有必须换的理由；适配层已经
  留好位置（实现子包 init 注册），真需要时加实现即可。

真正的瓶颈从来不是引擎，而是 **Node platform API**：`net`/`tls` 长连接、`stream`、
`zlib`、`async_hooks`、`child_process`。任何嵌入式引擎（含当前的内嵌引擎）都没有
platform API，要跑 WhatsApp 协议库
（baileys）得先把这套 API 用 JS 或 Go 重新实现一遍——那已经不是「换个引擎」，
是写一个 Node 兼容层。baileys 的协议栈依赖 `whatsapp-rust-bridge`
（Rust/WASM 原生桥，`WebAssembly` 全局 + 常驻 socket），任何嵌入式引擎都承载不了，
所以这类能力由外部独立服务承载，插件用 `httpProxy` 反代过去，不进内嵌引擎
（见第 15 节）。

### 8.5 反代出口：`app.router.httpProxy(route, targetUrl)`（宿主整段反代）

需要常驻 socket / 长连接 / 流式响应（SSE），或要转发给既有外部服务的插件，单次
「调用一次构造一个响应」的模型装不下。这类插件在 `setup` 内按 route 调
`app.router.httpProxy(route, targetUrl)` **声明路由级反代出口**：宿主把命中的
`/x/<plugin>/<route>/...` 整段反代到目标地址（`target + route 后剩余路径`，
`httputil.ReverseProxy`），忽略 `public/` 与插件自己的路由。声明语义、统一校验
（`http(s)://<host>:<port>`，端口可省略、拨号时按协议补 80/443；端口 0 拒绝）、
示例代码见 [plugin-dev-guide.md](plugin-dev-guide.md) 第 6 节，宿主侧语义：

- **声明时机**：`httpProxy` 在 `setup`（即宿主 init 期）内调用；宿主在插件 init
  完成后经 `DeclaredHTTPProxies()` 读取声明并登记路由级反代表。重复声明以最后为准。
- **目标可达性是部署责任**：目标地址由部署方保证在运行（外部系统网关、本机旁路服务等）；
  宿主不做健康探测，目标不可达按反代错误返回，不拖垮其他插件。
- **失败语义**：反代目标持续失败不触发插件 degraded（那是外部系统的故障，不是插件的）；
  只有插件自身装载失败走 degraded / quarantine 链路。
- **不支持运行期换目标**：声明后地址固定，要换实现就升级插件整包重载。

### 8.6 ctx 统一上下文模型（插件自管 HTTP）

未声明 `httpProxy` 路由的路径对外走 **ctx 统一上下文模型**：宿主把
`/x/<name>/*`（`public/` 段除外）交给插件，路由、状态码、响应形状由插件用 SDK 的
路由器与 `ctx` 构造器负责。宿主只做鉴权（统一登录 / CSRF 在插件段之前完成）、形状
与资源治理（下述上限与头规则）。

**入口**：宿主把插件的 init 产物识别为 **CompiledPlugin**（`definePlugin`
的产物，形状 `{init, start, stop, dispatch, __httpProxies?}`）：装载期调 `init(ctx)`
+ `start()`（`ctx = {basePath, pluginDir}`），请求期调 `dispatch(req)`，
销毁期调 `stop()`；`__httpProxies()` 返回 setup 内声明的路由级反代表。无 CompiledPlugin
则回落 `__plugin_exports`（esbuild 的 `globalName`，entry 导出）→ `__plugin`（顶层
直接登记）→ 全局。CompiledPlugin 三钩子：

- `start?(ctx)`：初始化（对应 setup 内 `app.on("start", ...)`），可 async；抛错或
  超时（10s）视为加载失败，不注册路由。
- `stop?()`：销毁前清理（`app.on("stop", ...)`），可 async；预算 10s，失败只 warn
  不阻塞销毁。
- `dispatch(req)`：HTTP 处理，可 async，返回 `Response` 或 `Promise<Response>`。
  响应值经引擎 glue 归一化为**响应帧**（见下文「响应帧线格式」）后交宿主。

内置 SDK（`@edwinhuish/gowork-plugin-sdk`）的导出面、路由器与响应构造器语义、最小示例
见 [plugin-dev-guide.md](plugin-dev-guide.md) 第 9 节；HTTP 过桥协议（HTTPRequest / Response
形状：`headers` 小写键、Cookie 剥除、`body` 为 UTF-8 文本或 `Uint8Array` / `ArrayBuffer`
字节体）同样以该节为准。

**响应帧线格式（ctx 模型跨桥的唯一合法形态）**：`InvokeHTTP` 返回
`(frame, rawBody, err)`，帧按 `\x1f`（Unit Separator）切四段：

```
frame   = <status> \x1f <enc> \x1f <headersJSON> \x1f [body]
rawBody = enc = bin 时的真实字节（Uint8Array Export 直通）
```

| 段 | 内容 | 说明 |
|---|---|---|
| `status` | 200–599 数字 | 零 JSON：`strconv.Atoi`；越界折叠 500 |
| `enc` | `t` / `bin` / `file` | `t`：body 是帧第 4 段 UTF-8 文本，`rawBody` 为空；`bin`：帧第 4 段恒空，字节在 `rawBody`；`file`：帧第 4 段是插件包内相对路径（`ctx.file` 产出），`rawBody` 为空，宿主按 `rec.Dir` 读盘直写 |
| `headersJSON` | `Record<string,string>` 紧凑 JSON | 无头时 `{}`（短路灯免解析）；ECMA-262 强制转义 C0 控制字符，物理上不可能含原始 `\x1f` |
| `body` / `rawBody` | 字节 | 原样直通：零转义扫描、零信封解码分配、二进制零膨胀（不再 base64）；`file` 段承载路径而非字节 |

宿主按「前 3 个 `\x1f`」防御性切分（`strings.Cut`），body 吞剩余全部
（payload-last——即使 headersJSON 被塞入控制字符也只破坏自身段，不前移帧边界）。
帧是唯一合法形态：分隔符不足、status 非数字或越界、enc 非枚举、headersJSON 非法、
响应体超 1MB、`file` 路径不落在插件目录内（`filepath.IsLocal` 拒绝绝对路径与
`..` 穿越）、文件缺失或读取失败，一律按插件 bug 折叠 `500`，真实原因只进日志。
`file` 引用的文件字节不经过沙箱（帧里只有路径），不受 1MB 响应体配额约束：≤1MB
整读统一写出，>1MB 预读探测后流式直写（`io.Copy`，常量内存）。其 Content-Type
缺省按扩展名推定（与 `public/` 静态路由同一张表），插件显式头优先。引擎在 bin
路径导出 `__plugin.__res.body` 后立即置空该全局引用（内存即释）。

治理规则（全部由宿主强制，插件无法绕过）：

- **请求体上限 1MB**（`sandbox.MaxPayload`）：超出返回 `413`；响应体同样不得超过 1MB
  （文本在 `[]byte` 拷贝前、字节体在 Export 后判定），超出按插件 bug 折叠 `500`。
- **调用超时**（默认 3s）：超时中断执行体，返回 `504`。
- **`X-Request-ID` 归宿主**：入站有则回显，否则宿主生成 16 字节 hex；插件写的同名头被
  覆盖。
- **`Set-Cookie` 被丢弃**并记 warn——插件不下发会话凭据。
- **`Content-Type` 缺省 `application/octet-stream`**（插件带了则原样透出）。
- **框架层错误（413 / 504 / 500）仍走 `{message}` envelope**；其余状态码与响应体形状
  全由插件自定——插件是自己 HTTP 服务的唯一责任人。
- async handler（ctx 模型）的微任务由宿主在调用后 Drain 泵完；handler 内部经
  `ctx.call` 调宿主动作时由宿主同步 resolve + Drain（第 6.1 节）。

## 9. 包内静态资源（`public/`）

宿主只约定一个目录：`public/`，随包分发并计入 ZIP 的 sha256。只要包内有这个目录，宿主就
按插件 ID 把它挂到 `/x/<plugin>/public/`，**直接可读**——不需要插件写任何路由。
插件的模板、提示词、i18n 等私有资源不提供宿主侧只读目录或读接口。

挂载与限制（作者视角同文）：

- 路径 `/x/<plugin>/public/<path>`，**永远可读，不需要声明**，与反代声明无关
  （反代模式下 `public/` 不再生效，见第 8.5 节）。`public` 是插件内的保留段。
- 只允许 `GET` / `HEAD`；其他方法 `405`。路径以 `/` 结尾时取 `index.html`，不存在则
  `404`，**禁止目录列表**。
- `Content-Type` 按扩展名推定（未知 `application/octet-stream`，不嗅探内容）；
  静态响应原样吐出文件，不写缓存协商头——升级插件后若要规避旧 bundle，改 URL
  或由插件自带版本化文件名。
- 静态响应不套成功 JSON（文件原样吐出），但仍写 `X-Request-ID`；错误仍按
  `{message, code?}` 形状。

配额（超限拒绝加载，不静默截断）：单文件 8MB、文件数 512、`public/` 合计 32MB。

## 10. 路由与对外契约

- 插件路由统一挂在 `/x/<plugin>/...`，`x` 是保留段，任何核心资源都不得占用。
- **裁决统一由宿主在同一前缀下完成**，顺序：`public/` 静态 → `httpProxy` 路由命中 →
  沙箱 dispatch → 404：  1. 反代段（插件声明的 `app.router.httpProxy(route, targetUrl)` 路由命中）：
     `/x/<plugin>/<route>/...` 整段反代到目标地址（`target + 剩余路径`，第 8.5 节）。
     宿主反代前已完成统一登录 / CSRF
     鉴权（挂载点 `middleware.Auth`，与业务接口同一套口径），并把身份透传给插件与
     反代目标（见下「身份透传」）；宿主会话 cookie 不透传。反代剥掉 `/x/<plugin>`
     前缀（原前缀记在 `X-Forwarded-Prefix`）。
  2. 插件未命中的路径（ctx 模型）：`/x/<plugin>/public/<path>` 是包内静态
     出口（第 9 节），`/x/<plugin>/<rest>` 整段交给插件的 `dispatch`（ctx 统一上下文
     模型，第 8.6 节）；SDK 路由未匹配 → 插件自答 `404`。
  3. 无 setup 的纯元数据插件（如 `agent-skills`）：只有 `/x/<plugin>/public/<path>`
     一个出口（第 9 节）；其余路径一律 404。
- `public/` 是唯一不需要声明、也无须插件代码参与就能读的出口：只要包内有 `public/`，
  `/x/<plugin>/public/<path>` 立即可读。
- **无 setup 的插件没有 HTTP 出口，也就没有响应形状问题**。**ctx 模型与反代段：
  响应形状、状态码、404/405 全由插件自己负责**，宿主只补头治理（第 8.6 节）与框架层
  错误 envelope。
- 插件未启用、已卸载、已隔离、已降级：一律 `404`，与「这条路由不存在」不可区分——
  不要用 403 暴露内部管理状态。
- 插件内部错误：折叠成 `500`，真实原因只进日志；插件超时：`504`。
- **身份透传**：挂载点鉴权通过后，`host.serveHTTP` 把登录身份写进请求头再进插件
  （dispatch 与反代同源）：`X-User-Id` / `X-User-Name` / `X-Team-Id` / `X-User-Role` /
  `X-Iam-Source` / `X-Iam-Permissions`（multi-value，宿主合并为逗号分隔）。凭据
  （Cookie / RawToken）不透传。作者视角的字段表见 plugin-dev-guide.md 第 4.1 节。
- 生产环境默认只加载 `plugins.enabled` 白名单；开发环境可以加载 `plugins.dir` 下全部
  已安装项。

## 11. 配置

| 项 | 默认 | 对应环境变量 | 说明 |
|---|---|---|---|
| `plugins.dir` | `data/plugins` | — | 安装目录，落在已被忽略的 `data/` 下，不新增 `.gitignore` 规则 |
| `plugins.enabled` | 空 | — | 空 = 加载目录下全部（仅非生产）；生产必须显式列出 |
| `plugins.watch` | 非生产 `true` | — | 监听 manifest 变化触发热重载；生产必须 `false` |
| `plugins.idle_timeout` | `10m`（`0` 禁用） | — | 执行体空闲驱逐时限：连续无请求命中超过此时限即销毁（含 `stop` 钩子）并回退到未装载态，下次命中重新装载（`start` 重跑）。声明了 `httpProxy` 反代路由的插件不参与此驱逐 |
| `plugin.mem_limit_mb` | `64` | `GOWORK_PLUGIN_MEM_LIMIT` | 每个插件执行体（内嵌引擎实例）的内存硬上限（MB）；超限分配直接失败，按内存错误熔断 |
| `plugin.allowed_http_hosts` | 空 | `GOWORK_PLUGIN_HTTP_HOSTS`（逗号分隔，优先于配置） | `http.request` 能力的出站域名白名单；**空 = 拒绝全部 http.request**；按 host 段边界精确匹配，不覆盖子域；私网与云元数据地址即使误配也在拨号层硬阻断 |
| `plugin.secrets` | 空 map | `GOWORK_PLUGIN_SECRET_<KEY大写>`（环境变量优先） | 插件命名密钥表（YAML map：key → 值）；插件经 `secret.get(key)` 读取，key 必须先以 `secret:<key>` 在 permissions 逐条声明 |

环境变量只在未显式配置对应 YAML 项（或为空）时兜底生效；密钥优先级：环境变量
`GOWORK_PLUGIN_SECRET_<KEY>` > `plugin.secrets` 配置。新增配置项的流程与本端
`AGENTS.md` 配置一节相同：结构体 + 默认值 + 校验 + 文档表格，四件事一起做。

## 12. 部署形态

插件不引入任何运行时依赖：执行体在宿主进程内（无 CGO 引擎 + esbuild 进程内构建），
纯静态二进制即可，任何部署形态都不需要额外安装 Node：

| 形态 | 核心 | 插件 | `public/` |
|---|---|---|---|
| 容器 / 服务端 | 有 | 有 | 有 |
| Windows portable | 有 | 有 | 有 |
| 单机开发 | 有 | 有 | 有 |

需要 Node 生态的重协议能力（如 WhatsApp 的 baileys 协议栈）不由插件进程承载：
拆成独立外部服务部署，插件用 `httpProxy` 反代过去（第 8.5、15 节）。

## 13. 可观测性

- 日志固定字段：`plugin`、`version`、`engine`、`action`、`duration`、`outcome`。
- `engine` 字段只从 `Engine.Name()` 取，用于将来切换引擎时对比行为，不参与任何业务判断。
- 健康检查聚合：核心健康与插件健康分开报告，插件异常不把整个服务标成不健康。
- 启用、禁用、隔离、热重载、校验失败都要有审计日志（谁、何时、哪个版本）。

## 14. 测试要求

宿主实现必须覆盖（缺一条就不算完成；对应 `internal/plugin/host/host_test.go` 等用例）：

1. 哈希不符、包结构非法 → 拒绝加载；
2. manifest 出现废除的 `routes` / `actions` / `requires` 字段拒绝（空数组同样拒绝）、
   包内存在 `plugin.json` 拒绝 → 拒绝加载；
3. `entry` 逃出包根、缺 entry 约定文件 `index.{ts,js,cjs,mjs}` → 拒绝加载；
4. 插件 ctx 模型 E2E：`/x/<name>/*` 进 `dispatch`，路由参数、query、
   状态码与响应体按插件返回原样写出；中间件 `(ctx, next)` 链、error 钩子、
   `createRouter` 子路由器、`httpProxy` 路由命中各有用例；
5. 头治理：`X-Request-ID` 归宿主（入站回显否则生成）、插件写的 `Set-Cookie` 丢弃并
   warn、`Content-Type` 缺省 `application/octet-stream`；
6. 请求体文本传递：非 GET 请求体以 UTF-8 文本原样进插件（含多字节中文）；请求体超
   1MB → `413`；
7. `while(true){}` 被中断，`504` 在超时预算内返回；
8. `start` 钩子抛错 → 不注册路由，核心可用；
9. 禁用插件 → 路由 404、动作不可调用；
10. 无 setup 插件：`public/` 可读、运行期新增文件 404、错误形状与核心同为 `{message}`
    envelope；
11. 未声明的动作 → `unknown action: <name>`；越权动作 / 越界路径 → 拒绝并记 warn；
    `secret.get` 逐 key 判权（未声明 key / 宽声明 → 拒绝）；`http.request` 白名单外
    host / 私网与元数据地址 → 拒绝；
12. `public/` 下 `..` 逃逸 → 拒绝；目录路径无 `index.html` → `404`；超配额 → 拒绝加载；
13. 插件源码 require 白名单外的 Node 内置模块（`fs` / `http` 等）→ 构建期
    报错（不能留到运行期）；构建失败 → `build_failed` 降级；白名单内模块
    （buffer/util/url/events/assert）可 require 且可用；
14. entry sha256 登记：verify 与 build 两侧摘要一致才装载；
15. degraded 自动重试：`degraded` 插件 30s 后自动重试装载成功回 `ready`；
    `quarantined` 不重试；`httpProxy` 路由宿主直连反代、端口 0 URL 拒绝；
16. 内存熔断：执行体超过 `plugin.mem_limit_mb` 上限的分配失败只影响该插件；
17. 引擎替换自检：同一份插件在 `engine` 的两个实现下产出相同结果；错误只
    断言 `code` 与 `message` 前缀，不断言 stack 文本。

## 15. 与既有系统的边界

- 兼容层（空数据占位、旧字段名、无信封的裸 JSON）属于 `server` 层，**不进**插件体系。
  插件只服务新契约；给旧前端兜底是另一件事，混在一起会让两套契约都不可维护。
- WhatsApp 的目标形态：协议栈（baileys）由**独立外部服务**承载，whatsapp 插件用
  `httpProxy` 把 `/x/whatsapp/*` 整段反代过去（第 8.5 节）；核心不新增 whatsapp 业务
  服务。不建议在 Go 进程里重写 baileys，也不要把 baileys 塞进内嵌引擎——
  它需要一整套 Node platform API 与常驻 socket（见第 8.4 节）。
- 同一份代码不要既当主后端又当插件：接进来的是「能力」，不是「另一个完整服务」。
  进程边界一旦确定，就只通过动作与 RPC 交互。
