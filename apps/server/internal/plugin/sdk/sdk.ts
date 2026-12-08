// @edwinhuish/gowork-plugin-sdk — 插件侧 SDK（monorepo 内置包，正本在 apps/sdk）。
//
// 零依赖、ES + TypeScript 单文件：实现与类型合一。两种消费方式都是宿主在
// 装载插件时预构建（bundle 进产物，写入 runtime/plugins/，goja / node 各执行
// 各的产物），插件作者无需 npm 安装：
//   - runtime: default（内嵌引擎 goja）：bundle 成 IIFE 执行；
//   - runtime: nodejs：bundle 成 CJS（platform=node）后由 node 执行。
//
// notifyHTTPProxy 仅 nodejs + httpProxy: "dynamic" 有意义：内嵌引擎里没有
// process，调用前请勿在 default 插件中触碰该导出。
//
// 请求形状见宿主 docs/plugins.md「HTTP 过桥协议」：
// HTTPRequest  = { method, path, query: Record<string, string[]>, headers: Record<string,string>, body: string(base64) }
// HTTPResponse = { status, headers?: Record<string,string>, body: string(base64) }

export interface HTTPRequest {
  /** /x/<plugin> 之后的路径段，如 "/customers/42" */
  path: string;
  method: string;
  /** 多值查询参数，与 r.URL.Query() 一致 */
  query: Record<string, string[]>;
  /** 小写键；宿主已剥除 Cookie */
  headers: Record<string, string>;
  /** 请求体 UTF-8 文本的 base64；空请求体为空串 */
  body: string;
}

export interface HTTPResponse {
  /** 200–599；越界由宿主折叠为 500 */
  status: number;
  /** 宿主覆盖 X-Request-ID；Set-Cookie 被丢弃；缺省 Content-Type 为 application/octet-stream */
  headers?: Record<string, string>;
  /** 响应体 UTF-8 文本的 base64；解码后不得超过宿主 payload 上限 */
  body: string;
}

export type Handler = (
  req: HTTPRequest,
  params: Record<string, string>,
) => HTTPResponse | Promise<HTTPResponse>;

const METHODS = ['get', 'post', 'put', 'patch', 'delete'] as const;

// UTF-8 <-> base64 不用 TextDecoder/TextEncoder（内嵌引擎 goja 没有这两个 Web
// API），走 encodeURIComponent 的经典等价实现。

/**
 * 把 HTTPRequest.body / HTTPResponse.body 的 base64（UTF-8 文本）解码回字符串。
 * 非 UTF-8 序列按 latin1 原样返回。
 */
export function decodeBase64(s: string | null | undefined): string {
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

function encodeBase64(s: unknown): string {
  const bin = encodeURIComponent(String(s)).replace(
    /%([0-9A-F]{2})/g,
    (_, hex: string) => String.fromCharCode(parseInt(hex, 16)),
  );
  return btoa(bin);
}

/**
 * 生成一个 JSON HTTP 响应。body 序列化为 JSON，Content-Type 默认
 * application/json; charset=utf-8，状态码默认 200。
 */
export function jsonResponse(
  data: unknown,
  init?: { status?: number; headers?: Record<string, string> },
): HTTPResponse {
  const headers: Record<string, string> = Object.assign({}, (init && init.headers) || {});
  if (!Object.keys(headers).some((h) => h.toLowerCase() === 'content-type')) {
    headers['Content-Type'] = 'application/json; charset=utf-8';
  }
  return {
    status: (init && init.status) || 200,
    headers,
    body: encodeBase64(JSON.stringify(data)),
  };
}

/**
 * 请求/响应中间件：包装每次路由分发。req 已解码，res 为最终响应。
 * 返回新 HTTPResponse（或 Promise）即替换响应；返回传入的 res 即透传。
 */
export type Middleware = (
  req: HTTPRequest,
  res: HTTPResponse,
) => HTTPResponse | Promise<HTTPResponse>;

/**
 * 二进制响应辅助：body 直接 base64 编码字节序列（不走 UTF-8 文本编码），
 * 适合图片/压缩包等非文本负载。Content-Type 默认 application/octet-stream。
 */
export function binaryResponse(
  bytes: Uint8Array,
  init?: { status?: number; headers?: Record<string, string> },
): HTTPResponse {
  const headers: Record<string, string> = Object.assign({}, (init && init.headers) || {});
  if (!Object.keys(headers).some((h) => h.toLowerCase() === 'content-type')) {
    headers['Content-Type'] = 'application/octet-stream';
  }
  let bin = '';
  for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i]);
  return { status: (init && init.status) || 200, headers, body: btoa(bin) };
}

