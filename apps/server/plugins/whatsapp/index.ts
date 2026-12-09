// whatsapp 插件 · 骨架版（E3）
//
// 形态：nodejs runtime（builder 注入启动外壳，宿主把 /x/whatsapp/* 整段转发，
// 已含宿主统一鉴权）。设计正本见 apps/server/docs/plugins.md 与 plugin-dev.md。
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
//   - AI 翻译需要经 ctx.call 调用宿主 ai 能力（宿主动作注册表尚未开放）。
// 本骨架先把路由形状、健康检查与绑定模式（manual 恒可用）做出来，
// 其余端点返回 501 + {message, code}，让前端能按统一错误形状识别「未实现」。

import { definePlugin } from '@edwinhuish/gowork-plugin-sdk';
import type { Response, Middleware, PluginApp } from '@edwinhuish/gowork-plugin-sdk';

// 错误载荷只构造数据；发出动作留在 handler：ctx.status(...).json(...)。
function notImplemented(): Record<string, unknown> {
  return { message: '该端点尚未实现（协议通道未接入）', code: 'NOT_IMPLEMENTED' };
}

function fail404(): Record<string, unknown> {
  return { message: 'whatsapp 插件没有这个路径', code: 'NOT_FOUND' };
}

/** 把 whatsapp 插件的全部路由、中间件与兜底注册到根路由器上（ctx 模型）。 */
function registerRoutes(app: PluginApp): void {
  const r = app.router;

  // OPTIONS 预检短路（204 + CORS 头；webhook 可能跨源 POST，宽松形状与宿主一致）。
  r.use((ctx, next) => {
    if (ctx.req.method === 'OPTIONS') {
      return ctx.status(204)
        .header('Access-Control-Allow-Origin', ctx.req.header('origin') || '*')
        .header('Access-Control-Allow-Methods', 'GET, POST, DELETE, OPTIONS')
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
      'Access-Control-Allow-Methods': 'GET, POST, DELETE, OPTIONS',
      'Access-Control-Allow-Headers': 'Content-Type',
    };
    const merge = (res: Response): Response => ({ ...res, headers: { ...(res.headers || {}), ...cors } });
    if (out instanceof Promise) return out.then((res) => merge(res));
    return merge(out);
  };
  r.use(corsMiddleware);

  r.get('/api/whatsapp/health', (ctx) => ctx.json({ status: 'ok', version: '0.1.0' }));
  r.get('/api/whatsapp/binding-modes', (ctx) => ctx.json({
    modes: {
      manual: { available: true, name: '人工同步', risk: '不调用外部接口' },
      webScan: { available: false, name: '测试扫码', risk: '仅限非生产测试' },
      twilioApi: { available: false, name: 'WhatsApp Business API', risk: '官方通道' }
    }
  }));
  r.get('/api/whatsapp/threads', (ctx) => ctx.status(501).json(notImplemented()));
  r.get('/api/whatsapp/customers/{customerId}/messages', (ctx) => ctx.status(501).json(notImplemented()));
  r.post('/api/whatsapp/customers/{customerId}/binding', (ctx) => ctx.status(501).json(notImplemented()));
  r.post('/api/whatsapp/customers/{customerId}/messages', (ctx) => ctx.status(501).json(notImplemented()));
  r.post('/api/whatsapp/customers/{customerId}/read', (ctx) => ctx.status(501).json(notImplemented()));
  r.post('/api/whatsapp/messages/{id}/translate', (ctx) => ctx.status(501).json(notImplemented()));
  r.delete('/api/whatsapp/messages/{id}', (ctx) => ctx.status(501).json(notImplemented()));
  r.post('/api/whatsapp/binding/web-scan/start', (ctx) => ctx.status(501).json(notImplemented()));
  r.get('/api/whatsapp/binding/web-scan/qr/{clientId}', (ctx) => ctx.status(501).json(notImplemented()));
  r.get('/api/whatsapp/binding/web-scan/status/{clientId}', (ctx) => ctx.status(501).json(notImplemented()));
  r.post('/api/whatsapp/binding/web-scan/disconnect', (ctx) => ctx.status(501).json(notImplemented()));
  r.post('/api/whatsapp/binding/twilio/start', (ctx) => ctx.status(501).json(notImplemented()));
  r.post('/api/whatsapp/followup-sync/preview', (ctx) => ctx.status(501).json(notImplemented()));
  r.post('/api/whatsapp/followup-sync', (ctx) => ctx.status(501).json(notImplemented()));
  r.get('/api/whatsapp/followup-transcript/{activityId}', (ctx) => ctx.status(501).json(notImplemented()));
  r.post('/api/whatsapp/webhook/twilio', (ctx) => ctx.status(501).json(notImplemented()));

  // 未匹配兜底（保持原 404 形状）。
  r.fallback((ctx) => ctx.status(404).json(fail404()));
}

export default definePlugin({
  name: 'whatsapp',
  version: '0.1.0',
  runtime: 'nodejs',

  setup(app) {
    app.on('start', () => {
      app.logger.info('[whatsapp] plugin started (nodejs runtime, ctx model)');
    });
    app.on('stop', () => {
      // 无长驻资源需要清理
    });
    registerRoutes(app);
  },
});
