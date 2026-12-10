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
// 存储欠账（AGENTS.md 插件一节）已闭环的部分：
//   - 绑定 / 消息 / 翻译的存储：写穿缓存——进程内 Map 即写即读，同时整表 JSON
//     经 ctx.call('kv.set') 落宿主 app_settings（重启不丢），启动期 kv.get 回填；
//     经 ctx.call('crm.customer.*') 锚定宿主客户（动作见 bootstrap registerPluginActions）；
//   - 翻译：无 AI 通道（宿主 ai 能力未开放动作），contentTranslated 恒空串，
//     与原始实现「无可用模型返回空不阻断录入」的口径一致；
// 仍欠账（保持 501）：
//   - web-scan 通道需要 whatsapp-web.js（puppeteer/chrome 依赖）；
//   - twilio 通道需要 twilio SDK 与 webhook 签名校验；
//   - followup-sync / transcript 需要宿主线索创建动作（未开放）。
// 本骨架先把路由形状、健康检查与绑定模式（manual 恒可用）做出来，
// 其余端点返回 501 + {message, code}，让前端能按统一错误形状识别「未实现」。

import { definePlugin } from '@edwinhuish/gowork-plugin-sdk';
import type { Context, Response, Middleware, PluginApp } from '@edwinhuish/gowork-plugin-sdk';

// ---------------------------------------------------------------------------
// 写穿存储（对拍 store.whatsappBindings / whatsappMessages 的形状）：
// 进程内 Map 即写即读（nodejs 长驻子进程，模块级 Map 存活整个进程生命周期）；
// 每次写操作后整表 JSON 经 kv.set 落宿主 app_settings（64KB 上限，尽力落库，
// 失败仅记日志——缓存值进程内仍生效）；启动期 kv.get 回填缓存。
// 消息量可能超 64KB：只持久化最近 200 条（最旧的自然被挤出，与轻量会话口径一致）。
// ---------------------------------------------------------------------------
interface WhatsAppBinding {
  id: string;
  customerId: string;
  phoneNumber: string;
  waProfileName: string;
  lastMessageAt: string;
  unreadCount: number;
  createdAt: string;
  bindingMode: 'manual' | 'web-scan' | 'twilio-api';
  twilioPhoneNumber?: string;
  connectionStatus: string;
  lastConnectedAt?: string;
}

interface WhatsAppMessage {
  id: string;
  customerId: string;
  direction: 'inbound' | 'outbound';
  content: string;
  contentTranslated: string;
  mediaUrl: string;
  status: string;
  waMessageId: string;
  createdAt: string;
}

const bindings = new Map<string, WhatsAppBinding>();
const messages = new Map<string, WhatsAppMessage>();

// ---- kv 持久化（宿主动作，见 plugin-dev.md 第 5 节动作表）-------------------
const KV_KEY = 'whatsapp_store';
const MAX_PERSISTED_MESSAGES = 200;
let kvAvailable = false; // start 钩子回填成功才置 true（动作通道可能未起）

type StoreLogger = { warn(msg: string, ...meta: unknown[]): void };
let storeLogger: StoreLogger | null = null;

function serializeStore(): string {
  // 绑定全量；消息只留最近 200 条（Map 按插入序，最旧在前面）。
  const msgIds = [...messages.keys()].slice(-MAX_PERSISTED_MESSAGES);
  const msgList = msgIds.map((id) => messages.get(id));
  return JSON.stringify({
    bindings: [...bindings.values()],
    messages: msgList,
  });
}

/** 写穿：缓存已改，异步落库（尽力而为）。 */
function persistStore(): void {
  if (!kvAvailable) return;
  const payload = serializeStore();
  appRef.call('kv.set', { key: KV_KEY, value: payload }).catch((err: unknown) => {
    if (storeLogger) storeLogger.warn('whatsapp 存储落库失败（进程内缓存仍生效）', String(err));
  });
}

