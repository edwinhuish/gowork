// @edwinhuish/gowork-plugin-sdk — 插件侧 SDK（monorepo 内置包）。
//
// 零依赖、ES + TypeScript 单文件：实现与类型合一。宿主在装载插件时预构建
// （bundle 进产物，写入 runtime/plugins/，进程内 default 引擎执行），插件作者
// 无需 npm 安装。
//
// API 模型（正本 docs/plugin-dev-guide.md）：顶层导出 definePlugin 与保留字表
// ReservedNames。setup 拿 PluginApp（app.router / app.on + 已授权能力命名空间），
// 请求链统一上下文 ctx（Context：ctx.req + 终端构造器 + set/get + 已授权能力
// 命名空间），中间件两参
// (ctx, next)，next() 返回内层响应值；反代出口是路由级 app.router.httpProxy，
// 注册进反代路由表，宿主装载后经 CompiledPlugin 的 __httpProxies 读取。
//
// 请求形状见宿主 docs/plugins.md「HTTP 过桥协议」：
// HTTPRequest  = { method, path(无 query), url?(完整地址含 query), query: Record<string, string[]>, headers: Record<string,string>, body: string(文本) }
// Response     = { status, headers?, body?: string | Uint8Array | ArrayBuffer, file?: string }
//   - body 为 string：宿主按 UTF-8 文本直通（帧 enc=t）；
//   - body 为 Uint8Array / ArrayBuffer：宿主按字节直通（帧 enc=bin，零膨胀，
//     内嵌引擎按字节过桥），进程内引擎专用；
//   - ctx.file(path) 产出文件引用（file 为插件包内相对路径，帧 enc=file）：
//     字节不进沙箱，宿主按插件目录读盘直写客户端（不受 1MB 响应体配额）。
//
// 实现纪律：运行目标是内嵌引擎（QuickJS）——运行时代码不用可选链（?.）/空值
// 合并（??）/对象展开（一律 Object.assign），esbuild target=ES2020 不会降级这三者。

/**
 * 过桥请求形状（宿主组装下发，插件不手写）。
 */
export interface HTTPRequest {
  /** /x/<plugin> 之后的路径段（无 query），如 "/customers/42" */
  path: string;
  /** 完整请求地址含 query（过桥时由宿主补 path?query）。缺省按 path 处理 */
  url?: string;
  method: string;
  /** 多值查询参数，与 r.URL.Query() 一致 */
  query: Record<string, string[]>;
  /** 小写键；宿主已剥除会话 Cookie */
  headers: Record<string, string>;
  /** 请求体 UTF-8 文本（已解码）；空请求体为空串。二进制负载请由客户端 base64 编码、插件自行解码 */
  body: string;
  /** 路径参数（路由匹配后注入，{param} 语法）；中间件阶段此字段为空对象 */
  params?: Record<string, string>;
}

/**
 * 响应值：纯数据对象（内存级描述符，非流）。中间件后置改写与 error 钩子直接
 * 读写它，宿主拿到后一次性写出。
 */
export interface Response {
  /** 200–599；越界由宿主折叠为 500 */
  status: number;
  /** 宿主覆盖 X-Request-ID；Set-Cookie 被丢弃；缺省 Content-Type 为 application/octet-stream */
  headers?: Record<string, string>;
  /**
   * 响应体。string：UTF-8 文本直通；Uint8Array / ArrayBuffer：字节直通
   * （宿主按帧 enc=bin 过桥，零膨胀，内嵌引擎直接下发字节）。
   * 不得超过宿主 payload 上限（1MB）。
   * file 存在时忽略 body（ctx.file 产出文件引用，两者互斥）。
   */
  body?: string | Uint8Array | ArrayBuffer;
  /**
   * 文件引用：插件包内的相对路径（ctx.file 产出，不接受手写——帧 enc=file
   * 由宿主按插件目录读盘直写，字节不进沙箱）。与 body 互斥。
   */
  file?: string;
}

/** 响应构造器参数：状态码与附加 headers。 */
export interface ResponseInit {
  status?: number;
  headers?: Record<string, string>;
}

/**
 * hono 风格请求对象：只暴露 path / url / method 三个属性与便捷取值方法，由 SDK
 * 在构造 ctx 时注入实现（宿主过桥形状不变）。原始记录不下发——headers 经
 * header(name)、query 经 query()/queries(name)、params 经 param(name)、body 经
 * json() 取值。
 */
export interface Request extends Pick<HTTPRequest, 'path' | 'url' | 'method'> {
  /** 取单个路径参数，不存在返回 undefined。 */
  param(name: string): string | undefined;
  /** 取单个查询参数（多值取第一个），不存在返回 undefined。 */
  query(name: string): string | undefined;
  /** 取查询参数全部值（与 ctx.req.query[name] 等价），不存在返回 undefined。 */
  queries(name: string): string[] | undefined;
  /** 取请求头，大小写不敏感，不存在返回 undefined。 */
  header(name: string): string | undefined;
  /** 请求体按 JSON 解析；空体 / 非法 JSON 返回 undefined（不抛错）。 */
  json<T = unknown>(): T | undefined;
}

/**
 * 统一上下文（正本 6.6 节）：路由 handler、中间件与 error 钩子拿到同一个对象。
 * 请求收拢在 ctx.req 下，响应构造器平铺在 ctx 顶层，已授权能力命名空间同样
 * 挂 ctx 顶层（storage / crm / secret / job / http，按宿主授权动态挂载，类型
 * 成员由 sync-sdk 生成的 sdk.d.ts 合并段提供）。
 * ctx 随请求结束失效：不要存进模块级变量，也不要在生命周期钩子里引用。
 */
