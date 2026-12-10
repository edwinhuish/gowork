// ai 插件 · 路由与请求处理（default runtime，统一上下文 ctx 模型）
// 端点形状与原形态逐字段一致：404/501 形状、CORS 头全部保留。
// 宿主把 /x/ai/api/... 剥掉 /x/ai 前缀后交给 dispatch（path 形如 /api/ai/...）。
// 中间件两参 (ctx, next)，next() 返回内层响应值（纯数据对象，可整体改写后 return）。
import type { Response, Middleware, PluginApp, Context } from '@edwinhuish/gowork-plugin-sdk';
import {
  RESEARCH_ENGINE_SOURCES,
  EMAIL_ENGINE_SOURCES,
  AI_ENGINE_ADAPTERS,
  AI_ENGINE_CLI_MODELS,
  AI_ENGINE_CLI_EFFORTS,
  AI_ENGINE_CODEX_MODELS,
  AI_ENGINE_CODEX_EFFORTS,
  AI_ENGINE_MUSE_MODELS,
  PLUGIN_VERSION
} from './constants';
import { settingsFor, teamIdOf, saveSettings, persistSettings, refreshFromStore } from './settings';
import { sanitize } from './sanitize';

// fail/notImplemented 只构造错误载荷（不持有 ctx——ctx 是 per-request 上下文）；
// 发出动作留在 handler：ctx.json(载荷, { status })。
let app: PluginApp; // 模块级 app 引用：设置落库的 kv 动作需要 LifecycleContext.call

function fail(status: number, message: string, code?: string): Record<string, unknown> {
  const payload: Record<string, unknown> = { message };
  if (code) payload.code = code;
  return payload;
}

function notImplemented(): Record<string, unknown> {
  return fail(501, '该端点尚未实现（AI 引擎状态机未接入）', 'NOT_IMPLEMENTED');
}

// 团队键与权限判定（宿主身份透传，见宿主 host.go identityHeaders）：
//   X-Team-Id   团队键（未登录 / 测试直调缺省 default，与骨架期口径一致）；
//   X-Iam-Permissions  multi-value 权限码，canManage = 含 system.settings.manage
//   （宿主服务端同码表，document_asset.go settingsManagePermission）。
const SETTINGS_MANAGE_PERMISSION = 'system.settings.manage';

function teamIdOf(ctx: Context): string {
  return String(ctx.req.header('x-team-id') || 'default');
}

function canManage(ctx: Context): boolean {
  return String(ctx.req.header('x-iam-permissions') || '')
    .split(',')
    .map((s) => s.trim())
    .includes(SETTINGS_MANAGE_PERMISSION);
}

function settingsPayload(ctx: Context): Record<string, unknown> {
  const settings = settingsFor(teamIdOf(ctx));
  return {
    settings,
    canManage: canManage(ctx),
    runners: [],
    researchSources: RESEARCH_ENGINE_SOURCES,
    emailSources: EMAIL_ENGINE_SOURCES,
    adapters: AI_ENGINE_ADAPTERS,
    cliModels: AI_ENGINE_CLI_MODELS,
    cliEfforts: AI_ENGINE_CLI_EFFORTS,
    codexModels: AI_ENGINE_CODEX_MODELS,
    codexEfforts: AI_ENGINE_CODEX_EFFORTS,
    museModels: AI_ENGINE_MUSE_MODELS,
    cliReady: false,
    adapterAvailability: Object.fromEntries(AI_ENGINE_ADAPTERS.map((a) => [a, false]))
  };
}

async function getSettings(ctx: Context): Promise<Response> {
  // 先回缓存；kv 有落库值则回填缓存后重新下发（宿主 kv 动作不可用时静默回缓存）。
  await refreshFromStore(app, teamIdOf(ctx));
  return ctx.json(settingsPayload(ctx));
}