/**
 * 重定向响应：默认 302，Location 由调用方放在 headers 里或用 location 参数。
 */
export function redirectResponse(
  location: string,
  status = 302,
): HTTPResponse {
  return jsonResponse({ message: 'redirecting', location }, {
    status,
    headers: { Location: location },
  });
}

/** 空响应体（如 204 预检）。 */
export function emptyResponse(status = 204): HTTPResponse {
  return { status, headers: {}, body: '' };
}

/**
 * 未匹配兜底 handler：路由器没有命中任何路径时调用（方法不符的 405 仍由
 * 路由器自己返回，不走兜底）。不注册时维持默认行为：404 {message:'not found'}。
 */
export type FallbackHandler = (req: HTTPRequest) => HTTPResponse | Promise<HTTPResponse>;

/** 默认 404/405 形状（对齐 docs/contracts/api.md 错误码约定）。 */
const DEFAULT_404 = (): HTTPResponse =>
  jsonResponse({ message: 'not found', code: 'NOT_FOUND' }, { status: 404 });
const DEFAULT_405 = (allowed: string[]): HTTPResponse =>
  jsonResponse({ message: 'method not allowed', code: 'METHOD_NOT_ALLOWED' }, {
    status: 405,
    headers: { Allow: allowed.join(', ') },
  });

/**
 * 创建插件侧 HTTP 路由器。路径参数语法与宿主 manifest 一致：{param}。
 * router.use(fn) 注册中间件（洋葱序，先注册的先包外层）；
 * router.fallback(fn) 注册未匹配兜底；
 * router.createRouter(prefix) 派生子路由器：继承当前中间件链，路由带前缀，
 * 未命中时逐级回落到父级路由器（父级无兜底则用父级的 fallback，再无则默认 404）。
 * router.handle(req) 返回 HTTPResponse；未匹配且无兜底返回 404，方法不符返回
 * 405（带 Allow 头）。
 */