export interface Context {
  /** 本次请求（hono 风格 Request）。 */
  readonly req: Request;
  // ---- 终端构造器：直接产出响应值，handler return 它 ----
  json(data: unknown, init?: ResponseInit): Response;
  html(html: string, init?: ResponseInit): Response;
  /** 纯文本响应：Content-Type 默认 text/plain; charset=UTF-8。 */
  text(text: string, init?: ResponseInit): Response;
  /** 二进制响应：宿主按字节直通，默认 application/octet-stream。 */
  binary(bytes: Uint8Array | ArrayBuffer, init?: ResponseInit): Response;
  /**
   * 文件引用构造器：return ctx.file("assets/logo.png") 后，宿主按插件包目录
   * 解析路径并读盘直写客户端（字节不进沙箱，不受 1MB 响应体配额）。
   * path 必须是插件包内相对路径（绝对路径与 ".." 穿越被宿主拒绝），文件缺失
   * 折叠 500。Content-Type 按扩展名推定（无扩展名按 octet-stream），init.headers 可覆盖。
   */
  file(path: string, init?: ResponseInit): Response;
  redirect(location: string, status?: number): Response;
  empty(status?: number): Response;
  /** 终端构造器：对象 → json、字符串 → text/html、null/undefined → 空响应体。 */
  send(body?: string | object | null): Response;
  /** 终端构造器：ctx.sendStatus(404) = 404 + 'Not Found'（text/plain）。 */
  sendStatus(code: number): Response;
  // ---- 链式草稿：每次链式调用返回新草稿，互不污染；终端构造器收口 ----
  status(code: number): ResponseDraft;
  /** 设置 HTTP 响应头（与请求级变量 set/get 无关）。 */
  header(name: string, value: string): ResponseDraft;
  /** 设置 Content-Type（短名如 'html'/'json'/'txt' 自动展开）。 */
  type(contentType: string): ResponseDraft;
  // ---- 请求级变量（Hono Context 对齐）----
  /** 存入本次请求上下文，返回 ctx 自身可链式调用；与响应头无关。 */
  set(key: string, value: unknown): Context;
  /** 读取请求级变量，不存在返回 undefined。 */
  get<T = unknown>(key: string): T | undefined;
}

/**
 * 链式响应草稿：status/header/type 各自返回新草稿（不可变累积），终端构造器
 * （json/html/binary/file/redirect/empty/send/sendStatus）读草稿产出 Response。
 * 显式 init 参数优先于草稿状态。
 */
export interface ResponseDraft {
  status(code: number): ResponseDraft;
  header(name: string, value: string): ResponseDraft;
  type(contentType: string): ResponseDraft;
  json(data: unknown, init?: ResponseInit): Response;
  html(html: string, init?: ResponseInit): Response;
  text(text: string, init?: ResponseInit): Response;
  binary(bytes: Uint8Array | ArrayBuffer, init?: ResponseInit): Response;
  file(path: string, init?: ResponseInit): Response;
  redirect(location: string, status?: number): Response;
  empty(status?: number): Response;
  send(body?: string | object | null): Response;
  sendStatus(code: number): Response;
}

/**
 * 生命周期上下文（正本 9.2 事件表）：start/stop 钩子入参。仅挂载全局能力
 * 命名空间（storage / crm / secret / job / http，按宿主授权动态挂载），没有
 * req 与响应构造器——类型层面挡住「在生命周期里碰请求」的误用。
 */
export interface LifecycleContext {}

/**
 * 路由 handler（正本 6.2 节）：统一 (ctx) => 响应值 | Promise<响应值>。
 * 返回 undefined / 非对象时宿主折叠 500。
 */
export type Handler = (ctx: Context) => ResponseValue | Promise<ResponseValue>;

/** 响应值别名（纯数据对象）。 */
export type ResponseValue = Response;

/**
 * 两参中间件（正本 6.3 节）：在路由匹配之前执行（此时 req.param(name) 全为 undefined）。
 * next() 放行并返回内层响应值；前置短路不调 next 直接 return；后置改写拿
 * next() 的产物整体复制修改后 return 新对象。同步 throw / reject 进错误链。
 * 既不调 next 也不返回响应值时视为透传（链继续）。
 */
export type Middleware = (
  ctx: Context,
  next: () => ResponseValue | Promise<ResponseValue>,
) => ResponseValue | Promise<ResponseValue>;

/**
 * 全局错误处理钩子（正本 6.4 节）：app.on("error", fn) 注册在 app 上，最后一
 * 次注册为准（覆盖非叠加）。fn 第二参是本次请求的同一个 ctx，返回响应值即
 * 生效；返回 undefined/null 或再抛错 → 兜底 500 {message:'internal error'}。
 */
export type ErrorHandler = (
  err: unknown,
  ctx: Context,
) => ResponseValue | Promise<ResponseValue> | void;

/** fallback handler：路由器未命中任何路径时调用（方法不符的 405 仍由路由器自答）。 */
export type FallbackHandler = (ctx: Context) => ResponseValue | Promise<ResponseValue>;

/** 宿主注入给 init 的运行上下文。 */
export interface PluginContextInfo {
  /** 插件挂载前缀（如 /x/ai），仅供展示/跳转；路由路径不含它（宿主已剥前缀）。 */
  readonly basePath: string;
  /** 插件目录绝对路径。 */
  readonly pluginDir: string;
}

/**
 * 插件在 setup 里可用的应用接口（正本 9.2 节）：router / on + 已授权能力命名
 * 空间（storage / crm / secret / job / http，按宿主授权动态挂载，类型成员由
 * sync-sdk 生成的 sdk.d.ts 合并段提供）。
 */
export interface PluginApp {
  readonly name: string;
  readonly version: string;
  readonly basePath: string;
  readonly pluginDir: string;
  /** 路由器（正本 9.3 节）：use / 方法注册 / httpProxy / fallback / createRouter。 */
  readonly router: PluginRouter;
  /** 统一事件入口（正本 9.2 事件表）：start / stop / error 三个事件都从这里注册。 */
  on(event: PluginEvent, handler: PluginEventHandler): void;
}

/** app.on 支持的事件（正本 9.2 事件表）。 */
export type PluginEvent = 'start' | 'stop' | 'error';

/** 事件处理器：start/stop 拿 LifecycleContext，error 拿 (err, ctx)。 */
export type PluginEventHandler =
  | ((lctx: LifecycleContext) => void | Promise<void>)
  | ((err: unknown, ctx: Context) => ResponseValue | Promise<ResponseValue> | void);

/** 插件路由器（正本 9.3 节）。 */
export interface PluginRouter {
  get(path: string, handler: Handler): void;
  post(path: string, handler: Handler): void;
  put(path: string, handler: Handler): void;
  patch(path: string, handler: Handler): void;
  delete(path: string, handler: Handler): void;
  /** 注册任意方法路由（405 的 Allow 不含它）。 */
  all(path: string, handler: Handler): void;
  /** 两参中间件（正本 6.3 节）：无路径限定、无子路由器挂载；路径限定用 ctx.req.path 自判。 */
  use(fn: Middleware): void;
  /** 未匹配兜底；未注册时默认 404 {message:'not found', code:'NOT_FOUND'}。 */
  fallback(fn: FallbackHandler): void;
  /**
   * 反代路由（正本 6.5 节）：与普通路由同级同池按注册顺序先命中先得；命中即
   * 整条转发（目标收到 targetUrl + 命中 route 之后的剩余路径），不再进入插件
   * 的任何代码。targetUrl 必须合法 http/https，端口可省略（默认 80/443），
   * 端口 0 无效拒绝；同一 route 重复声明最后一次为准。
   */
  httpProxy(route: string, targetUrl: string): void;
  /** 派生带前缀的子路由器：不继承本层中间件；子路由未命中逐级回落父级 fallback / 默认 404。 */
  createRouter(prefix: string): PluginRouter;
}

