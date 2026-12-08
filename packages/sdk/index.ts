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
 * 创建插件侧 HTTP 路由器。路径参数语法与宿主 manifest 一致：{param}。
 * router.handle(req) 返回 HTTPResponse；未匹配返回 404，方法不符返回 405
 * （带 Allow 头）。
 */
export function createRouter() {
  const routes: { method: string; segments: string[]; handler: Handler }[] = [];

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
    router[m] = (path: string, handler: Handler) => add(m, path, handler);
  }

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

  function handle(req: HTTPRequest): HTTPResponse {
    const pathSegments = String(req.path || '')
      .split('/')
      .filter((s) => s !== '');
    let pathMatched: { method: string } | null = null;
    const allowed: string[] = [];
    for (const route of routes) {
      const params = match(route, pathSegments);
      if (params === null) continue;
      if (route.method === req.method) {
        return route.handler(req, params) as HTTPResponse;
      }
      pathMatched = pathMatched || route;
      allowed.push(route.method);
    }
    if (pathMatched) {
      const headers = { Allow: allowed.join(', ') };
      return jsonResponse({ message: 'method not allowed' }, {
        status: 405,
        headers,
      });
    }
    return jsonResponse({ message: 'not found' }, { status: 404 });
  }

  router.handle = handle;
  return router as {
    get(path: string, handler: Handler): void;
    post(path: string, handler: Handler): void;
    put(path: string, handler: Handler): void;
    patch(path: string, handler: Handler): void;
    delete(path: string, handler: Handler): void;
    handle(req: HTTPRequest): HTTPResponse;
  };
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
