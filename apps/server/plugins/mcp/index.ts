// mcp 插件 · 骨架版（E4）
//
// 对拍基准（既有系统 /tmp/deploy-hoisted/src/integrations/，调研结论见 AGENTS.md
// 插件一节）：
//   - 既有系统的「MCP」不是 stdio 子进程，而是集成控制面（integration control plane）
//     里的 native_mcp 连接器类型：连接器 manifest 携带一个 HTTP endpoint（streamable
//     HTTP 型 MCP server，如 INTEGRATION_FAKE_MCP_URL 指向的测试端点）；工具经
//     discover（队列）→ 审核批准 → stableAlias 只读调用，全程走业务库与审批流，
//     不在请求进程里 spawn 子进程（源码里 stdio 只出现在 backup/ocr 等无关处）。
//   - 因此本插件形态选 nodejs runtime（builder 注入启动外壳，宿主整段转发
//     /x/mcp/*）：上游 MCP 端点由环境变量 GOWORK_MCP_UPSTREAM 指定（骨架期用
//     插件内置回声端点兜底），真实 MCP 协议库（JSON-RPC tools/list、tools/call、
//     SSE）未接入。
//
// 骨架已实现：
//   GET  /api/mcp/health    健康检查（含 upstream 配置来源）
//   GET  /api/mcp/catalog   连接器目录形状（对拍 integration catalog：code/name/type）
//   POST /api/mcp/rpc       JSON-RPC 形状校验：缺 jsonrpc/id/method → -32600；
//                           method=tools/list 回骨架工具表；其余 method → -32601
// 其余端点 501 + {message, code}，让前端按统一错误形状识别「未实现」。
//
// 骨架欠账（见 AGENTS.md 插件一节）：
//   - 真实 MCP 协议库未接入：tools/call 只回 501，没有 JSON-RPC 会话/SSE 流；
//   - 工具发现（discover 队列）、工具审核（approve/reject）与 stableAlias 只读调用
//     属集成控制面业务，需要宿主 bridge 动作注册表开放后经 ctx.call 调核心；
//   - OAuth 型连接器（fake-oauth-mcp）的授权闭环未做；
//   - 上游真连（GOWORK_MCP_UPSTREAM 反代透传）未做。

import { definePlugin } from '@edwinhuish/gowork-plugin-sdk';
import type { Response, Middleware, PluginApp, Context } from '@edwinhuish/gowork-plugin-sdk';

// nodejs 环境声明：插件源码是纯 TS（无 @types/node），只读 process.env。
declare const process: { env: Record<string, string | undefined> };

const UPSTREAM = typeof process !== 'undefined' ? String(process.env.GOWORK_MCP_UPSTREAM || '').trim() : '';

const catalog = [
  { code: 'fake-mcp', name: 'Fake MCP 测试连接', type: 'native_mcp', available: !UPSTREAM, source: 'builtin' },
  UPSTREAM ? { code: 'upstream', name: '上游 MCP 端点', type: 'native_mcp', available: true, source: 'env' } : null
].filter(Boolean);

const builtinTools = [
  {
    remoteName: 'catalog.echo',
    stableAlias: 'mcp.catalog.echo',
    displayName: '回声测试工具',
    description: '仅用于验证 RPC 形状与宿主链路，无外部副作用',
    riskLevel: 0
  }
];

// ---- 错误载荷（只构造数据；发出动作留在 handler：ctx.status(...).json(...)）----
function notImplemented(): Record<string, unknown> {
  return { message: '该端点尚未实现（真实 MCP 协议库未接入）', code: 'NOT_IMPLEMENTED' };
}

function fail404(): Record<string, unknown> {
  return { message: 'mcp 插件没有这个路径', code: 'NOT_FOUND' };
}

function rpcErrorBody(id: unknown, code: number, message: string) {
  return { jsonrpc: '2.0', id, error: { code, message } };
}

function rpc(ctx: Context): Response {
  const msg = ctx.req.json();
  if (!msg || typeof msg !== 'object' || Array.isArray(msg)
    || (msg as Record<string, unknown>).jsonrpc !== '2.0' || typeof (msg as Record<string, unknown>).method !== 'string' || (msg as Record<string, unknown>).id === undefined) {
    return ctx.json(rpcErrorBody(null, -32600, 'Invalid Request'));
  }
  const m = msg as Record<string, unknown>;
  if (m.method === 'tools/list') {
    return ctx.json({ jsonrpc: '2.0', id: m.id, result: { tools: builtinTools } });
  }
  return ctx.json(rpcErrorBody(m.id, -32601, 'Method not found（真实 MCP 协议库未接入）'));
}

/** 把 mcp 插件的全部路由、中间件与兜底注册到根路由器上（ctx 模型）。 */
function registerRoutes(app: PluginApp): void {
  const r = app.router;

  // OPTIONS 预检短路（204 + CORS 头，中间件前置截住，不落路由/兜底）。
  r.use((ctx, next) => {
    if (ctx.req.method === 'OPTIONS') {
      return ctx.status(204)
        .header('Access-Control-Allow-Origin', ctx.req.header('origin') || '*')
        .header('Access-Control-Allow-Methods', 'GET, POST, OPTIONS')
        .header('Access-Control-Allow-Headers', 'Content-Type')
        .empty(204);
    }
    return next();
  });

  // CORS 后置改写：next() 返回内层响应值，整体复制补头后 return 新对象。
  const corsMiddleware: Middleware = (ctx, next) => {
    const out = next();
    const cors = {
      'Access-Control-Allow-Origin': ctx.req.header('origin') || '*',
      'Access-Control-Allow-Methods': 'GET, POST, OPTIONS',
      'Access-Control-Allow-Headers': 'Content-Type',
    };
    const merge = (res: Response): Response => ({ ...res, headers: { ...(res.headers || {}), ...cors } });
    if (out instanceof Promise) return out.then((res) => merge(res));
    return merge(out);
  };
  r.use(corsMiddleware);

  r.get('/api/mcp/health', (ctx) => ctx.json({ status: 'ok', version: '0.1.0', upstream: UPSTREAM || 'builtin' }));
  r.get('/api/mcp/catalog', (ctx) => ctx.json({ connectors: catalog }));
  r.post('/api/mcp/rpc', rpc);
  // 骨架未覆盖的业务端点（连接生命周期、工具审核等）一律 501。
  r.post('/api/mcp/{rest}', (ctx) => ctx.status(501).json(notImplemented()));
  r.get('/api/mcp/{rest}', (ctx) => ctx.status(501).json(notImplemented()));

  // 未匹配兜底（保持原 404 形状）。
  r.fallback((ctx) => ctx.status(404).json(fail404()));
}

export default definePlugin({
  name: 'mcp',
  version: '0.1.0',
  runtime: 'nodejs',

  setup(app) {
    app.on('start', () => {
      app.logger.info('[mcp] plugin started (nodejs runtime, ctx model)');
    });
    app.on('stop', () => {
      // 无长驻资源需要清理
    });
    registerRoutes(app);
  },
});