/** 反代路由表项（宿主经 CompiledPlugin.__httpProxies 读取）。 */
export interface HttpProxyRoute {
  /** 插件内相对路径（可含 {param}）。 */
  route: string;
  /** 转发目标（http/https）。 */
  target: string;
}

/** definePlugin 的参数（正本 2.2 节）：无 entry（宿主自动发现），无反代清单。 */
export interface PluginDefinition {
  name: string;
  version?: string;
  permissions?: string[];
  /** 省略即纯元数据插件（如只有 public/ 静态资源的插件）。 */
  setup?(app: PluginApp): void | Promise<void>;
}

/**
 * definePlugin 的返回值：运行器（宿主 goja 引擎 / nodejs 外壳）消费的标准契约
 * 对象。宿主不感知插件内部的路由/中间件结构，只对接 init/start/stop/dispatch。
 */
export interface CompiledPlugin {
  readonly name: string;
  readonly version: string;
  /** 绑定运行上下文并执行 setup。只允许调用一次。 */
  init(ctx: PluginContextInfo): void | Promise<void>;
  /** 串行执行 start 钩子（装载完成后由运行器调用；抛错即装载失败）。 */
  start(): void | Promise<void>;
  /** 逆序执行 stop 钩子（卸载前由运行器调用；失败仅 warn 不阻塞销毁）。 */
  stop(): void | Promise<void>;
  /** 请求分发入口；未 init 即调用返回 500。 */
  dispatch(req: HTTPRequest): Response | Promise<Response>;
  /** 反代路由表访问器（函数取值，兼容 goja；宿主装载后读取）。 */
  __httpProxies(): HttpProxyRoute[];
}

// ---- 常量表 ----

/** 常见状态码短语（sendStatus 用；内嵌引擎没有 Node 的 http.STATUS_CODES）。 */
const STATUS_TEXT: Record<number, string> = {
  200: 'OK', 201: 'Created', 202: 'Accepted', 204: 'No Content',
  301: 'Moved Permanently', 302: 'Found', 304: 'Not Modified',
  400: 'Bad Request', 401: 'Unauthorized', 403: 'Forbidden', 404: 'Not Found',
  405: 'Method Not Allowed', 409: 'Conflict', 413: 'Payload Too Large',
  415: 'Unsupported Media Type', 422: 'Unprocessable Entity', 429: 'Too Many Requests',
  500: 'Internal Server Error', 501: 'Not Implemented', 502: 'Bad Gateway',
  503: 'Service Unavailable', 504: 'Gateway Timeout',
};

/** ctx.type 短名展开表（含 '/' 的取值按原样使用）。 */
const MIME_TYPES: Record<string, string> = {
  html: 'text/html; charset=utf-8',
  json: 'application/json; charset=utf-8',
  txt: 'text/plain; charset=utf-8',
  text: 'text/plain; charset=utf-8',
  xml: 'application/xml',
  csv: 'text/csv',
  css: 'text/css',
  js: 'text/javascript',
  png: 'image/png',
  jpg: 'image/jpeg',
  jpeg: 'image/jpeg',
  gif: 'image/gif',
  svg: 'image/svg+xml',
  webp: 'image/webp',
  ico: 'image/x-icon',
  pdf: 'application/pdf',
  zip: 'application/zip',
  mp4: 'video/mp4',
  woff: 'font/woff',
  woff2: 'font/woff2',
};

/** ctx.file 按扩展名推定 Content-Type（无扩展名 / 未知扩展名按 octet-stream）。 */
const FILE_TYPES: Record<string, string> = {
  html: 'text/html; charset=utf-8',
  htm: 'text/html; charset=utf-8',
  json: 'application/json; charset=utf-8',
  txt: 'text/plain; charset=utf-8',
  css: 'text/css',
  js: 'text/javascript',
  mjs: 'text/javascript',
  xml: 'application/xml',
  csv: 'text/csv',
  md: 'text/markdown; charset=utf-8',
  png: 'image/png',
  jpg: 'image/jpeg',
  jpeg: 'image/jpeg',
  gif: 'image/gif',
  svg: 'image/svg+xml',
  webp: 'image/webp',
  ico: 'image/x-icon',
  pdf: 'application/pdf',
  zip: 'application/zip',
  mp4: 'video/mp4',
  woff: 'font/woff',
  woff2: 'font/woff2',
};

/** 默认响应形状（对齐 docs/contracts/api.md 错误码约定）。 */
function default404(): Response {
  return jsonResponse({ message: 'not found', code: 'NOT_FOUND' }, { status: 404 });
}

function default405(allowed: string[]): Response {
  return jsonResponse({ message: 'method not allowed' }, {
    status: 405,
    headers: { Allow: allowed.join(', ') },
  });
}

/** 无人接的错误默认形状：500 {message:'internal error'}（正本 6.4 节）。 */
function default500(): Response {
  return jsonResponse({ message: 'internal error' }, { status: 500 });
}

// ---- 响应值构造内核（模块私有；ctx 方法与草稿都委托到这里）----

function jsonResponse(
  data: unknown,
  init?: { status?: number; headers?: Record<string, string> },
): Response {
  const headers: Record<string, string> = Object.assign({}, (init && init.headers) || {});
  if (!hasHeader(headers, 'content-type')) {
    headers['Content-Type'] = 'application/json; charset=utf-8';
  }
  return { status: (init && init.status) || 200, headers, body: JSON.stringify(data) };
}

function htmlResponse(
  html: string,
  init?: { status?: number; headers?: Record<string, string> },
): Response {
  const headers: Record<string, string> = Object.assign({}, (init && init.headers) || {});
  if (!hasHeader(headers, 'content-type')) {
    headers['Content-Type'] = 'text/html; charset=utf-8';
  }
  return { status: (init && init.status) || 200, headers, body: html };
}