export function createRouter(prefix = '', inherited?: RouterInternals) {
  const fullPrefix = '/' + String(prefix).split('/').filter((s) => s !== '').join('/');
  const fullPrefixSegs = fullPrefix === '/' ? [] : fullPrefix.slice(1).split('/');
  const routes: { method: string; segments: string[]; handler: Handler }[] = [];
  const middlewares: Middleware[] = inherited ? [...inherited.middlewares] : [];
  let fallback: FallbackHandler | null = null;
  const childRouters: RouterHandle[] = [];

  function add(method: string, path: string, handler: Handler): void {
    const segments = String(path)
      .split('/')
      .filter((s) => s !== '');
    if (segments.length === 0) {
      throw new Error(`createRouter: 路由路径 ${path} 不能为空`);
    }
    routes.push({ method: method.toUpperCase(), segments, handler });
  }

  const router: Record<string, unknown> = {};
  for (const m of METHODS) {
    router[m] = (path: string, handler: Handler) => {
      const p = fullPrefixSegs.length
        ? '/' + [...fullPrefixSegs, ...String(path).split('/').filter((s) => s !== '')].join('/')
        : path;
      add(m, p, handler);
    };
  }
  router.use = (fn: Middleware) => {
    middlewares.push(fn);
  };
  router.fallback = (fn: FallbackHandler) => {
    fallback = fn;
  };
  router.createRouter = (childPrefix: string): RouterHandle => {
    const child = createRouter(fullPrefixSegs.length ? fullPrefix + childPrefix : childPrefix, {
      middlewares: [...middlewares],
    }) as RouterHandle;
    childRouters.push(child);
    return child;
  };

  function match(route: { segments: string[] }, pathSegments: string[]): Record<string, string> | null {
    if (route.segments.length !== pathSegments.length) return null;
    const params: Record<string, string> = {};
    for (let i = 0; i < route.segments.length; i++) {
      const seg = route.segments[i];
      const m = /^\{([a-z][a-z0-9_]*)\}$/.exec(seg);
      if (m) {
        try {
          params[m[1]] = decodeURIComponent(pathSegments[i]);
        } catch {
          params[m[1]] = pathSegments[i];
        }
      } else if (seg !== pathSegments[i]) {
        return null;
      }
    }
    return params;
  }

  function handle(req: HTTPRequest): HTTPResponse | Promise<HTTPResponse> {
    // 去 query：路由匹配只看路径部分（与宿主剥前缀后的 path 形态一致）。
    const pathOnly = String(req.path || '').split('?')[0];
    const pathSegments = pathOnly
      .split('/')
      .filter((s) => s !== '');
    let pathMatched = false;
    const allowed: string[] = [];
    for (const route of routes) {
      const params = match(route, pathSegments);
      if (params === null) continue;
      if (route.method === req.method) {
        return dispatch(req, route.handler(req, params) as HTTPResponse);
      }
      pathMatched = true;
      if (!allowed.includes(route.method)) allowed.push(route.method);
    }
    if (pathMatched) {
      return dispatch(req, DEFAULT_405(allowed));
    }
    // 子路由器逐级尝试：剥掉本层前缀后交给子路由器（它们的路由带同样前缀，
    // 但中间件链是注册时的快照——本层 use 在 createRouter 之后追加的中间件
    // 不作用于既有子路由器，语义与 Express 一致）。子路由未命中（默认 404）
    // 则回落到本层的 fallback / 默认 404 收尾。
    if (childRouters.length) {
      const rest = pathSegments.slice(fullPrefixSegs.length);
      for (const child of childRouters) {
        const childRes = child.handle({ ...req, path: '/' + rest.join('/') });
        if (!isDefault404(childRes)) return childRes;
      }
    }
    if (fallback) return dispatch(req, fallback(req) as HTTPResponse);
    return dispatch(req, DEFAULT_404());
  }

  function isDefault404(res: HTTPResponse | Promise<HTTPResponse>): boolean {
    if (res === null || typeof res !== 'object' || typeof (res as Promise<HTTPResponse>).then === 'function') return false;
    try {
      const parsed = JSON.parse(decodeBase64((res as HTTPResponse).body)) as { code?: string };
      return (res as HTTPResponse).status === 404 && parsed.code === 'NOT_FOUND' && parsed.message === 'not found';
    } catch {
      return false;
    }
  }

  // 中间件洋葱序：先注册的在最外层。全同步链保持同步返回；
  // 任一中间件返回 Promise 时整体异步化（宿主 Drain 泵微任务，8.6）。
  function dispatch(req: HTTPRequest, res: HTTPResponse): HTTPResponse | Promise<HTTPResponse> {
    let result: HTTPResponse | Promise<HTTPResponse> = res;
    for (let i = middlewares.length - 1; i >= 0; i--) {
      const mw = middlewares[i];
      const prev = result;
      if (prev !== null && typeof prev === 'object' && typeof (prev as Promise<HTTPResponse>).then === 'function') {
        result = (prev as Promise<HTTPResponse>).then((r) => mw(req, r));
      } else {
        result = mw(req, prev);
        if (result === undefined) result = prev; // 中间件忘 return 时透传，不吞响应
      }
    }
    return result;
  }

  router.handle = handle;
  return router as RouterHandle;
}