/** 启动期回填：kv 有落库值则重建缓存（尽力而为）。 */
async function hydrateStore(lctx: { call<T = Record<string, unknown>>(action: string, payload?: Record<string, unknown>): Promise<T> }): Promise<void> {
  try {
    const { value } = await lctx.call<{ value: string }>('kv.get', { key: KV_KEY });
    const stored = JSON.parse(value) as { bindings?: WhatsAppBinding[]; messages?: WhatsAppMessage[] };
    bindings.clear();
    messages.clear();
    for (const b of stored.bindings || []) bindings.set(b.customerId, b);
    for (const m of stored.messages || []) messages.set(m.id, m);
    kvAvailable = true;
  } catch (err) {
    // 404（首次部署无落库值）也算 kv 可用——后续 kv.set 应照常写穿；
    // 其它错误（桥未注入 / 宿主不可达）才保持 kvAvailable=false。
    if (err instanceof Error && /\b404\b|NOT_FOUND/i.test(err.message)) kvAvailable = true;
    else if (storeLogger) storeLogger.warn('whatsapp 存储回填失败（kv 可能不可用）', String(err));
  }
}

// 错误载荷只构造数据；发出动作留在 handler：ctx.status(...).json(...)。
function notImplemented(): Record<string, unknown> {
  return { message: '该端点尚未实现（协议通道未接入）', code: 'NOT_IMPLEMENTED' };
}

function fail404(): Record<string, unknown> {
  return { message: 'whatsapp 插件没有这个路径', code: 'NOT_FOUND' };
}

// 宿主锚定客户（bridge 动作 crm.customer.get；原始口径：非公池且 owner 是本人）。
// 动作 404（客户不存在 / 无权 / 非本人）统一按原始文案映射。
async function findCustomer(ctx: Context, customerId: string): Promise<Record<string, unknown> | null> {
  try {
    return await ctx.call('crm.customer.get', { id: customerId });
  } catch {
    return null;
  }
}

// 原始 canManageWhatsAppBinding：owner 本人（插件经 bridge 拿到的客户带 ownerId）。
function canManage(customer: Record<string, unknown> | null, userId: string): boolean {
  return Boolean(customer) && customer!.ownerId === userId;
}

