// whatsapp 插件 · 骨架版（E3）
//
// 形态：进程内 default 引擎（宿主把 /x/whatsapp/* 整段转发，已含宿主统一鉴权）。
// 设计正本见 apps/server/docs/plugins.md 与 plugin-dev-guide.md。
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
//     经 app.storage.write 落宿主 app_settings（重启不丢），启动期 storage.read 回填；
//     经 ctx.crm.customer.* 锚定宿主客户（能力目录见 capabilities.go）；
//   - 翻译：无 AI 通道（宿主 ai 能力未开放动作），contentTranslated 恒空串，
//     与原始实现「无可用模型返回空不阻断录入」的口径一致；
// 仍欠账（保持 501）：
//   - web-scan 通道需要 whatsapp-web.js（puppeteer/chrome 依赖）；
//   - twilio 通道需要 twilio SDK 与 webhook 签名校验。
// followup-sync / transcript 已实现（见下方 followup-sync 一节）：宿主已登记
// crm.lead.create / crm.customer.activity.create / crm.customer.activity.update
// 动作；AI 后台补全（refine）与站内信通知按批次定案不搬。
// 本骨架先把路由形状、健康检查与绑定模式（manual 恒可用）做出来，
// 其余端点返回 501 + {message, code}，让前端能按统一错误形状识别「未实现」。

import { definePlugin } from '@edwinhuish/gowork-plugin-sdk';
import type {
  Context,
  Response,
  Middleware,
  PluginApp,
  LifecycleContext,
  CrmCustomer,
  CrmLeadInput,
} from '@edwinhuish/gowork-plugin-sdk';

// ---------------------------------------------------------------------------
// 写穿存储（对拍 store.whatsappBindings / whatsappMessages 的形状）：
// 进程内 Map 即写即读，模块级 Map 存活整个引擎生命周期；每次写操作后整表 JSON
// 经 storage.write 落宿主 app_settings（64KB 上限，尽力落库，失败仅记日志——
// 缓存值进程内仍生效）；启动期 storage.read 回填缓存。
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

// setup 期捕获的 PluginApp 引用（handler 里要触发写穿存储；ctx 不带 app）。
let pluginApp: PluginApp | null = null;

// ---- 宿主存储持久化（storage 能力，见 plugin-dev-guide.md「能力命名空间」节）---------
const STORE_KEY = 'whatsapp_store';
const MAX_PERSISTED_MESSAGES = 200;
let storageAvailable = false; // start 钩子回填成功才置 true（能力通道可能未起）

function serializeStore(): string {
  // 绑定全量；消息只留最近 200 条（Map 按插入序，最旧在前面）。
  const msgIds = [...messages.keys()].slice(-MAX_PERSISTED_MESSAGES);
  const msgList = msgIds.map((id) => messages.get(id));
  return JSON.stringify({
    bindings: [...bindings.values()],
    messages: msgList,
    transcripts: [...transcripts.values()],
  });
}

/** 写穿：缓存已改，异步落库（尽力而为）。 */
function persistStore(app: PluginApp): void {
  if (!storageAvailable) return;
  const payload = serializeStore();
  app.storage.write(STORE_KEY, payload).catch((err: unknown) => {
    console.warn('whatsapp 存储落库失败（进程内缓存仍生效）', String(err));
  });
}

/** 启动期回填：宿主存储有落库值则重建缓存（尽力而为）。 */
async function hydrateStore(lctx: LifecycleContext): Promise<void> {
  try {
    const { value } = await lctx.storage.read(STORE_KEY);
    const stored = JSON.parse(value) as {
      bindings?: WhatsAppBinding[];
      messages?: WhatsAppMessage[];
      transcripts?: TranscriptEntry[];
    };
    bindings.clear();
    messages.clear();
    transcripts.clear();
    for (const b of stored.bindings || []) bindings.set(b.customerId, b);
    for (const m of stored.messages || []) messages.set(m.id, m);
    for (const t of stored.transcripts || []) transcripts.set(t.activityId, t);
    storageAvailable = true;
  } catch (err) {
    // 404（首次部署无落库值）也算存储可用——后续 storage.write 应照常写穿；
    // 其它错误（桥未注入 / 宿主不可达）才保持 storageAvailable=false。
    if (err instanceof Error && /\b404\b|NOT_FOUND/i.test(err.message)) storageAvailable = true;
    else console.warn('whatsapp 存储回填失败（storage 可能不可用）', String(err));
  }
}

