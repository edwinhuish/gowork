// ai 插件 · 路由与请求处理（default runtime，definePlugin 模型）
// 端点形状与原 nodejs 形态逐字段一致：404/501 形状、CORS 头全部保留。
// 宿主把 /x/ai/api/... 剥掉 /x/ai 前缀后交给 dispatch（path 形如 /api/ai/...）。
import {
  jsonResponse,
  decodeBase64,
  HTTPRequest,
  HTTPResponse
} from '@edwinhuish/gowork-plugin-sdk';
import type { PluginApp } from '@edwinhuish/gowork-plugin-sdk';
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
import { settingsFor, teamIdOf, saveSettings } from './settings';
import { sanitize } from './sanitize';

function ok(body: unknown, status = 200): HTTPResponse {
  return jsonResponse(body, { status });
}

function fail(status: number, message: string, code?: string): HTTPResponse {
  const payload: Record<string, unknown> = { message };
  if (code) payload.code = code;
  return ok(payload, status);
}

function notImplemented(): HTTPResponse {
  return fail(501, '该端点尚未实现（AI 引擎状态机未接入）', 'NOT_IMPLEMENTED');
}

function settingsPayload(req: HTTPRequest): HTTPResponse {
  const settings = settingsFor(teamIdOf(req.headers));
  return ok({
    settings,
    canManage: false, // 骨架无身份态：权限判定待宿主透传用户后接 IAM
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
  });
}

function putSettings(req: HTTPRequest): HTTPResponse {
  let body: unknown;
  try { body = JSON.parse(decodeBase64(req.body) || ''); } catch {
    return fail(400, '请求体不是合法 JSON', 'BAD_REQUEST');
  }
  if (!body || typeof body !== 'object' || Array.isArray(body)) {
    return fail(400, '请求体必须是对象', 'BAD_REQUEST');
  }
  const teamId = teamIdOf(req.headers);
  const next = sanitize(body as Record<string, unknown>, settingsFor(teamId));
  next.updatedAt = new Date().toISOString();
  saveSettings(teamId, next);
  return ok({ settings: next, canManage: true });
}

/** 把 ai 插件的全部路由、中间件与兜底注册到 PluginApp 上。 */
export function registerRoutes(app: PluginApp): void {
  // OPTIONS 预检短路：与原形态一致，204 + CORS 头（路由器不处理 OPTIONS，
  // 在中间件层截住，不落路由/兜底）。
  app.use((req, _res) => {
    if (req.method === 'OPTIONS') {
      return {
        status: 204,
        headers: {
          'Access-Control-Allow-Origin': req.headers.origin || '*',
          'Access-Control-Allow-Methods': 'GET, POST, PUT, OPTIONS',
          'Access-Control-Allow-Headers': 'Content-Type, X-Team-Id'
        },
        body: ''
      };
    }
    return _res;
  });

  // CORS 中间件：原形态的 Access-Control-Allow-* 继续下发；宿主会覆盖 X-Request-ID。
  app.use((req, res) => {
    const headers: Record<string, string> = { ...(res.headers || {}) };
    headers['Access-Control-Allow-Origin'] = req.headers.origin || '*';
    headers['Access-Control-Allow-Methods'] = 'GET, POST, PUT, OPTIONS';
    headers['Access-Control-Allow-Headers'] = 'Content-Type, X-Team-Id';
    return { ...res, headers };
  });

  const router = app.createRouter();
  router.get('/api/ai/health', () => ok({ status: 'ok', version: PLUGIN_VERSION }));
  router.get('/api/ai-engine/settings', (req) => settingsPayload(req));
  router.put('/api/ai-engine/settings', (req) => putSettings(req));
  // 引擎作业轮询：存储未接，统一 404（与既有系统「作业不存在」同形状）。
  router.get('/api/ai-engine/jobs/{id}', () => fail(404, '引擎作业不存在或无权访问'));
  // 骨架未覆盖的业务端点（引擎作业、背调、日报、历史）一律 501。
  router.post('/api/ai-engine/acquire', () => notImplemented());
  router.get('/api/ai-engine/acquire-history', () => notImplemented());
  router.post('/api/ai-background-research', () => notImplemented());
  router.get('/api/tender-daily/latest', () => notImplemented());
  router.post('/api/tender-daily/run', () => notImplemented());

  // 未匹配兜底（保持原 404 形状）；/api/ai/ 前缀的 GET/POST 按原形态给 501。
  app.onFallback((req) => {
    const path = String(req.path || '').split('?')[0];
    if (/^\/api\/ai\/.+/.test(path) && (req.method === 'GET' || req.method === 'POST')) {
      return notImplemented();
    }
    return fail(404, 'ai 插件没有这个路径', 'NOT_FOUND');
  });
}