/** createRouter 返回的路由器句柄（内部实现细节类型）。 */
interface RouterHandle {
  get(path: string, handler: Handler): void;
  post(path: string, handler: Handler): void;
  put(path: string, handler: Handler): void;
  patch(path: string, handler: Handler): void;
  delete(path: string, handler: Handler): void;
  use(fn: Middleware): void;
  fallback(fn: FallbackHandler): void;
  createRouter(prefix: string): RouterHandle;
  handle(req: HTTPRequest): HTTPResponse | Promise<HTTPResponse>;
}

/** createRouter 派生子路由器时传递的内部状态。 */
interface RouterInternals {
  middlewares: Middleware[];
}

/**
 * 【仅 runtime: nodejs】把插件自起 HTTP 服务的地址通知宿主（manifest 声明
 * httpProxy: "dynamic" 时必须调用一次）。只接受本机 http://127.0.0.1 或
 * http://localhost 地址；通知后地址固定，不支持退出 proxy 模式。
 * 通知行 "GOWORK_PLUGIN_ENDPOINT <url>" 写到 stdout，宿主从这里解析。
 */
export function notifyHTTPProxy(url: string): void {
  if (typeof url !== 'string' || !/^http:\/\/(127\.0\.0\.1|localhost)(:\d+)?(\/|$)/.test(url)) {
    throw new Error('notifyHTTPProxy 只接受本机 http://127.0.0.1 或 http://localhost 地址');
  }
  process.stdout.write('GOWORK_PLUGIN_ENDPOINT ' + url + '\n');
}

/**
 * 【仅 runtime: nodejs】通用 nodejs 运行外壳：把 CompiledPlugin（definePlugin
 * 的 default 导出）跑成本机 HTTP 服务——宿主反代请求进来，转成 HTTPRequest 交
 * plugin.dispatch，HTTPResponse 写回响应流。装载协议与 default 形态完全一致
 * （init/start/stop/dispatch），差别只在请求传输层。
 *
 * 流程：init(ctx) + start() → 监听 127.0.0.1（GOWORK_PLUGIN_PORT 指定端口或 0
 * 随机）→ notifyHTTPProxy 通知宿主 → SIGTERM/SIGINT 触发 stop() 后退出。
 * 请求体上限 1MB（与迁移前 documents 一致），超限 413。
 */