// 错误载荷只构造数据；发出动作留在 handler：ctx.status(...).json(...)。
function notImplemented(): Record<string, unknown> {
  return { message: '该端点尚未实现（协议通道未接入）', code: 'NOT_IMPLEMENTED' };
}

function fail404(): Record<string, unknown> {
  return { message: 'whatsapp 插件没有这个路径', code: 'NOT_FOUND' };
}

// ---------------------------------------------------------------------------
// followup-sync（对拍 Node src/whatsapp-followup-sync.ts，只搬第一段）：
// 逐会话按号码匹配客户 → 命中 1 个写跟进记录（有 priorActivityId 则改写）、
// 命中多个跳过报警、命中 0 个以请求身份创建线索。AI 后台补全（refine）与
// 站内信通知不搬：宿主 ai 能力未开放动作、Go 侧无 internal-messages 服务。
// transcript 端点由插件直供：同步时把 activityId → 会话元数据记入持久化台账
// （transcripts），端点按台账取该客户该日的消息（Node 是 CRM 反代外部插件进程）。
// ---------------------------------------------------------------------------
const FOLLOWUP_MARKER_PREFIX = 'WhatsApp 自动同步';
const FOLLOWUP_LEAD_CHANNEL = 'whatsapp';
const FOLLOWUP_LEAD_SOURCE_TYPE = 'inbound';
const MAX_ACTIVITY_CHARS = 2000;
const MAX_CONVERSATIONS_PER_BATCH = 30;
const BASIC_PENDING_NOTE = 'AI 进展总结生成中，完成后自动补全本条';
// 寒暄判定（对拍 GREETING_PATTERN）：问候词 + 标点/空白/结尾即可，不要求业务内容。
const GREETING_PATTERN = /^(hi|hello|hey|morning|afternoon|evening|nihao|你好|您好|早上好|下午好|晚上好|在吗|哈喽|嗨)[\s!,.?！，。？：:～~]*$/i;
const MAX_TRANSCRIPTS = 200;

interface FollowupMessage {
  direction: 'inbound' | 'outbound';
  occurredAt: string;
  body: string;
}

interface FollowupConversation {
  conversationId: string;
  contactName?: string;
  contactPhone?: string;
  priorActivityId?: string;
  messages: FollowupMessage[];
}

interface FollowupOutcome {
  conversationId: string;
  contactName: string;
  contactPhone: string;
  messageCount: number;
  kind: 'customer' | 'lead' | 'skipped';
  status: 'written' | 'existing' | 'failed' | 'skipped';
  customerId?: string;
  leadId?: string;
  activityId?: string;
  summary?: string;
  error?: string;
  ambiguousWith?: string[];
  pending?: boolean;
  uncurated?: boolean;
}

interface FollowupPreviewItem {
  conversationId: string;
  contactName: string;
  contactPhone: string;
  match: 'customer' | 'lead' | 'ambiguous';
  customerId?: string;
  customerName?: string;
  note?: string;
}

/** 同步台账：activityId → 会话元数据 + 参与本次 run 的消息 id（transcript 端点按它取数）。 */
interface TranscriptEntry {
  activityId: string;
  customerId: string;
  runDate: string;
  timezone: string;
  contactName: string;
  contactPhone: string;
  conversationId: string;
  messageIds: string[];
}

// 台账随写穿存储一起落库（serializeStore/hydrateStore 各加一段）；Map 按插入序，
// 超过 MAX_TRANSCRIPTS 挤掉最旧。
const transcripts = new Map<string, TranscriptEntry>();

