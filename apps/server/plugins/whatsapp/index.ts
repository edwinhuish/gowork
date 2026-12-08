// whatsapp 插件 · 骨架版（E3）
//
// 设计正本见 apps/server/docs/plugins.md（httpProxy 插件一节）。manifest 声明
// `httpProxy: "dynamic"`：本插件自起 HTTP 服务并在启动时限内经 SDK 的
// notifyHTTPProxy(url) 通知宿主；宿主把 /x/whatsapp/* 整段反代过来（已含宿主统一鉴权）。
//
// 对拍基准（/tmp/deploy-hoisted/src/routes/communication.ts，已登记的差异见
// AGENTS.md 插件一节）：
//   GET    /api/whatsapp/threads
//   GET    /api/whatsapp/customers/:customerId/messages
//   POST   /api/whatsapp/customers/:customerId/binding
//   POST   /api/whatsapp/customers/:customerId/messages
//   POST   /api/whatsapp/customers/:customerId/read
//   POST   /api/whatsapp/messages/:id/translate
//   DELETE /api/whatsapp/messages/:id
//   GET    /api/whatsapp/binding-modes
//   POST   /api/whatsapp/binding/web-scan/start
//   GET    /api/whatsapp/binding/web-scan/qr/:clientId        (SSE)
//   GET    /api/whatsapp/binding/web-scan/status/:clientId
//   POST   /api/whatsapp/binding/web-scan/disconnect
//   POST   /api/whatsapp/binding/twilio/start
//   POST   /api/whatsapp/followup-sync/preview
//   POST   /api/whatsapp/followup-sync
//   GET    /api/whatsapp/followup-transcript/:activityId
//   POST   /api/whatsapp/webhook/twilio
//
// 骨架欠账（真实协议未接入，见 AGENTS.md 插件一节）：
//   - web-scan 通道需要 whatsapp-web.js（ puppeteer/chrome 依赖）；
//   - twilio 通道需要 twilio SDK 与 webhook 签名校验；
//   - 存储（绑定 / 消息 / 翻译）需要本地持久化或经 bridge 调宿主动作；
//   - AI 翻译需要经 bridge 调用宿主 ai 能力（宿主动作注册表尚未开放）。
// 本骨架先把路由形状、健康检查与绑定模式（manual 恒可用）做出来，
// 其余端点返回 501 + {message, code}，让前端能按统一错误形状识别「未实现」。

'use strict';
const http = require('http');
import { notifyHTTPProxy } from '@edwinhuish/gowork-plugin-sdk';

const routes = [
  ['GET', /^\/api\/whatsapp\/health$/, () => ({ body: { status: 'ok', version: '0.1.0' } })],
  ['GET', /^\/api\/whatsapp\/binding-modes$/, () => ({
    body: {
      modes: {
        manual: { available: true, name: '人工同步', risk: '不调用外部接口' },
        webScan: { available: false, name: '测试扫码', risk: '仅限非生产测试' },
        twilioApi: { available: false, name: 'WhatsApp Business API', risk: '官方通道' }
      }
    }
  })],
  ['GET', /^\/api\/whatsapp\/threads$/, notImplemented],
  ['GET', /^\/api\/whatsapp\/customers\/[^/]+\/messages$/, notImplemented],
  ['POST', /^\/api\/whatsapp\/customers\/[^/]+\/binding$/, notImplemented],
  ['POST', /^\/api\/whatsapp\/customers\/[^/]+\/messages$/, notImplemented],
  ['POST', /^\/api\/whatsapp\/customers\/[^/]+\/read$/, notImplemented],
  ['POST', /^\/api\/whatsapp\/messages\/[^/]+\/translate$/, notImplemented],
  ['DELETE', /^\/api\/whatsapp\/messages\/[^/]+$/, notImplemented],
  ['POST', /^\/api\/whatsapp\/binding\/web-scan\/start$/, notImplemented],
  ['GET', /^\/api\/whatsapp\/binding\/web-scan\/qr\/[^/]+$/, notImplemented],
  ['GET', /^\/api\/whatsapp\/binding\/web-scan\/status\/[^/]+$/, notImplemented],
  ['POST', /^\/api\/whatsapp\/binding\/web-scan\/disconnect$/, notImplemented],
  ['POST', /^\/api\/whatsapp\/binding\/twilio\/start$/, notImplemented],
  ['POST', /^\/api\/whatsapp\/followup-sync\/preview$/, notImplemented],
  ['POST', /^\/api\/whatsapp\/followup-sync$/, notImplemented],
  ['GET', /^\/api\/whatsapp\/followup-transcript\/[^/]+$/, notImplemented],
  ['POST', /^\/api\/whatsapp\/webhook\/twilio$/, notImplemented]
];

function notImplemented() {
  return { status: 501, body: { message: '该端点尚未实现（协议通道未接入）', code: 'NOT_IMPLEMENTED' } };
}

// CORS：同源反代下用不上，但 webhook 可能跨源 POST；与宿主 CORS 中间件保持一致的宽松形状。
function applyCors(req, res) {
  res.setHeader('Access-Control-Allow-Origin', req.headers.origin || '*');
  res.setHeader('Access-Control-Allow-Methods', 'GET, POST, DELETE, OPTIONS');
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
      // 有 body 的请求先收完再裁决（webhook 签名校验依赖原文）；
      // GET/HEAD 无流式 body 直接裁决。注意 raw 用函数级声明：
      // handle 闭包引用它，声明顺序不能放在 handle 之后。
      let raw = '';
      const handle = () => {
        const out = handler({ path, body: raw });
        const status = out.status || 200;
        res.writeHead(status, { 'Content-Type': 'application/json' });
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
  res.end(JSON.stringify({ message: 'whatsapp 插件没有这个路径', code: 'NOT_FOUND' }));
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
