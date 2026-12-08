// mcp 插件 · 骨架版（E4）
//
// 对拍基准（既有系统 /tmp/deploy-hoisted/src/integrations/，调研结论见 AGENTS.md
// 插件一节）：
//   - 既有系统的「MCP」不是 stdio 子进程，而是集成控制面（integration control plane）
//     里的 native_mcp 连接器类型：连接器 manifest 携带一个 HTTP endpoint（streamable
//     HTTP 型 MCP server，如 INTEGRATION_FAKE_MCP_URL 指向的测试端点）；工具经
//     discover（队列）→ 审核批准 → stableAlias 只读调用，全程走业务库与审批流，
//     不在请求进程里 spawn 子进程（源码里 stdio 只出现在 backup/ocr 等无关处）。
//   - 因此本插件形态选 nodejs runtime + httpProxy: "dynamic"（独立 worker）：
//     插件进程自起 HTTP 服务，把 /x/mcp/* 整段接住；上游 MCP 端点由环境变量
//     GOWORK_MCP_UPSTREAM 指定（骨架期用插件内置回声端点兜底），真实 MCP 协议库
//     （JSON-RPC tools/list、tools/call、SSE）未接入。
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
//     属集成控制面业务，需要宿主 bridge 动作注册表开放后经 __plugin.action 调核心；
//   - OAuth 型连接器（fake-oauth-mcp）的授权闭环未做；
//   - 上游真连（GOWORK_MCP_UPSTREAM 反代透传）未做。

'use strict';
const http = require('http');
import { notifyHTTPProxy } from '@edwinhuish/gowork-plugin-sdk';

const UPSTREAM = String(process.env.GOWORK_MCP_UPSTREAM || '').trim();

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

const routes = [
  ['GET', /^\/api\/mcp\/health$/, () => ({
    body: { status: 'ok', version: '0.1.0', upstream: UPSTREAM || 'builtin' }
  })],
  ['GET', /^\/api\/mcp\/catalog$/, () => ({ body: { connectors: catalog } })],
  ['POST', /^\/api\/mcp\/rpc$/, rpc],
  // 骨架未覆盖的业务端点（连接生命周期、工具审核等）一律 501。
  ['POST', /^\/api\/mcp\//, notImplemented],
  ['GET', /^\/api\/mcp\//, notImplemented],
];

function rpc({ body }) {
  let msg;
  try {
    msg = JSON.parse(body || '');
  } catch {
    return rpcError(null, -32700, 'Parse error');
  }
  if (!msg || typeof msg !== 'object' || Array.isArray(msg)
    || msg.jsonrpc !== '2.0' || typeof msg.method !== 'string' || msg.id === undefined) {
    return rpcError(msg && msg.id !== undefined ? msg.id : null, -32600, 'Invalid Request');
  }
  if (msg.method === 'tools/list') {
    return { body: { jsonrpc: '2.0', id: msg.id, result: { tools: builtinTools } } };
  }
  return rpcError(msg.id, -32601, 'Method not found（真实 MCP 协议库未接入）');
}

function rpcError(id, code, message) {
  return { body: { jsonrpc: '2.0', id, error: { code, message } } };
}

function notImplemented() {
  return { status: 501, body: { message: '该端点尚未实现（真实 MCP 协议库未接入）', code: 'NOT_IMPLEMENTED' } };
}

function applyCors(req, res) {
  res.setHeader('Access-Control-Allow-Origin', req.headers.origin || '*');
  res.setHeader('Access-Control-Allow-Methods', 'GET, POST, OPTIONS');
  res.setHeader('Access-Control-Allow-Headers', 'Content-Type');
}

const server = http.createServer((req, res) => {
  applyCors(req, res);
  if (req.method === 'OPTIONS') {
    res.writeHead(204);
    res.end();
    return;
  }
  const path = req.url.split('?')[0];
  for (const [method, re, handler] of routes) {
    if (req.method === method && re.test(path)) {
      let raw = '';
      const handle = () => {
        const out = handler({ path, body: raw });
        res.writeHead(out.status || 200, { 'Content-Type': 'application/json' });
        res.end(JSON.stringify(out.body));
      };
      if (req.method === 'GET' || req.method === 'HEAD') {
        handle();
        return;
      }
      req.on('data', (c) => { raw += c; if (raw.length > 1 << 20) req.destroy(); });
      req.on('end', handle);
      req.on('error', handle);
      return;
    }
  }
  res.writeHead(404, { 'Content-Type': 'application/json' });
  res.end(JSON.stringify({ message: 'mcp 插件没有这个路径', code: 'NOT_FOUND' }));
});

const port = process.env.GOWORK_PLUGIN_PORT ? Number(process.env.GOWORK_PLUGIN_PORT) : 0;
server.listen(port, '127.0.0.1', () => {
  const addr = server.address();
  if (typeof notifyHTTPProxy !== 'function') {
    console.error('缺少 @edwinhuish/gowork-plugin-sdk 的 notifyHTTPProxy：本插件要由宿主启动');
    process.exit(87);
  }
  notifyHTTPProxy(`http://127.0.0.1:${addr.port}`);
});