export function startNodeServer(plugin: CompiledPlugin): void {
  // Node 内置 http 模块的最小形状（SDK 同时被 default 形态加载为纯类型引用，
  // 这里 require 只在 nodejs 外壳运行时执行）。
  const http = require('http');
  const port = process.env.GOWORK_PLUGIN_PORT ? Number(process.env.GOWORK_PLUGIN_PORT) : 0;
  let stopped = false;

  const server = http.createServer((nodeReq: any, nodeRes: any) => {
    const headers: Record<string, string> = {};
    for (const [k, v] of Object.entries(nodeReq.headers || {})) {
      headers[k] = Array.isArray(v) ? v.join(', ') : String(v ?? '');
    }
    let raw = '';
    nodeReq.on('data', (c: any) => { raw += String(c); if (raw.length > (1 << 20)) nodeReq.destroy(); });
    nodeReq.on('end', () => {
      const req: HTTPRequest = {
        method: (nodeReq.method || 'GET') as HTTPRequest['method'],
        path: nodeReq.url || '/',
        params: {},
        query: {},
        headers,
        body: Buffer.from(raw, 'utf8').toString('base64'),
      };
      let out: HTTPResponse | Promise<HTTPResponse>;
      try {
        out = plugin.dispatch(req);
      } catch (err) {
        nodeRes.writeHead(500, { 'Content-Type': 'application/json' });
        nodeRes.end(JSON.stringify({ message: String((err as Error)?.message || err), code: 'PLUGIN_ERROR' }));
        return;
      }
      const write = (r: HTTPResponse) => {
        if (stopped) return;
        const h: Record<string, string> = { ...(r.headers || {}) };
        if (!Object.keys(h).some((k) => k.toLowerCase() === 'content-type')) {
          h['Content-Type'] = 'application/json';
        }
        nodeRes.writeHead(r.status || 200, h);
        nodeRes.end(r.body ? Buffer.from(r.body, 'base64') : undefined);
      };
      if (out && typeof (out as Promise<HTTPResponse>).then === 'function') {
        (out as Promise<HTTPResponse>).then(write).catch((err) => {
          nodeRes.writeHead(500, { 'Content-Type': 'application/json' });
          nodeRes.end(JSON.stringify({ message: String((err as Error)?.message || err), code: 'PLUGIN_ERROR' }));
        });
      } else {
        write(out as HTTPResponse);
      }
    });
    nodeReq.on('error', () => { /* 客户端断开，无需处理 */ });
  });

  const shutdown = () => {
    stopped = true;
    try { server.close(); } catch { /* 已关闭 */ }
    const s = plugin.stop();
    const exit = () => process.exit(0);
    if (s && typeof (s as Promise<void>).then === 'function') (s as Promise<void>).then(exit, exit);
    else exit();
  };
  process.on('SIGTERM', shutdown);
  process.on('SIGINT', shutdown);

  const ready = () => {
    const init = plugin.init({
      basePath: '',
      pluginDir: process.env.GOWORK_PLUGIN_DIR || process.cwd(),
      logger: {
        info: (m) => console.log(JSON.stringify({ level: 'info', msg: m })),
        warn: (m) => console.log(JSON.stringify({ level: 'warn', msg: m })),
        error: (m) => console.log(JSON.stringify({ level: 'error', msg: m })),
        debug: (m) => console.log(JSON.stringify({ level: 'debug', msg: m })),
      },
    });
    const boot = () => {
      server.listen(port, '127.0.0.1', () => {
        const addr = server.address() as { port: number };
        notifyHTTPProxy(`http://127.0.0.1:${addr.port}`);
      });
    };
    if (init && typeof (init as Promise<void>).then === 'function') {
      (init as Promise<void>).then(() => plugin.start()).then(boot, (err) => {
        console.error(JSON.stringify({ level: 'error', msg: 'plugin boot failed: ' + String(err) }));
        process.exit(1);
      });
    } else {
      const s = plugin.start();
      if (s && typeof (s as Promise<void>).then === 'function') (s as Promise<void>).then(boot, boot);
      else boot();
    }
  };
  ready();
}

// ==========================================
// definePlugin · 声明式插件工厂（纯数据，零副作用）
// ==========================================
//
// definePlugin 不探测环境、不自起服务，只归一化插件定义（路由树、拦截器、
// 生命周期钩子）并返回 CompiledPlugin。运行方式由外部运行器决定：
//  - default（Goja）：宿主装载编译产物，调 init/start/stop/dispatch；
//  - nodejs（Node 子进程）：通用 worker 外壳 import 产物，同样四方法对接。
// 中间件签名与 createRouter 一致：(req, res, next)；响应方法须 return。

/** 宿主注入给 init 的运行上下文。 */
export interface PluginContextInfo {
  /** 插件挂载前缀（如 /x/ai），仅供展示/跳转；路由路径不含它（宿主已剥前缀）。 */
  readonly basePath: string;
  /** 插件目录绝对路径（nodejs 形态 = 工作目录）。 */
  readonly pluginDir: string;
  readonly logger: PluginLogger;
}

export interface PluginLogger {
  info(msg: string, meta?: Record<string, unknown>): void;
  warn(msg: string, meta?: Record<string, unknown>): void;
  error(msg: string, meta?: Record<string, unknown>): void;
  debug(msg: string, meta?: Record<string, unknown>): void;
}