/** E.164 口径的号码规整（对拍 normalizePhone）：只留 + 与数字；无有效字符返回 ''。 */
function normalizePhone(raw: string): string {
  const trimmed = String(raw || '').trim();
  if (!trimmed) return '';
  const plus = trimmed.startsWith('+') ? '+' : '';
  const digits = trimmed.slice(plus ? 1 : 0).replace(/\D/g, '');
  if (!digits) return '';
  // 去掉号码开头多余的零（对拍 leadExternalId 的去前导零口径）。
  const stripped = digits.replace(/^0+/, '');
  return plus ? `+${stripped || digits}` : stripped || digits;
}

/** 线索幂等键（对拍 leadExternalId）：whatsapp:+号码（号码走 normalizePhone）。 */
function leadExternalId(phone: string): string {
  const normalized = normalizePhone(phone);
  return normalized ? `whatsapp:${normalized}` : '';
}

/** 跟进记录正文（对拍 buildActivityContent）：前缀 + 日期 + 摘要，超长截断。 */
function buildActivityContent(runDate: string, summary: string): string {
  const text = `[${FOLLOWUP_MARKER_PREFIX} ${runDate}] ${summary}`;
  return text.length > MAX_ACTIVITY_CHARS ? `${text.slice(0, MAX_ACTIVITY_CHARS - 1)}…` : text;
}

/** 有无业务内容：非空正文里出现过非寒暄条目即算有。 */
function hasRecordableContent(messages: FollowupMessage[]): boolean {
  return messages.some((m) => {
    const body = String(m.body || '').trim();
    return body.length > 0 && !GREETING_PATTERN.test(body);
  });
}

/**
 * 基础统计摘要（对拍 basicFollowupSummary）：有业务内容给条数/方向/最后互动时间，
 * 全寒暄给寒暄模板；AI 摘要以后台补全（不搬），故恒带 BASIC_PENDING_NOTE。
 */
function basicFollowupSummary(runDate: string, messages: FollowupMessage[]): string {
  const inbound = messages.filter((m) => m.direction === 'inbound').length;
  const outbound = messages.filter((m) => m.direction === 'outbound').length;
  if (!hasRecordableContent(messages)) {
    return `当日仅寒暄类互动（${messages.length} 条），无具体业务内容，保持联系中。${BASIC_PENDING_NOTE}`;
  }
  let lastAt = '';
  for (const m of messages) {
    if (m.occurredAt > lastAt) lastAt = m.occurredAt;
  }
  const lastTime = lastAt ? lastAt.slice(11, 16) : '';
  return `当日互动 ${messages.length} 条（接收 ${inbound} · 发出 ${outbound}）`
    + (lastTime ? `，最后互动 ${lastTime}` : '')
    + `。${BASIC_PENDING_NOTE}`;
}

/** 线索创建入参（对拍 leadInput）：company 兜底未知联系人，inquiryContent 带标记前缀。 */
function leadInput(conv: FollowupConversation, phone: string, runDate: string, summary: string): CrmLeadInput {
  const externalId = leadExternalId(phone);
  const company = String(conv.contactName || '').trim() || phone || 'WhatsApp 未知联系人';
  return {
    company,
    contact: String(conv.contactName || '').trim(),
    phone,
    source: FOLLOWUP_MARKER_PREFIX,
    sourceType: FOLLOWUP_LEAD_SOURCE_TYPE,
    sourceChannel: FOLLOWUP_LEAD_CHANNEL,
    externalId,
    inquiryContent: `[${FOLLOWUP_MARKER_PREFIX} ${runDate}] ${summary}`.slice(0, MAX_ACTIVITY_CHARS),
    remark: `${FOLLOWUP_MARKER_PREFIX}生成，来源号码 ${phone}`,
  };
}

/** 号码 → 客户索引（preview 与 run 共用；list 走团队口径，公池客户天然不在结果里）。 */
function indexCustomersByPhone(customers: CrmCustomer[]): Map<string, CrmCustomer[]> {
  const index = new Map<string, CrmCustomer[]>();
  for (const c of customers) {
    const key = normalizePhone(String(c.phone || ''));
    if (!key) continue;
    const bucket = index.get(key);
    if (bucket) bucket.push(c);
    else index.set(key, [c]);
  }
  return index;
}