function textResponse(
  text: string,
  init?: { status?: number; headers?: Record<string, string> },
): Response {
  const headers: Record<string, string> = Object.assign({}, (init && init.headers) || {});
  if (!hasHeader(headers, 'content-type')) {
    headers['Content-Type'] = 'text/plain; charset=UTF-8';
  }
  return { status: (init && init.status) || 200, headers, body: String(text == null ? '' : text) };
}

function binaryResponse(
  bytes: Uint8Array | ArrayBuffer,
  init?: { status?: number; headers?: Record<string, string> },
): Response {
  const headers: Record<string, string> = Object.assign({}, (init && init.headers) || {});
  if (!hasHeader(headers, 'content-type')) {
    headers['Content-Type'] = 'application/octet-stream';
  }
  return { status: (init && init.status) || 200, headers, body: bytes };
}

function fileResponse(
  path: string,
  init?: { status?: number; headers?: Record<string, string> },
): Response {
  const p = String(path || '');
  if (p === '') throw new Error('ctx.file 需要插件包内的相对路径');
  const headers: Record<string, string> = Object.assign({}, (init && init.headers) || {});
  if (!hasHeader(headers, 'content-type')) {
    headers['Content-Type'] = fileContentType(p);
  }
  const res: Response = { status: (init && init.status) || 200, headers, file: p };
  return res;
}

function redirectResponse(location: string, status?: number): Response {
  const headers: Record<string, string> = { Location: location };
  return { status: status || 302, headers, body: '' };
}

function emptyResponse(status?: number): Response {
  return { status: status || 204, headers: {}, body: '' };
}

/** headers 里是否已有某键（大小写不敏感）。 */
function hasHeader(headers: Record<string, string>, lower: string): boolean {
  const keys = Object.keys(headers);
  for (let i = 0; i < keys.length; i++) {
    if (keys[i].toLowerCase() === lower) return true;
  }
  return false;
}

/** 按扩展名推定文件 Content-Type。 */
function fileContentType(path: string): string {
  const name = path.split('?')[0].split('#')[0];
  const dot = name.lastIndexOf('.');
  if (dot < 0 || dot === name.length - 1) return 'application/octet-stream';
  const ext = name.slice(dot + 1).toLowerCase();
  return FILE_TYPES[ext] || 'application/octet-stream';
}

/** 任意 throw 值转消息文本（取 message 字段，其余 String()）。 */
function errorText(err: unknown): string {
  if (err && typeof err === 'object' && typeof (err as { message?: unknown }).message === 'string') {
    return (err as { message: string }).message;
  }
  return String(err);
}

/** Promise 判定（thenable 也算；宿主 Drain 泵都能处理）。 */
function isPromise(x: unknown): x is Promise<unknown> {
  return !!x && typeof (x as { then?: unknown }).then === 'function';
}

/** 响应值判定：非空对象且 status 是数字（error 钩子返回值生效性判定用）。 */
function isResponseObject(x: unknown): x is Response {
  return !!x && typeof x === 'object' && typeof (x as { status?: unknown }).status === 'number';
}

/** 路径段化：去 query、按 / 切分、去空段。 */
function pathSegsOf(p: string): string[] {
  return String(p || '').split('?')[0].split('/').filter((s) => s !== '');
}

/** decodeURIComponent 的安全版（非法序列原样返回，不炸请求路径）。 */
function decodeSeg(s: string): string {
  try {
    return decodeURIComponent(s);
  } catch {
    return s;
  }
}

// base64 解码不用 TextDecoder（内嵌引擎 goja 没有这个 Web API），走
// encodeURIComponent 的经典等价实现。SDK 顶层不导出它（正本 9.1 节：顶层只导出
// definePlugin）；插件需要时自备同形实现。
declare function atob(s: string): string;
declare function decodeURIComponent(s: string): string;

function decodeBase64(s: string | null | undefined): string {
  if (s == null || s === '') return '';
  const bin = atob(s);
  const parts: string[] = [];
  for (let i = 0; i < bin.length; i++) {
    parts.push('%' + ('00' + bin.charCodeAt(i).toString(16)).slice(-2));
  }
  try {
    return decodeURIComponent(parts.join(''));
  } catch {
    return bin; // 非 UTF-8 序列按 latin1 原样返回，不炸请求路径
  }
}

/**
 * 反代目标校验（正本 6.5 节）：合法 http/https URL；端口可省略（宿主拨号时按
 * 80/443 补默认）；显式端口 0 无效拒绝。返回去尾斜杠的规范化目标（拼接剩余
 * 路径时不产生双斜杠）。
 */