/** 插件在 setup 里可用的应用接口。 */
export interface PluginApp {
  readonly name: string;
  readonly version: string;
  readonly basePath: string;
  readonly pluginDir: string;
  readonly logger: PluginLogger;
  /** 派生带前缀的子路由器（继承当前中间件链）。 */
  createRouter(prefix?: string): PluginRouter;
  /** 注册全局中间件（洋葱序；对之后派生的子路由器同样生效）。 */
  use(fn: Middleware): void;
  onStart(hook: () => void | Promise<void>): void;
  onStop(hook: () => void | Promise<void>): void;
  /** 未匹配兜底（405 不走兜底）。 */
  onFallback(fn: FallbackHandler): void;
}

export interface PluginRouter {
  get(path: string, handler: Handler): void;
  post(path: string, handler: Handler): void;
  put(path: string, handler: Handler): void;
  patch(path: string, handler: Handler): void;
  delete(path: string, handler: Handler): void;
  use(fn: Middleware): void;
  fallback(fn: FallbackHandler): void;
  createRouter(prefix: string): PluginRouter;
}

export interface PluginDefinition {
  name: string;
  version?: string;
  setup(app: PluginApp): void | Promise<void>;
}

/** 运行器消费的标准契约对象（default 导出）。 */
export interface CompiledPlugin {
  readonly name: string;
  readonly version: string;
  /** 绑定运行上下文并执行 setup。每个 CompiledPlugin 实例只允许 init 一次。 */
  init(ctx: PluginContextInfo): void | Promise<void>;
  start(): void | Promise<void>;
  /** 逆序执行 onStop 钩子。 */
  stop(): void | Promise<void>;
  /** 请求分发入口；未 init 即调用返回 500。 */
  dispatch(req: HTTPRequest): HTTPResponse | Promise<HTTPResponse>;
}

/** definePlugin 的参数：插件定义对象。 */
export function definePlugin(definition: PluginDefinition): CompiledPlugin {
  const rootRouter = createRouter() as RouterHandle;
  const startHooks: Array<() => void | Promise<void>> = [];
  const stopHooks: Array<() => void | Promise<void>> = [];
  let initialized = false;

  const plugin: CompiledPlugin = {
    name: definition.name,
    version: definition.version || '0.0.0',

    init(ctx) {
      if (initialized) throw new Error('plugin.init 只能调用一次');
      initialized = true;
      const noopLogger: PluginLogger = {
        info: () => {},
        warn: () => {},
        error: () => {},
        debug: () => {},
      };
      const app: PluginApp = {
        name: plugin.name,
        version: plugin.version,
        basePath: ctx?.basePath || '',
        pluginDir: ctx?.pluginDir || '.',
        logger: ctx?.logger || noopLogger,
        createRouter: (prefix = '') => rootRouter.createRouter(prefix) as unknown as PluginRouter,
        use: (fn) => rootRouter.use(fn),
        onStart: (hook) => startHooks.push(hook),
        onStop: (hook) => stopHooks.push(hook),
        onFallback: (fn) => rootRouter.fallback(fn),
      };
      return definition.setup(app);
    },

    start() {
      return runHooks(startHooks);
    },

    stop() {
      return runHooks([...stopHooks].reverse());
    },

    dispatch(req) {
      if (!initialized) {
        return jsonResponse({ message: 'plugin not initialized', code: 'PLUGIN_NOT_INITIALIZED' }, { status: 500 });
      }
      return rootRouter.handle(req);
    },
  };
  return plugin;
}

function runHooks(hooks: Array<() => void | Promise<void>>): void | Promise<void> {
  let chain: void | Promise<void> = undefined;
  for (const hook of hooks) {
    if (chain && typeof (chain as Promise<void>).then === 'function') {
      chain = (chain as Promise<void>).then(() => hook());
    } else {
      chain = hook();
    }
  }
  return chain;
}