function recordTranscript(activityId: string, entry: Omit<TranscriptEntry, 'activityId'>): void {
  transcripts.set(activityId, { activityId, ...entry });
  // 超量裁剪（最旧在 Map 前部）。
  if (transcripts.size > MAX_TRANSCRIPTS) {
    const overflow = transcripts.size - MAX_TRANSCRIPTS;
    let dropped = 0;
    for (const key of transcripts.keys()) {
      if (dropped >= overflow) break;
      transcripts.delete(key);
      dropped += 1;
    }
  }
}

/** transcript 响应形状（对拍前端 customer-detail.ts 的 WhatsAppFollowupTranscript）。 */
interface TranscriptMessage {
  direction: string;
  occurredAt: string;
  body: string;
  kind: string;
}

function fail400(message: string): Record<string, unknown> {
  return { message, code: 'BAD_REQUEST' };
}

// 宿主锚定客户（能力 crm.customer.get → ctx.crm.get；原始口径：非公池且 owner
// 是本人）。动作 404（客户不存在 / 无权 / 非本人）统一按原始文案映射。
async function findCustomer(ctx: Context, customerId: string): Promise<CrmCustomer | null> {
  try {
    return await ctx.crm.get(customerId);
  } catch {
    return null;
  }
}

// 原始 canManageWhatsAppBinding：owner 本人（插件经 crm 能力拿到的客户带 ownerId）。
function canManage(customer: CrmCustomer | null, userId: string): boolean {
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

  // 会话列表：本人（mine 口径等价——crm 能力已按宿主可见性过滤）名下
  // 有绑定或有消息的客户聚合成 thread，按最近消息倒序（对拍原始实现）。
  r.get('/api/whatsapp/threads', async (ctx) => {
    const userId = String(ctx.req.header('x-user-id') || '');
    const { customers } = await ctx.crm.list('mine');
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
      .filter((t): t is NonNullable<typeof t> => Boolean(t))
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
    persistStore(app);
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
    persistStore(app);
    return ctx.json({ message, delivery: { mode: deliveryMode, delivered } });
  });

  r.post('/api/whatsapp/customers/{customerId}/read', async (ctx) => {
    const customerId = ctx.req.param('customerId') || '';
    const customer = await findCustomer(ctx, customerId);
    if (!customer) return ctx.status(404).json({ message: '客户不存在或无权访问' });
    const binding = bindings.get(customerId);
    if (binding && binding.unreadCount) {
      binding.unreadCount = 0;
      persistStore(app);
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
    persistStore(app);
    return ctx.json({ ok: true, id });
  });

  r.post('/api/whatsapp/binding/web-scan/start', (ctx) => ctx.status(501).json(notImplemented()));
  r.get('/api/whatsapp/binding/web-scan/qr/{clientId}', (ctx) => ctx.status(501).json(notImplemented()));
  r.get('/api/whatsapp/binding/web-scan/status/{clientId}', (ctx) => ctx.status(501).json(notImplemented()));
  r.post('/api/whatsapp/binding/web-scan/disconnect', (ctx) => ctx.status(501).json(notImplemented()));
  r.post('/api/whatsapp/binding/twilio/start', (ctx) => ctx.status(501).json(notImplemented()));
  // followup-sync 预演：payload 只有会话身份（无消息正文也可以），返回每个会话
  // 的匹配判断，不写任何数据（对拍 previewWhatsappFollowupSync）。
  r.post('/api/whatsapp/followup-sync/preview', async (ctx) => {
    const body = ctx.req.json<{ runDate?: string; conversations?: FollowupConversation[] }>() || {};
    const conversations = Array.isArray(body.conversations) ? body.conversations : [];
    if (conversations.length > MAX_CONVERSATIONS_PER_BATCH) {
      return ctx.status(400).json(fail400(`单批最多 ${MAX_CONVERSATIONS_PER_BATCH} 个会话`));
    }
    const { customers } = await ctx.crm.list('mine');
    const index = indexCustomersByPhone(customers);
    const items = conversations.map((conv): FollowupPreviewItem => {
      const phone = normalizePhone(String(conv.contactPhone || ''));
      const name = String(conv.contactName || '').trim();
      const base = {
        conversationId: String(conv.conversationId || ''),
        contactName: name,
        contactPhone: phone,
      };
      if (!phone) {
        return { ...base, match: 'ambiguous', note: '缺少可用号码，无法匹配' };
      }
      const hits = index.get(phone) || [];
      if (hits.length === 0) {
        return { ...base, match: 'lead', note: '将创建新线索（whatsapp 渠道，按号码幂等）' };
      }
      if (hits.length > 1) {
        return {
          ...base,
          match: 'ambiguous',
          customerId: String(hits[0].id),
          customerName: String(hits[0].company || ''),
          note: `号码命中 ${hits.length} 个客户，将跳过并报警`,
        };
      }
      const hit = hits[0];
      return {
        ...base,
        match: 'customer',
        customerId: String(hit.id),
        customerName: String(hit.company || ''),
        note: conv.priorActivityId
          ? '将改写既有跟进记录（同日重跑）'
          : '将写入一条 WhatsApp 跟进记录',
      };
    });
    return ctx.json({ runDate: String(body.runDate || ''), items });
  });

  // followup-sync 执行：逐会话匹配 → 写跟进记录 / 创建线索 / 跳过报警。
  // 响应是 DispatchResult 形状（engine/refine 系字段按「只搬第一段」的定案填充）。
  r.post('/api/whatsapp/followup-sync', async (ctx) => {
    const body = ctx.req.json<{
      runId?: string;
      runDate?: string;
      timezone?: string;
      conversations?: FollowupConversation[];
    }>() || {};
    const conversations = Array.isArray(body.conversations) ? body.conversations : [];
    if (conversations.length > MAX_CONVERSATIONS_PER_BATCH) {
      return ctx.status(400).json(fail400(`单批最多 ${MAX_CONVERSATIONS_PER_BATCH} 个会话`));
    }
    const runDate = String(body.runDate || '');
    if (!runDate) {
      return ctx.status(400).json(fail400('缺少 runDate'));
    }
    const timezone = String(body.timezone || '');
    const { customers } = await ctx.crm.list('mine');
    const index = indexCustomersByPhone(customers);
    const userId = String(ctx.req.header('x-user-id') || '');

    const outcomes: FollowupOutcome[] = [];
    for (const conv of conversations) {
      const conversationId = String(conv.conversationId || '');
      const phone = normalizePhone(String(conv.contactPhone || ''));
      const name = String(conv.contactName || '').trim();
      const msgs = Array.isArray(conv.messages) ? conv.messages : [];
      const base = {
        conversationId,
        contactName: name,
        contactPhone: phone,
        messageCount: msgs.length,
      };
      if (!phone) {
        outcomes.push({ ...base, kind: 'skipped', status: 'skipped', error: '缺少可用号码' });
        continue;
      }
      const summary = basicFollowupSummary(runDate, msgs);
      const content = buildActivityContent(runDate, summary);
      const hits = index.get(phone) || [];
      if (hits.length > 1) {
        outcomes.push({
          ...base,
          kind: 'skipped',
          status: 'skipped',
          error: `号码命中多个客户，跳过写入`,
          ambiguousWith: hits.map((c) => String(c.id)),
        });
        continue;
      }
      if (hits.length === 1) {
        // 客户路径：写跟进记录；带 priorActivityId（同日重跑）则先改写，失败退新建。
        const customer = hits[0];
        const customerId = String(customer.id);
        const prior = String(conv.priorActivityId || '');
        try {
          let activityId: string;
          if (prior) {
            try {
              const updated = await ctx.crm.updateActivity(customerId, prior, { content });
              activityId = updated.activity.id;
            } catch {
              // prior 记录已被删除 / 不属于该客户 → 退回新建（对拍重跑口径）。
              const created = await ctx.crm.createActivity(customerId, { type: 'whatsapp', content });
              activityId = created.activity.id;
            }
          } else {
            const created = await ctx.crm.createActivity(customerId, { type: 'whatsapp', content });
            activityId = created.activity.id;
          }
          recordTranscript(activityId, {
            customerId,
            runDate,
            timezone,
            contactName: name || String(customer.contact || '') || String(customer.company || ''),
            contactPhone: phone,
            conversationId,
            messageIds: msgs.map((m) => `${m.direction}|${m.occurredAt}|${m.body}`),
          });
          outcomes.push({
            ...base,
            kind: 'customer',
            status: prior ? 'existing' : 'written',
            customerId,
            activityId,
            summary,
            pending: true,
          });
        } catch (err) {
          outcomes.push({ ...base, kind: 'customer', status: 'failed', customerId, error: String(err) });
        }
        continue;
      }
      // 线索路径：以请求身份创建线索（幂等键 owner + whatsapp 渠道 + externalId）。
      try {
        const result = await ctx.crm.createLead(leadInput(conv, phone, runDate, summary));
        const leadId = String(result.lead.id);
        const inquiry = `${FOLLOWUP_MARKER_PREFIX}（${runDate}）：${summary}`.slice(0, MAX_ACTIVITY_CHARS);
        if (result.duplicate) {
          // 已有线索：不重复登记（Node 是把 summary 追加进 inquiryContent，Go 线索
          // 的 inquiryContent 是创建时一次性快照，重跑回放原值即可）。
          outcomes.push({
            ...base,
            kind: 'lead',
            status: 'existing',
            leadId,
            summary,
            uncurated: true,
          });
        } else {
          outcomes.push({
            ...base,
            kind: 'lead',
            status: 'written',
            leadId,
            summary: inquiry,
            pending: true,
            uncurated: true,
          });
        }
      } catch (err) {
        outcomes.push({ ...base, kind: 'lead', status: 'failed', error: String(err) });
      }
    }
    persistStore(pluginApp!);
    return ctx.json({
      engine: 'none',
      runDate,
      timezone,
      failures: outcomes.filter((o) => o.status === 'failed').length,
      uncurated: outcomes.filter((o) => o.status !== 'skipped').length,
      curationReason: '',
      notificationSent: false,
      refineQueued: 0,
      outcomes,
    });
  });

  // 对话原文回放：前端客户详情的跟进记录上点「查看 WhatsApp 原文」时调用。
  // 台账记了 activityId → 会话元数据与消息标识；按客户 + runDate 过滤消息。
  r.get('/api/whatsapp/followup-transcript/{activityId}', async (ctx) => {
    const activityId = ctx.req.param('activityId') || '';
    const entry = transcripts.get(activityId);
    if (!entry) {
      return ctx.status(404).json({ message: '没有这段对话的同步记录', code: 'NOT_FOUND' });
    }
    const msgs = [...messages.values()]
      .filter((m) => {
        if (m.customerId !== entry.customerId) return false;
        const occurred = m.createdAt.slice(0, 10);
        return occurred === entry.runDate;
      })
      .sort((a, b) => (a.createdAt < b.createdAt ? -1 : 1))
      .map((m): TranscriptMessage => ({
        direction: m.direction,
        occurredAt: m.createdAt,
        body: m.content,
        kind: 'whatsapp',
      }));
    return ctx.json({
      runDate: entry.runDate,
      timezone: entry.timezone,
      contactName: entry.contactName,
      contactPhone: entry.contactPhone,
      messages: msgs,
    });
  });
  r.post('/api/whatsapp/webhook/twilio', (ctx) => ctx.status(501).json(notImplemented()));

  // 未匹配兜底（保持原 404 形状）。
  r.fallback((ctx) => ctx.status(404).json(fail404()));
}

export default definePlugin({
  name: 'whatsapp',
  version: '0.1.0',
  // bridge 守门：锚定宿主客户（crm.customer）+ 存储落库（storage），目录登记；
  // AllowsCall 前缀匹配按段边界，声明父段即覆盖全部子动作。
  permissions: ['action:call:crm.customer', 'action:call:storage'],

  setup(app) {
    pluginApp = app;
    app.on('start', (lctx: LifecycleContext) => {
      console.info('[whatsapp] plugin started (in-process engine, ctx model)');
      void hydrateStore(lctx).catch(() => undefined);
    });
    app.on('stop', () => {
      // 无长驻资源需要清理
    });
    registerRoutes(app);
  },
});