function validateProxyTarget(url: string): string {
  const raw = String(url || '').trim();
  const m = /^https?:\/\/[^\s/$?#]+(?:\/[^\s]*)?$/i.exec(raw);
  if (!m) {
    throw new Error('httpProxy targetUrl 必须是合法的 http:// / https:// URL: ' + raw);
  }
  const authority = raw.replace(/^https?:\/\//i, '').split('/')[0];
  const pm = /:(\d+)$/.exec(authority);
  if (pm) {
    const port = Number(pm[1]);
    if (port === 0 || port > 65535) {
      throw new Error('httpProxy targetUrl 端口无效: ' + raw);
    }
  }
  return raw.replace(/\/+$/, '');
}

// ==========================================
// 路由器内核
// ==========================================

/** 路由表项：方法、{param} 段、handler。 */
interface RouteEntry {
  method: string; // 大写方法；'*' 表示 all
  segments: string[];
  handler: Handler;
}

/** 反代注册的原始记录（按注册顺序；同一 route 重复声明覆盖）。 */
interface ProxyEntry extends HttpProxyRoute {}

/** 路由器内部形状：公开方法 + 运行器内部通道。 */
interface RouterInternal extends PluginRouter {
  /** 请求分发（definePlugin.dispatch 与父路由器委托用）；ctx 由调用方传入以共享。 */
  __dispatch(req: HTTPRequest, ctx: Context): ResponseValue | Promise<ResponseValue>;
  /** 反代路由表（注册顺序）。 */
  __proxyRoutes: ProxyEntry[];
  /** 仅供父级委托判定：本层自身 prefix 的段。 */
  relPrefixSegsForParent: string[];
}

/**
 * 创建插件侧路由器（正本 9.3 节）。路径参数 {param} 经 ctx.req.param(name) 取；
 * query 不参与匹配；同路径方法不符 405（带 Allow）；未命中走 fallback / 默认
 * 404。use 只接受两参中间件；createRouter 子路由器不继承本层中间件，未命中
 * 逐级回落父级 fallback / 默认 404。
 *
 * 前缀语义：本层路径 = fullPrefix（父前缀 + 自身 prefix）之下的相对路径；
 * 根路由器 fullPrefix 为空。
 */
function createRouter(prefix: string, parentFullPrefixSegs: string[]): RouterInternal {
  const fullPrefixSegs = parentFullPrefixSegs.concat(
    String(prefix || '').split('/').filter((s) => s !== ''),
  );
  const routes: RouteEntry[] = [];
  const middlewares: Middleware[] = [];
  let fallback: FallbackHandler | null = null;
  const children: RouterInternal[] = [];
  // 子路由器的相对前缀段（父级委托判定用）：自身 prefix 的段。
  const relPrefixSegs = String(prefix || '').split('/').filter((s) => s !== '');
  const proxyRoutes: ProxyEntry[] = [];
  let order = 0; // 注册顺序（普通与反代同池先命中先得；本表只记普通路由序）

  function add(method: string, path: string, handler: Handler): void {
    const segs = String(path || '').split('/').filter((s) => s !== '');
    if (segs.length === 0) {
      throw new Error('路由路径不能为空（根路径请用 "/" 之下的具体段或 fallback）');
    }
    routes.push({ method: method, segments: segs, handler: handler });
    order++;
  }

  /** {param} 段匹配；命中返回 params，否则 null。 */
  function matchRoute(segments: string[], pathSegments: string[]): Record<string, string> | null {
    if (segments.length !== pathSegments.length) return null;
    const params: Record<string, string> = {};
    for (let i = 0; i < segments.length; i++) {
      const seg = segments[i];
      const m = /^\{([a-zA-Z][a-zA-Z0-9_]*)\}$/.exec(seg);
      if (m) {
        params[m[1]] = decodeSeg(pathSegments[i]);
      } else if (seg !== pathSegments[i]) {
        return null;
      }
    }
    return params;
  }

  /** 反代路由登记：校验目标、去尾斜杠；同一 route 重复声明最后一次为准。 */
  function upsertProxy(route: string, target: string): void {
    const normalizedRoute = '/' + String(route || '').split('/').filter((s) => s !== '').join('/');
    const normalizedTarget = validateProxyTarget(target);
    for (let i = 0; i < proxyRoutes.length; i++) {
      if (proxyRoutes[i].route === normalizedRoute) {
        proxyRoutes[i] = { route: normalizedRoute, target: normalizedTarget };
        return;
      }
    }
    proxyRoutes.push({ route: normalizedRoute, target: normalizedTarget });
  }

  /**
   * 链执行（正本 6.3/6.4 节）：middlewares 按注册顺序串链，终点 coreGuard（路由
   * 匹配 → 405 → 子路由器 → fallback / 默认 404）。next() 返回内层响应值；
   * 前置短路不调 next 直接 return 响应值；两者都不做视为透传。同步 throw /
   * reject 向上传播（definePlugin.dispatch 统一进 app.on("error")）。
   */
  function runChain(ctx: Context, req: HTTPRequest, i: number): ResponseValue | Promise<ResponseValue> {
    if (i >= middlewares.length) return coreGuard(ctx, req);
    const fn = middlewares[i];
    let nextResult: ResponseValue | Promise<ResponseValue> | undefined;
    const next = (): ResponseValue | Promise<ResponseValue> => {
      nextResult = runChain(ctx, req, i + 1);
      return nextResult;
    };
    let out: ResponseValue | Promise<ResponseValue>;
    try {
      out = fn(ctx, next);
    } catch (err) {
      throw err; // 同步 throw 直接向上传播
    }
    if (isPromise(out)) {
      return (out as Promise<ResponseValue>).then((v) => {
        if (v !== undefined && v !== null) return v; // 后置改写 / 短路
        return nextResult as ResponseValue; // 透传内层结果（可能仍是 Promise，自动摊平）
      });
    }
    if (out !== undefined && out !== null) return out;
    if (nextResult !== undefined) return nextResult;
    // 既不返回响应值也不调 next：视为透传，继续链。
    return runChain(ctx, req, i + 1);
  }

  /**
   * 核心裁决：剥掉本层前缀 → 普通路由按注册顺序匹配（405 优先于子路由器与
   * fallback）→ 子路由器逐级委托（未命中回落）→ fallback / 默认 404。
   */
  function coreGuard(ctx: Context, req: HTTPRequest): ResponseValue | Promise<ResponseValue> {
    let segs = pathSegsOf(req.path);
    if (fullPrefixSegs.length > 0) {
      if (segs.length < fullPrefixSegs.length) return default404();
      for (let i = 0; i < fullPrefixSegs.length; i++) {
        if (segs[i] !== fullPrefixSegs[i]) return default404();
      }
      segs = segs.slice(fullPrefixSegs.length);
    }
    const pathMatched: string[] = [];
    for (let i = 0; i < routes.length; i++) {
      const route = routes[i];
      const params = matchRoute(route.segments, segs);
      if (params === null) continue;
      if (route.method === '*' || route.method === req.method.toUpperCase()) {
        // 命中：注入路径参数（原地合并进 ctx.req.params；中间件阶段 params 是空对象）。
        Object.assign((ctx.req as unknown as { params: Record<string, string> }).params, params);
        return route.handler(ctx);
      }
      if (pathMatched.indexOf(route.method) < 0) pathMatched.push(route.method);
    }
    if (pathMatched.length > 0) return default405(pathMatched);
    // 子路由器逐级委托：相对前缀命中才进入；未命中回落本层。
    for (let i = 0; i < children.length; i++) {
      const child = children[i];
      if (!startsWithSegs(segs, child.relPrefixSegsForParent)) continue;
      const res = child.__dispatch(req, ctx);
      if (!isDefault404(res)) return res;
    }
    if (fallback) return fallback(ctx);
    return default404();
  }

  const internal: RouterInternal = {
    get: (path, handler) => add('GET', path, handler),
    post: (path, handler) => add('POST', path, handler),
    put: (path, handler) => add('PUT', path, handler),
    patch: (path, handler) => add('PATCH', path, handler),
    delete: (path, handler) => add('DELETE', path, handler),
    all: (path, handler) => add('*', path, handler),
    use: (fn) => {
      middlewares.push(fn);
    },
    fallback: (fn) => {
      fallback = fn;
    },
    httpProxy: (route, target) => {
      upsertProxy(route, target);
    },
    createRouter: (childPrefix) => {
      const child = createRouter(childPrefix, fullPrefixSegs);
      children.push(child);
      return child;
    },
    __dispatch: (req, ctx) => runChain(ctx, req, 0),
    __proxyRoutes: proxyRoutes,
    relPrefixSegsForParent: relPrefixSegs,
  };
  return internal;
}

/** segs 是否以 prefix 开头（空 prefix 视为命中）。 */
function startsWithSegs(segs: string[], prefix: string[]): boolean {
  if (prefix.length === 0) return true;
  if (segs.length < prefix.length) return false;
  for (let i = 0; i < prefix.length; i++) {
    if (segs[i] !== prefix[i]) return false;
  }
  return true;
}

/** 判定响应值是否是默认 404 形状（子路由器未命中回落判定用）。 */
function isDefault404(res: ResponseValue | Promise<ResponseValue>): boolean {
  if (res === null || typeof res !== 'object' || isPromise(res)) return false;
  const r = res as Response;
  if (r.status !== 404 || r.file != null) return false;
  try {
    const parsed = JSON.parse(typeof r.body === 'string' ? r.body : '') as { code?: string; message?: string };
    return parsed.code === 'NOT_FOUND' && parsed.message === 'not found';
  } catch {
    return false;
  }
}

/** 合并草稿状态与显式 init：init 优先。 */
function mergeDraftInit(
  state: DraftState,
  init?: ResponseInit,
): { status?: number; headers: Record<string, string> } {
  return {
    status: init && init.status !== undefined ? init.status : state.status,
    headers: Object.assign({}, state.headers, (init && init.headers) || {}),
  };
}

/** 草稿内部状态：累积的状态码与响应头。 */
interface DraftState {
  status?: number;
  headers: Record<string, string>;
}

/** Content-Type 短名展开（含 '/' 的取值按原样使用）。 */
function expandCT(ct: string): string {
  const s = String(ct).replace(/^\./, '');
  if (s.indexOf('/') >= 0) return s;
  return MIME_TYPES[s] || 'application/octet-stream';
}

/** 构造链式草稿（不可变：每个链式方法都返回新草稿，防中间件污染）。 */
function makeDraft(state: DraftState): ResponseDraft {
  return {
    status(code) {
      return makeDraft({ status: code, headers: Object.assign({}, state.headers) });
    },
    header(name, value) {
      const headers: Record<string, string> = Object.assign({}, state.headers);
      headers[name] = value;
      return makeDraft({ status: state.status, headers: headers });
    },
    type(contentType) {
      const headers: Record<string, string> = Object.assign({}, state.headers);
      headers['Content-Type'] = expandCT(contentType);
      return makeDraft({ status: state.status, headers: headers });
    },
    json: (data, init) => jsonResponse(data, mergeDraftInit(state, init)),
    html: (s, init) => htmlResponse(s, mergeDraftInit(state, init)),
    text: (s, init) => textResponse(s, mergeDraftInit(state, init)),
    binary: (bytes, init) => binaryResponse(bytes, mergeDraftInit(state, init)),
    file: (path, init) => fileResponse(path, mergeDraftInit(state, init)),
    redirect: (location, statusArg) =>
      redirectResponse(location, statusArg !== undefined ? statusArg : state.status),
    empty: (statusArg) => emptyResponse(statusArg !== undefined ? statusArg : state.status),
    send(body) {
      const init = mergeDraftInit(state);
      if (body === null || body === undefined) return emptyResponse(init.status === undefined ? 200 : init.status);
      if (typeof body === 'string') return htmlResponse(body, init);
      return jsonResponse(body, init);
    },
    sendStatus(code) {
      const phrase = STATUS_TEXT[code] || String(code);
      return textResponse(code + ' ' + phrase, mergeDraftInit(state, { status: code }));
    },
  };
}

/**
 * 构造统一上下文 ctx（正本 6.6 节）：请求 + 终端构造器 + 链式草稿入口 +
 * 请求级变量 + 已授权能力命名空间。同一个 ctx 对象贯穿中间件 → handler →
 * error 钩子。
 */
function makeCtx(req: HTTPRequest, vars: Record<string, unknown>): Context {
  const headers: Record<string, string> = (req && req.headers) || {};
  const getHeader = (name: string): string | undefined => {
    const key = String(name).toLowerCase();
    const keys = Object.keys(headers);
    for (let i = 0; i < keys.length; i++) {
      if (keys[i].toLowerCase() === key) return headers[keys[i]];
    }
    return undefined;
  };
  // fullReq 是 req 的浅拷贝：params 可变（路由命中后经 __dispatch 注入到这个
  // params 对象上），便捷方法按 hono Request 形状注入。ctx.req 与 handler/中间件
  // 共享同一引用。
  const paramsBox: Record<string, string> = (req && req.params) || {};
  const fullReq: Request = Object.assign({}, req, {
    params: paramsBox,
    param(name: string) {
      return paramsBox[String(name)];
    },
    query(name: string) {
      const q = (req && req.query) || {};
      const vals = q[String(name)];
      return vals && vals.length > 0 ? vals[0] : undefined;
    },
    queries(name: string) {
      return ((req && req.query) || {})[String(name)];
    },
    header: getHeader,
    json<T = unknown>() {
      const body = (req && req.body) || '';
      if (!body) return undefined;
      try {
        return JSON.parse(body) as T;
      } catch (e) {
        return undefined;
      }
    },
  }) as Request;

  // 能力命名空间成员由 mountCapabilities 运行期挂载（sdk-caps.d.ts merge 进
  // 接口）；字面量只含 SDK 正本成员，故断言补齐 merge 成员。
  const ctx = {
    req: fullReq,
    json: (data, init) => jsonResponse(data, init),
    html: (s, init) => htmlResponse(s, init),
    text: (s, init) => textResponse(s, init),
    binary: (bytes, init) => binaryResponse(bytes, init),
    file: (path, init) => fileResponse(path, init),
    redirect: (location, status) => redirectResponse(location, status),
    empty: (status) => emptyResponse(status),
    send(body) {
      if (body === null || body === undefined) return emptyResponse(200);
      if (typeof body === 'string') return htmlResponse(body, {});
      return jsonResponse(body, {});
    },
    sendStatus(code) {
      const phrase = STATUS_TEXT[code] || String(code);
      return textResponse(code + ' ' + phrase, { status: code });
    },
    status(code) {
      return makeDraft({ status: code, headers: {} });
    },
    header(name, value) {
      return makeDraft({ headers: { [name]: value } } as DraftState);
    },
    type(contentType) {
      return makeDraft({ headers: { 'Content-Type': expandCT(contentType) } } as DraftState);
    },
    set(key, value) {
      vars[String(key)] = value;
      return ctx;
    },
    get<T>(key: string): T | undefined {
      return vars[String(key)] as T | undefined;
    },
  } as Context;
  return ctx;
}

// ==========================================
// 能力命名空间挂载（正本 docs/plugin-dev-guide.md「能力命名空间」节）
// ==========================================
//
// 宿主在引擎全局注入 __capabilities（授权清单 GrantedJSON 字符串，形状：
// [{"ns":"storage","methods":[{name,action,params}]},
//  {"ns":"secret","keys":[...],"methods":[...]}]）。SDK 解析后把每个已授权
// 命名空间挂成 app / ctx / 生命周期 lctx 上的对象：target.<ns>.<method>(...args)
// ——位置参数按授权清单登记的 params 名按序组装成 payload 对象过桥。
// 未授权的命名空间不挂载（访问即 undefined），宿主过桥层还会逐调用判权兜底。

/** 与 Go 侧 capabilities.Reserved 完全一致（34 词，两侧同步维护）。 */
export const ReservedNames: readonly string[] = [
  'basePath', 'binary', 'call', 'cache', 'crm', 'empty', 'exec', 'file', 'fs',
  'get', 'header', 'html', 'http', 'job', 'json', 'jsenv', 'kv', 'logger',
  'name', 'net', 'on', 'redirect', 'req', 'router', 'secret', 'send',
  'sendStatus', 'set', 'status', 'storage', 'text', 'type', 'version',
  'websocket',
];

/** 目录已占用的业务命名空间（与 Go 侧 capabilities.usedNamespaces 一致）：
 * 它们命中保留字表是合法占用，保留字校验对它们豁免——call/kv/logger 是
 * 防复活保留（logger：插件日志走引擎注入的 console），
 * net/cache 是权限类别词汇，fs/exec/jsenv/websocket 是系统命名空间预留。 */
const UsedNamespaces: Record<string, boolean> = {
  storage: true,
  crm: true,
  secret: true,
  job: true,
  http: true,
};

/** 授权清单条目（GrantedJSON 的最小解析形状）。 */
interface CapabilityGrant {
  ns: string;
  keys?: string[];
  methods: Array<{ name: string; action: string; params: string[] }>;
}

/**
 * 解析宿主注入的 __capabilities：字符串则 JSON.parse，失败 / 未定义 / 非数组
 * 一律按空清单（无能力挂载）处理——插件在 manifest 求值等无宿主环境里装载
 * 时安静降级，不炸装载。
 */
function parseGrants(raw: unknown): CapabilityGrant[] {
  if (typeof raw !== 'string' || raw === '') return [];
  try {
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed as CapabilityGrant[];
  } catch {
    return [];
  }
}

/**
 * 挂载已授权能力命名空间到 target 顶层。撞名 fail fast：命名空间命中保留字表
 * （目录占用豁免）或 target 上已有同名成员（own / 继承都算）即 throw——
 * definePlugin 抛错等于装载失败，插件进 quarantine，不会静默覆盖宿主或 SDK
 * 的既有成员。
 */
// target 用 Record<string, unknown> 接收接口对象（能力成员运行期动态挂载）；
// 调用处传 PluginApp / LifecycleContext / Context 实例。
function mountCapabilities(target: object, label: string): void {
  const t = target as Record<string, unknown>;
  const grants = parseGrants((globalThis as unknown as { __capabilities?: unknown }).__capabilities);
  for (let i = 0; i < grants.length; i++) {
    const grant = grants[i];
    const ns = String(grant && grant.ns || '');
    if (ns === '') continue;
    if (ReservedNames.indexOf(ns) >= 0 && !UsedNamespaces[ns]) {
      throw new Error(
        '能力命名空间 "' + ns + '" 与 SDK 保留字冲突（' + label + ns +
        '），请改用其他命名空间或检查宿主能力目录',
      );
    }
    if (ns in t) {
      throw new Error(
        '能力命名空间 "' + ns + '" 在 ' + label.replace(/\.$/, '') +
        ' 上已有同名成员，拒绝覆盖挂载（撞名即装载失败）',
      );
    }
    const nsObj: Record<string, unknown> = {};
    const methods = (grant && grant.methods) || [];
    for (let j = 0; j < methods.length; j++) {
      const m = methods[j];
      if (!m || typeof m.action !== 'string' || m.action === '') continue;
      const action = m.action;
      const params: string[] = Array.isArray(m.params) ? m.params : [];
      // 闭包持有本方法的动作名与参数名表；调用时按位置实参组装 payload。
      nsObj[String(m.name || '')] = function () {
        const payload: Record<string, unknown> = {};
        for (let k = 0; k < params.length; k++) {
          payload[params[k]] = arguments[k];
        }
        return bridgeCall(action, payload);
      };
    }
    // 参数化能力（如 secret）：把授权到的参数值集合挂成 <ns>.keys 只读数组，
    // 供插件枚举自己声明到的密钥；bridge 判权仍逐调用兜底（越权 key 直接拒绝）。
    if (Array.isArray(grant.keys) && grant.keys.length > 0) {
      Object.defineProperty(nsObj, 'keys', {
        value: grant.keys.slice(),
        enumerable: true,
        writable: false,
        configurable: false,
      });
    }
    Object.defineProperty(t, ns, {
      value: nsObj,
      enumerable: true,
      writable: false,
      configurable: false,
    });
  }
}

// ==========================================
// 动作调用桥（正本第 5 节）
// ==========================================
//
// 能力命名空间方法（app.<ns>.<method> / ctx.<ns>.<method> / 生命周期
// lctx.<ns>.<method>）都落到它：宿主在内嵌引擎里注入
// __plugin.call(action, payloadJSON) -> Promise<resultJSON> 内部通道。
// payload 与返回值都是 JSON 文本，各限 1MB、同插件串行、失败抛错——限额与
// 守门由宿主执行，SDK 只做形状转换。

function getCallBridge(): ((action: string, payloadJSON: string) => unknown) | null {
  // typeof 守卫：manifest 求值环境没有 __plugin。
  const g = globalThis as unknown as { __plugin?: { call?: unknown } };
  if (g && g.__plugin && typeof g.__plugin.call === 'function') {
    return g.__plugin.call as (action: string, payloadJSON: string) => unknown;
  }
  return null;
}

function bridgeCall<T>(action: string, payload?: Record<string, unknown>): Promise<T> {
  const bridge = getCallBridge();
  if (!bridge) {
    return Promise.reject(new Error('call 不可用：当前运行环境没有注入宿主动作桥（__plugin.call）'));
  }
  const name = String(action || '');
  if (name === '') return Promise.reject(new Error('call 的 action 不能为空'));
  let json: string;
  try {
    json = JSON.stringify(payload === undefined || payload === null ? {} : payload);
  } catch (err) {
    return Promise.reject(new Error('call 的 payload 必须可 JSON 序列化: ' + errorText(err)));
  }
  let out: unknown;
  try {
    out = bridge(name, json);
  } catch (err) {
    return Promise.reject(err instanceof Error ? err : new Error(errorText(err)));
  }
  if (isPromise(out)) {
    return (out as Promise<string>).then((s) => JSON.parse(s) as T);
  }
  return Promise.resolve(JSON.parse(String(out)) as T);
}

// ==========================================
// definePlugin（正本 2.2 / 9.1 节）
// ==========================================
//
// definePlugin 不探测环境、不自起服务，只归一化插件定义（路由树、中间件、
// 生命周期钩子、反代表）并返回 CompiledPlugin。运行方式由外部运行器决定：
// 进程内 default 引擎（QuickJS）装载编译产物，调 init/start/stop/dispatch。
// SDK 顶层只导出 definePlugin 与保留字表（类型导出仅供编辑器，esbuild 构建
// 期擦除）。

/**
 * 定义插件并返回运行器消费的标准契约对象。字段见正本 2.2 节；entry 不声明
 * （宿主自动发现 index.{ts,js,cjs,mjs}），路由与反代清单在 setup 里用
 * app.router 写出。
 */
export function definePlugin(definition: PluginDefinition): CompiledPlugin {
  const rootRouter = createRouter('', []);
  const startHooks: Array<(lctx: LifecycleContext) => void | Promise<void>> = [];
  const stopHooks: Array<(lctx: LifecycleContext) => void | Promise<void>> = [];
  let errorHandler: ErrorHandler | null = null;
  let initialized = false;

  // 生命周期上下文单例：init 时挂载一次能力命名空间（merge 成员运行期挂载），
  // start/stop 共用。
  const lifecycleCtx = {} as LifecycleContext;

  /**
   * 错误链收口（正本 6.4 节）：errorHandler 返回响应值即生效；返回 undefined/null
   * 或再抛错 → 兜底 500 {message:'internal error'}。最后一次注册为准。
   */
  function runErrorHook(err: unknown, ctx: Context): ResponseValue | Promise<ResponseValue> {
    if (!errorHandler) return default500();
    try {
      const v = errorHandler(err, ctx);
      if (isPromise(v)) {
        return (v as Promise<ResponseValue | void>).then(
          (rv) => (isResponseObject(rv) ? rv : default500()),
          () => default500(),
        );
      }
      return isResponseObject(v) ? v : default500();
    } catch {
      return default500();
    }
  }

  const plugin: CompiledPlugin = {
    name: definition.name,
    version: definition.version || '0.0.0',
    __httpProxies: () => rootRouter.__proxyRoutes,

    init(ctx) {
      if (initialized) throw new Error('plugin.init 只能调用一次');
      initialized = true;
      // 能力成员由下方 mountCapabilities 挂载（merge 成员，字面量不含）。
      const app = {
        name: plugin.name,
        version: plugin.version,
        basePath: (ctx && ctx.basePath) || '',
        pluginDir: (ctx && ctx.pluginDir) || '',
        router: rootRouter,
        on(event: PluginEvent, handler: PluginEventHandler) {
          if (event === 'start') {
            startHooks.push(handler as (lctx: LifecycleContext) => void | Promise<void>);
          } else if (event === 'stop') {
            stopHooks.push(handler as (lctx: LifecycleContext) => void | Promise<void>);
          } else if (event === 'error') {
            // 最后一次注册为准（覆盖非叠加）。
            errorHandler = handler as unknown as ErrorHandler;
          } else {
            throw new Error('未知事件: ' + String(event) + '（只接受 start / stop / error）');
          }
        },
      } as unknown as PluginApp;
      // 挂载点 1/3：app（setup 前）；挂载点 2/3：生命周期单例。
      mountCapabilities(app, 'app.');
      mountCapabilities(lifecycleCtx, 'app.');
      return definition.setup ? definition.setup(app) : undefined;
    },

    start() {
      return runHooks(startHooks, lifecycleCtx);
    },

    stop() {
      // 逆序：后注册的清理先跑（LIFO）。
      return runHooks(stopHooks.slice().reverse(), lifecycleCtx);
    },

    dispatch(req) {
      if (!initialized) {
        return jsonResponse({ message: 'plugin not initialized' }, { status: 500 });
      }
      // 统一上下文贯穿整条链：中间件、handler、error 钩子共享同一个 ctx
      // 与请求级变量存储（正本 6.6 节）。
      const vars: Record<string, unknown> = {};
      const ctx = makeCtx(req, vars);
      // 挂载点 3/3：请求级 ctx（每请求挂一次；授权清单在装载期已固化）。
      mountCapabilities(ctx, 'ctx.');
      let result: ResponseValue | Promise<ResponseValue>;
      try {
        result = rootRouter.__dispatch(req, ctx);
      } catch (err) {
        return runErrorHook(err, ctx);
      }
      if (isPromise(result)) {
        return (result as Promise<ResponseValue>).then(
          (v) => v,
          (err) => runErrorHook(err, ctx),
        );
      }
      return result;
    },
  };

  // __manifest：宿主装载期经引擎求值提取（manifest.Eval 读取它生成 Manifest）。
  const manifestInfo: Record<string, unknown> = { name: definition.name };
  if (definition.version !== undefined) manifestInfo.version = definition.version;
  if (definition.permissions !== undefined) manifestInfo.permissions = definition.permissions;
  Object.defineProperty(plugin, '__manifest', { value: manifestInfo, enumerable: false });

  return plugin;
}

/** 串行执行钩子：前一个完成后才跑下一个；任一抛错即整体失败（start 语义）。 */
function runHooks(
  hooks: Array<(lctx: LifecycleContext) => void | Promise<void>>,
  lctx: LifecycleContext,
): void | Promise<void> {
  let chain: void | Promise<void> = undefined;
  for (let i = 0; i < hooks.length; i++) {
    const hook = hooks[i];
    if (chain !== undefined) {
      chain = (chain as Promise<void>).then(() => hook(lctx));
    } else {
      const r = hook(lctx);
      if (isPromise(r)) chain = r as Promise<void>;
    }
  }
  return chain;
}
