// mcp 插件 · 骨架版（E4）
//
// 对拍基准（既有系统 /tmp/deploy-hoisted/src/integrations/，调研结论见 AGENTS.md
// 插件一节）：
//   - 既有系统的「MCP」不是 stdio 子进程，而是集成控制面（integration control plane）
//     里的 native_mcp 连接器类型：连接器 manifest 携带一个 HTTP endpoint（streamable
//     HTTP 型 MCP server，如 INTEGRATION_FAKE_MCP_URL 指向的测试端点）；工具经
//     discover（队列）→ 审核批准 → stableAlias 只读调用，全程走业务库与审批流，
//     不在请求进程里 spawn 子进程（源码里 stdio 只出现在 backup/ocr 等无关处）。
//   - 因此本插件形态选 default runtime（宿主内嵌 goja 引擎，ctx 统一上下文模型）：
//     既有系统的 MCP 是「streamable HTTP 型端点 + 队列/审批业务」，无 stdio spawn；
//     骨架期全部是纯 JSON 形状校验，goja 沙箱完全够用。真实 MCP 协议库（JSON-RPC
//     tools/list、tools/call、SSE）未接入；接入后若上游需要反代，用
//     app.router.httpProxy(route, upstreamUrl) 声明路由级反代（default 插件合法出口），
//     上游地址届时应由宿主配置透传，不走插件进程 env。
//
// 骨架已实现：
//   GET  /api/mcp/health    健康检查（含 upstream 配置来源）
//   GET  /api/mcp/catalog   连接器目录形状（对拍 integration catalog：code/name/type）
//   POST /api/mcp/rpc       JSON-RPC 形状校验：缺 jsonrpc/id/method → -32600；
//                           tools/list 回骨架工具表；tools/call 支持内置回声工具
//                           （unknown 参数/缺 name → -32602「工具未批准」，对拍原始
//                           INTEGRATION_TOOL_NOT_APPROVED 语义）；其余 → -32601
// 其余端点 501 + {message, code}，让前端按统一错误形状识别「未实现」。
//
// 骨架欠账（见 AGENTS.md 插件一节）：
//   - 真实 MCP 协议库未接入：tools/call 仅支持内置回声工具，没有 JSON-RPC 会话/SSE 流；
//   - 工具发现（discover 队列）、工具审核（approve/reject）与 stableAlias 只读调用
//     属集成控制面业务，需要宿主 bridge 动作注册表开放后经 ctx.call 调核心；
//   - OAuth 型连接器（fake-oauth-mcp）的授权闭环未做；
//   - 上游真连未做：接入后用 app.router.httpProxy 声明路由级反代，上游地址由宿主
//     配置透传（default 插件不读进程 env）。

import { definePlugin } from '@edwinhuish/gowork-plugin-sdk';
import type { Response, Middleware, PluginApp, Context } from '@edwinhuish/gowork-plugin-sdk';

const catalog = [
  { code: 'fake-mcp', name: 'Fake MCP 测试连接', type: 'native_mcp', available: true, source: 'builtin' }
];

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
  if (m.method === 'tools/call') {
    // 对拍原始语义：调用的工具必须先出现在发现快照里（stableAlias/remoteName），
    // 否则报「工具未批准」（原始 INTEGRATION_TOOL_NOT_APPROVED）；参数必须是对象。
    const params = (m.params && typeof m.params === 'object' && !Array.isArray(m.params))
      ? (m.params as Record<string, unknown>) : null;
    const name = params ? String(params.name || '') : '';
    const tool = builtinTools.find((t) => t.remoteName === name || t.stableAlias === name);
    if (!tool) {
      return ctx.json(rpcErrorBody(m.id, -32602, `工具未批准或不存在: ${name || '(缺 name)'}`));
    }
    const args = (params!.arguments && typeof params!.arguments === 'object' && !Array.isArray(params!.arguments))
      ? (params!.arguments as Record<string, unknown>) : {};
    if (tool.remoteName === 'catalog.echo') {
      // 回声工具：只回传收到的参数，验证 RPC 形状与宿主链路，无外部副作用。
      return ctx.json({
        jsonrpc: '2.0',
        id: m.id,
        result: {
          content: [{ type: 'text', text: JSON.stringify(args) }],
          isError: false
        }
      });
    }
    return ctx.json(rpcErrorBody(m.id, -32601, 'Method not found（真实 MCP 协议库未接入）'));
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

  r.get('/api/mcp/health', (ctx) => ctx.json({ status: 'ok', version: '0.1.0', upstream: 'builtin' }));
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

  setup(app) {
    app.on('start', () => {
      app.logger.info('[mcp] plugin started (default runtime, ctx model)');
    });
    app.on('stop', () => {
      // 无长驻资源需要清理
    });
    registerRoutes(app);
  },
});