async function putSettings(ctx: Context): Promise<Response> {
  const body = ctx.req.json();
  if (!body || typeof body !== 'object' || Array.isArray(body)) {
    return ctx.status(400).json(fail(400, '请求体必须是对象', 'BAD_REQUEST'));
  }
  const teamId = teamIdOf(ctx);
  const next = sanitize(body as Record<string, unknown>, settingsFor(teamId));
  next.updatedAt = new Date().toISOString();
  saveSettings(teamId, next);
  await persistSettings(app, teamId); // 尽力落库；失败仅记日志，缓存值进程内生效
  return ctx.json({ settings: next, canManage: canManage(ctx) });
}

/** CORS 头整体改写：原形态的 Access-Control-Allow-* 继续下发；宿主会覆盖 X-Request-ID。 */
function withCors(ctx: Context, res: Response): Response {
  const headers: Record<string, string> = { ...(res.headers || {}) };
  headers['Access-Control-Allow-Origin'] = ctx.req.header('origin') || '*';
  headers['Access-Control-Allow-Methods'] = 'GET, POST, PUT, OPTIONS';
  headers['Access-Control-Allow-Headers'] = 'Content-Type, X-Team-Id';
  return { ...res, headers };
}

/** 把 ai 插件的全部路由、中间件与兜底注册到根路由器上（ctx 模型）。 */
export function registerRoutes(pluginApp: PluginApp): void {
  app = pluginApp; // 存模块级引用：设置落库（kv 动作）用 LifecycleContext.call 形状
  const router = app.router;

  // OPTIONS 预检短路：与原形态一致，204 + CORS 头（中间件前置截住，不落路由/兜底）。
  router.use((ctx, next) => {
    if (ctx.req.method === 'OPTIONS') {
      return ctx.status(204)
        .header('Access-Control-Allow-Origin', ctx.req.header('origin') || '*')
        .header('Access-Control-Allow-Methods', 'GET, POST, PUT, OPTIONS')
        .header('Access-Control-Allow-Headers', 'Content-Type, X-Team-Id')
        .empty(204);
    }
    return next();
  });

  // CORS 后置改写：next() 返回内层响应值，整体复制补头后 return 新对象。
  const corsMiddleware: Middleware = (ctx, next) => {
    const out = next();
    if (out instanceof Promise) return out.then((r) => withCors(ctx, r));
    return withCors(ctx, out);
  };
  router.use(corsMiddleware);

  router.get('/api/ai/health', (ctx) => ctx.json({ status: 'ok', version: PLUGIN_VERSION }));
  router.get('/api/ai-engine/settings', (ctx) => getSettings(ctx));
  router.put('/api/ai-engine/settings', (ctx) => putSettings(ctx));
  // 引擎作业轮询：作业状态机未接入（无 Runner），统一 404（与既有系统「作业不存在」同形状）。
  router.get('/api/ai-engine/jobs/{id}', (ctx) => ctx.status(404).json(fail(404, '引擎作业不存在或无权访问')));
  // 骨架未覆盖的业务端点（引擎作业、背调、日报、历史）一律 501。
  router.post('/api/ai-engine/acquire', (ctx) => ctx.status(501).json(notImplemented()));
  router.get('/api/ai-engine/acquire-history', (ctx) => ctx.status(501).json(notImplemented()));
  router.post('/api/ai-background-research', (ctx) => ctx.status(501).json(notImplemented()));
  router.get('/api/tender-daily/latest', (ctx) => ctx.status(501).json(notImplemented()));
  router.post('/api/tender-daily/run', (ctx) => ctx.status(501).json(notImplemented()));

  // 未匹配兜底（保持原 404 形状）；/api/ai/ 前缀的 GET/POST 按原形态给 501。
  router.fallback((ctx) => {
    const path = String(ctx.req.path || '').split('?')[0];
    if (/^\/api\/ai\/.+/.test(path) && (ctx.req.method === 'GET' || ctx.req.method === 'POST')) {
      return ctx.status(501).json(notImplemented());
    }
    return ctx.status(404).json(fail(404, 'ai 插件没有这个路径', 'NOT_FOUND'));
  });
}