function publicBinding(binding: WhatsAppBinding | undefined): Record<string, unknown> | null {
  if (!binding) return null;
  return {
    id: binding.id,
    customerId: binding.customerId,
    phoneNumber: binding.phoneNumber,
    waProfileName: binding.waProfileName,
    lastMessageAt: binding.lastMessageAt,
    unreadCount: binding.unreadCount,
    createdAt: binding.createdAt,
    bindingMode: binding.bindingMode,
    twilioPhoneNumber: binding.twilioPhoneNumber || '',
    connectionStatus: binding.connectionStatus,
    lastConnectedAt: binding.lastConnectedAt || '',
  };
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

  // 会话列表：本人（mine 口径等价——bridge 客户动作已按宿主可见性过滤）名下
  // 有绑定或有消息的客户聚合成 thread，按最近消息倒序（对拍原始实现）。
  r.get('/api/whatsapp/threads', async (ctx) => {
    const userId = String(ctx.req.header('x-user-id') || '');
    const { customers } = await ctx.call<{ customers: Array<Record<string, unknown>> }>(
      'crm.customer.list', { scope: 'mine' });
    const threads = customers
      .map((customer) => {
        const binding = bindings.get(String(customer.id));
        const msgs = [...messages.values()]
          .filter((m) => m.customerId === customer.id)
          .sort((a, b) => (a.createdAt < b.createdAt ? -1 : 1));
        const last = msgs[msgs.length - 1];
        if (!binding && msgs.length === 0) return null;
        return {
          customerId: customer.id,
          company: customer.company,
          country: customer.country,
          contact: customer.contact,
          phoneNumber: binding ? binding.phoneNumber : '',
          waProfileName: binding ? binding.waProfileName : '',
          unreadCount: binding ? binding.unreadCount : 0,
          lastMessage: last ? last.content : '',
          lastMessageAt: last ? last.createdAt : binding ? binding.lastMessageAt : '',
          messageCount: msgs.length,
          bindingMode: binding ? binding.bindingMode : 'manual',
          connectionStatus: binding ? binding.connectionStatus : 'disconnected',
          canManage: canManage(customer, userId),
        };
      })
      .filter(Boolean)
      .sort((a, b) => (String(b.lastMessageAt) < String(a.lastMessageAt) ? -1 : 1));
    return ctx.json({ threads });
  });

  // 某客户的对话记录 + 绑定信息。
  r.get('/api/whatsapp/customers/{customerId}/messages', async (ctx) => {
    const customerId = ctx.req.param('customerId') || '';
    const customer = await findCustomer(ctx, customerId);
    if (!customer) return ctx.status(404).json({ message: '客户不存在或无权访问' });
    const msgs = [...messages.values()]
      .filter((m) => m.customerId === customerId)
      .sort((a, b) => (a.createdAt < b.createdAt ? -1 : 1));
    return ctx.json({
      binding: publicBinding(bindings.get(customerId)),
      messages: msgs,
      canManage: canManage(customer, String(ctx.req.header('x-user-id') || '')),
      customer: {
        id: customer.id,
        company: customer.company,
        country: customer.country,
        contact: customer.contact,
      },
    });
  });

  // 绑定 / 更新 WhatsApp 手机号（manual 模式；E.164 校验对拍原始 zod schema）。
  r.post('/api/whatsapp/customers/{customerId}/binding', async (ctx) => {
    const customerId = ctx.req.param('customerId') || '';
    const customer = await findCustomer(ctx, customerId);
    if (!customer) return ctx.status(404).json({ message: '客户不存在或无权访问' });
    const userId = String(ctx.req.header('x-user-id') || '');
    if (!canManage(customer, userId)) {
      return ctx.status(403).json({ message: '只有客户负责人可以修改 WhatsApp 绑定' });
    }
    const body = (ctx.req.json() || {}) as Record<string, unknown>;
    const phoneNumber = String(body.phoneNumber || '').trim();
    if (!/^\+[1-9]\d{6,14}$/.test(phoneNumber)) {
      return ctx.status(400).json({ message: '请输入包含国家码的 E.164 号码', code: 'BAD_REQUEST' });
    }
    const now = new Date().toISOString();
    let binding = bindings.get(customerId);
    if (binding) {
      binding.phoneNumber = phoneNumber;
      binding.waProfileName = String(body.waProfileName || '') || binding.waProfileName;
      binding.bindingMode = 'manual';
      binding.connectionStatus = 'disconnected';
    } else {
      binding = {
        id: 'wab_' + Date.now(),
        customerId,
        phoneNumber,
        waProfileName: String(body.waProfileName || ''),
        lastMessageAt: '',
        unreadCount: 0,
        createdAt: now,
        bindingMode: 'manual',
        connectionStatus: 'disconnected',
      };
      bindings.set(customerId, binding);
    }
    persistStore();
    return ctx.json({ binding: publicBinding(binding) });
  });

  // 手动录入一条对话（收/发）；manual 模式 outbound 视为已记录。
  r.post('/api/whatsapp/customers/{customerId}/messages', async (ctx) => {
    const customerId = ctx.req.param('customerId') || '';
    const customer = await findCustomer(ctx, customerId);
    if (!customer) return ctx.status(404).json({ message: '客户不存在或无权访问' });
    const userId = String(ctx.req.header('x-user-id') || '');
    if (!canManage(customer, userId)) {
      return ctx.status(403).json({ message: '只有客户负责人可以发起 WhatsApp 绑定' });
    }
    const body = (ctx.req.json() || {}) as Record<string, unknown>;
    const direction = String(body.direction || '');
    if (direction !== 'inbound' && direction !== 'outbound') {
      return ctx.status(400).json({ message: 'direction 必须是 inbound 或 outbound', code: 'BAD_REQUEST' });
    }
    const content = String(body.content || '');
    if (!content || content.length > 4000) {
      return ctx.status(400).json({ message: 'content 长度需在 1-4000 之间', code: 'BAD_REQUEST' });
    }
    const binding = bindings.get(customerId);
    const deliveryMode = binding ? binding.bindingMode : 'manual';
    const delivered = direction === 'outbound' ? deliveryMode === 'manual' : false;
    const status = direction === 'outbound' ? 'recorded' : 'read';
    const now = new Date().toISOString();
    const message: WhatsAppMessage = {
      id: 'wam_' + Date.now(),
      customerId,
      direction: direction as 'inbound' | 'outbound',
      content,
      // 翻译通道未接（宿主 ai 能力未开放动作）：空串=未配置翻译模型，不阻断录入。
      contentTranslated: '',
      mediaUrl: String(body.mediaUrl || ''),
      status,
      waMessageId: '',
      createdAt: now,
    };
    messages.set(message.id, message);
    if (binding) binding.lastMessageAt = now;
    persistStore();
    return ctx.json({ message, delivery: { mode: deliveryMode, delivered } });
  });

  r.post('/api/whatsapp/customers/{customerId}/read', async (ctx) => {
    const customerId = ctx.req.param('customerId') || '';
    const customer = await findCustomer(ctx, customerId);
    if (!customer) return ctx.status(404).json({ message: '客户不存在或无权访问' });
    const binding = bindings.get(customerId);
    if (binding && binding.unreadCount) {
      binding.unreadCount = 0;
      persistStore();
    }
    return ctx.json({ ok: true });
  });

  // 重新翻译：翻译通道未接，返回 400 与原始「翻译失败」口径一致。
  r.post('/api/whatsapp/messages/{id}/translate', async (ctx) => {
    const id = ctx.req.param('id') || '';
    const message = messages.get(id);
    if (!message) return ctx.status(404).json({ message: '消息不存在' });
    const customer = await findCustomer(ctx, message.customerId);
    if (!customer) return ctx.status(403).json({ message: '无权访问该消息' });
    return ctx.status(400).json({ message: '翻译失败，请检查是否已配置并启用 AI 模型' });
  });

  r.delete('/api/whatsapp/messages/{id}', async (ctx) => {
    const id = ctx.req.param('id') || '';
    const message = messages.get(id);
    if (!message) return ctx.status(404).json({ message: '消息不存在' });
    const customer = await findCustomer(ctx, message.customerId);
    if (!customer) return ctx.status(403).json({ message: '无权访问该消息' });
    messages.delete(id);
    persistStore();
    return ctx.json({ ok: true, id });
  });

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

// 模块级 app 引用（写穿落库用 app.call；SDK 保证 PluginApp.call 与 ctx.call 同规则）。
type AppRef = PluginApp & { call<T = Record<string, unknown>>(action: string, payload?: Record<string, unknown>): Promise<T> };
let appRef: AppRef;

export default definePlugin({
  name: 'whatsapp',
  version: '0.1.0',
  runtime: 'nodejs',
  // bridge 守门：锚定宿主客户（crm.customer.*）+ 存储落库（kv.*），bootstrap 登记；
  // AllowsCall 前缀匹配按段边界，声明父段即覆盖全部子动作。
  permissions: ['action:call:crm.customer', 'action:call:kv'],

  setup(app) {
    appRef = app as AppRef;
    app.on('start', (lctx) => {
      app.logger.info('[whatsapp] plugin started (nodejs runtime, ctx model)');
      storeLogger = app.logger;
      void hydrateStore(lctx).catch(() => undefined);
    });
    app.on('stop', () => {
      // 无长驻资源需要清理
    });
    registerRoutes(app);
  },
});
