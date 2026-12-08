// ai 插件 · 骨架版（E5）
//
// 对拍基准（既有系统 /tmp/deploy-hoisted/src/routes/ai-engine.ts 与
// ai-engine-settings.ts，调研结论见 AGENTS.md 插件一节）：
//   POST /api/ai-engine/acquire          CLI 获客：组 prompt → 引擎作业（MySQL 留档）→ 202/结果
//   GET  /api/ai-engine/acquire-history  获客历史（ai_engine_jobs 按 kind=search 翻出）
//   POST /api/ai-background-research     背调：CRM/AI/CLI 三源（AI 产出或引擎作业）
//   GET  /api/tender-daily/latest        竞标日报：最新一份引擎作业的留档
//   POST /api/tender-daily/run           竞标日报手动触发
//   GET  /api/ai-engine/settings         团队 AI 设置 + 三套模型/档位白名单 + Runner 在线态
//   PUT  /api/ai-engine/settings         保存团队 AI 设置（system.settings.manage 权限）
//   GET  /api/ai-engine/jobs/:id         轮询引擎作业（最多等 20s；结果留档幂等）
//
// 形态选择：nodejs runtime + httpProxy: "dynamic"（独立 worker，同 whatsapp/mcp）。
// 理由：引擎作业有真实状态机（running/succeeded/failed/cancelled + 20s 长轮询），
// 必须有独立进程承载，内嵌引擎无法自起 HTTP 也不能长驻。
//
// 骨架已实现（形状对拍，真实引擎未接）：
//   GET  /api/ai/health      健康检查
//   GET  /api/ai-engine/settings           白名单与出厂默认全量返回（可写清单/来源/模型/档位
//                                          与既有系统一致），runner/cliReady 恒 false（骨架无 Runner）
//   PUT  /api/ai-engine/settings           校验 + clamp 超时（60..86400）+ 白名单回落，内存态保存
//   GET  /api/ai-engine/jobs/:id           404 {message}（引擎作业存储未接）
// 其余端点 501 + {message, code}，让前端按统一错误形状识别「未实现」。
//
// 骨架欠账（见 AGENTS.md 插件一节）：
//   - 引擎作业状态机与持久化（ai_engine_jobs、20s 长轮询、结果留档幂等）未实现；
//   - 获客 prompt 组装与 CLI 派单（Runner 通道）、背调三源（crm/ai/cli）未实现；
//   - 竞标日报抓取与生成未实现；
//   - 设置落库（团队级持久化）未实现——当前是进程内存态，重启即回出厂默认；
//   - 权限（system.settings.manage）依赖宿主把用户身份传进插件，宿主侧未开放。

'use strict';
const http = require('http');
import { notifyHTTPProxy } from '@edwinhuish/gowork-plugin-sdk';

// ---- 常量（对拍 ai-engine-settings.ts；白名单升级时两处一起改）----
const RESEARCH_ENGINE_SOURCES = ['crm', 'ai', 'cli'];
const EMAIL_ENGINE_SOURCES = ['template', 'ai', 'cli'];
const AI_ENGINE_ADAPTERS = ['workbuddy', 'codex', 'muse'];
const AI_ENGINE_CLI_TIMEOUT_DEFAULT = 900;
const AI_ENGINE_CLI_TIMEOUT_MIN = 60;
const AI_ENGINE_CLI_TIMEOUT_MAX = 86400;
const AI_ENGINE_CLI_EFFORTS = ['minimal', 'low', 'medium', 'high', 'xhigh', 'max'];
const AI_ENGINE_CODEX_EFFORTS = ['minimal', 'low', 'medium', 'high'];
const AI_ENGINE_CLI_MODELS = [
  { id: 'fast-model', label: 'fast-model · 最快' },
  { id: 'balanced-model', label: 'balanced-model · 均衡' },
  { id: 'deep-model', label: 'deep-model · 深度' },
  { id: 'deepseek-v4-pro', label: 'deepseek-v4-pro' },
  { id: 'deepseek-v4.1-flash', label: 'deepseek-v4.1-flash · 系统默认' },
  { id: 'hy4-preview', label: 'hy4-preview（混元）' },
  { id: 'hy4-preview-f', label: 'hy4-preview-f（混元快版）' },
  { id: 'hy3', label: 'hy3（混元 3）' },
  { id: 'hy3-x', label: 'hy3-x（混元 3 加强档）' },
  { id: 'space-bunny', label: 'space-bunny' },
  { id: 'glm-5.3', label: 'glm-5.3（智谱）' },
  { id: 'glm-5.3-flash', label: 'glm-5.3-flash' },
  { id: 'glm-5.2', label: 'glm-5.2' },
  { id: 'glm-5.1', label: 'glm-5.1' },
  { id: 'glm-5v-turbo', label: 'glm-5v-turbo（视觉）' },
  { id: 'minimax-m3', label: 'minimax-m3' },
  { id: 'kimi-k3-1', label: 'kimi-k3-1' },
  { id: 'kimi-k2.8-preview', label: 'kimi-k2.8-preview' },
  { id: 'kimi-k2.7', label: 'kimi-k2.7' },
  { id: 'kimi-k2.6', label: 'kimi-k2.6' }
];
const AI_ENGINE_CLI_MODEL_DEFAULT = 'deepseek-v4.1-flash';
const AI_ENGINE_CODEX_MODELS = [{ id: 'gpt-5.6-sol', label: 'gpt-5.6-sol · 系统默认' }];
const AI_ENGINE_CODEX_MODEL_DEFAULT = 'gpt-5.6-sol';
const AI_ENGINE_CODEX_MODEL_PATTERN = /^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$/;
const AI_ENGINE_MUSE_MODELS = [
  { id: 'muse-spark-1.3', label: 'muse-spark-1.3 · 系统默认' },
  { id: 'muse-wonder-1.0', label: 'muse-wonder-1.0（预览）' }
];
const AI_ENGINE_MUSE_MODEL_DEFAULT = 'muse-spark-1.3';
const AI_ENGINE_MUSE_MODEL_PATTERN = /^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$/;

// ---- 团队设置（骨架期单团队内存态；键名对拍 TeamAiEngineSettings）----
// 团队隔离靠请求头 X-Team-Id（宿主反代时透传用户态，当前骨架按头区分，缺省 'default'）。
const teamSettings = new Map();

function defaultSettings() {
  return {
    researchSource: 'ai',
    emailSource: 'ai',
    cliAdapter: 'workbuddy',
    cliModel: AI_ENGINE_CLI_MODEL_DEFAULT,
    cliEffort: '',
    codexModel: AI_ENGINE_CODEX_MODEL_DEFAULT,
    codexEffort: '',
    museModel: AI_ENGINE_MUSE_MODEL_DEFAULT,
    cliWorkspace: '',
    cliTimeoutSeconds: AI_ENGINE_CLI_TIMEOUT_DEFAULT,
    runnerId: '',
    updatedBy: '',
    updatedAt: ''
  };
}

function settingsFor(req) {
  const teamId = String(req.headers['x-team-id'] || 'default');
  if (!teamSettings.has(teamId)) teamSettings.set(teamId, defaultSettings());
  return teamSettings.get(teamId);
}

// sanitize 对拍 ai-engine-settings.ts：白名单外回落旧值；模型接受白名单内或安全字符自定义名；
// 超时 clamp 到 [60, 86400]。
function sanitize(next, current) {
  const s = { ...current };
  if (next.researchSource !== undefined && RESEARCH_ENGINE_SOURCES.includes(next.researchSource)) s.researchSource = next.researchSource;
  if (next.emailSource !== undefined && EMAIL_ENGINE_SOURCES.includes(next.emailSource)) s.emailSource = next.emailSource;
  if (next.cliAdapter !== undefined && AI_ENGINE_ADAPTERS.includes(next.cliAdapter)) s.cliAdapter = next.cliAdapter;
  if (next.cliModel !== undefined) {
    s.cliModel = next.cliModel.trim().slice(0, 60);
    if (s.cliModel && !AI_ENGINE_CLI_MODELS.some((m) => m.id === s.cliModel)) s.cliModel = '';
  }
  if (next.cliEffort !== undefined) {
    s.cliEffort = next.cliEffort.trim().slice(0, 20);
    if (s.cliEffort && !AI_ENGINE_CLI_EFFORTS.includes(s.cliEffort)) s.cliEffort = '';
  }
  if (next.codexModel !== undefined) {
    s.codexModel = next.codexModel.trim().slice(0, 64);
    if (s.codexModel && !AI_ENGINE_CODEX_MODELS.some((m) => m.id === s.codexModel)
      && !AI_ENGINE_CODEX_MODEL_PATTERN.test(s.codexModel)) s.codexModel = current.codexModel;
  }
  if (next.codexEffort !== undefined) {
    s.codexEffort = next.codexEffort.trim().slice(0, 20);
    if (s.codexEffort && !AI_ENGINE_CODEX_EFFORTS.includes(s.codexEffort)) s.codexEffort = '';
  }
  if (next.museModel !== undefined) {
    s.museModel = next.museModel.trim().slice(0, 64);
    if (s.museModel && !AI_ENGINE_MUSE_MODELS.some((m) => m.id === s.museModel)
      && !AI_ENGINE_MUSE_MODEL_PATTERN.test(s.museModel)) s.museModel = current.museModel;
  }
  if (next.cliWorkspace !== undefined) s.cliWorkspace = String(next.cliWorkspace).trim().slice(0, 1000);
  if (next.cliTimeoutSeconds !== undefined) {
    const v = Number(next.cliTimeoutSeconds);
    s.cliTimeoutSeconds = Number.isFinite(v)
      ? Math.max(AI_ENGINE_CLI_TIMEOUT_MIN, Math.min(AI_ENGINE_CLI_TIMEOUT_MAX, Math.floor(v)))
      : AI_ENGINE_CLI_TIMEOUT_DEFAULT;
  }
  if (next.runnerId !== undefined) s.runnerId = String(next.runnerId).trim().slice(0, 80);
  return s;
}

function settingsPayload(req) {
  const settings = settingsFor(req);
  return {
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
  };
}

const routes = [
  ['GET', /^\/api\/ai\/health$/, () => ({ body: { status: 'ok', version: '0.1.0' } })],
  ['GET', /^\/api\/ai-engine\/settings$/, (ctx) => ({ body: settingsPayload(ctx.req) })],
  ['PUT', /^\/api\/ai-engine\/settings$/, (ctx) => {
    let body;
    try { body = JSON.parse(ctx.body || ''); } catch { return { status: 400, body: { message: '请求体不是合法 JSON', code: 'BAD_REQUEST' } }; }
    if (!body || typeof body !== 'object' || Array.isArray(body)) {
      return { status: 400, body: { message: '请求体必须是对象', code: 'BAD_REQUEST' } };
    }
    const teamId = String(ctx.req.headers['x-team-id'] || 'default');
    const next = sanitize(body, settingsFor(ctx.req));
    next.updatedAt = new Date().toISOString();
    teamSettings.set(teamId, next);
    return { body: { settings: next, canManage: true } };
  }],
  // 引擎作业轮询：存储未接，统一 404（与既有系统「作业不存在」同形状）。
  ['GET', /^\/api\/ai-engine\/jobs\/[^/]+$/, () => ({ status: 404, body: { message: '引擎作业不存在或无权访问' } })],
  // 骨架未覆盖的业务端点（引擎作业、背调、日报、历史）一律 501。
  ['POST', /^\/api\/ai-engine\/acquire$/, notImplemented],
  ['GET', /^\/api\/ai-engine\/acquire-history$/, notImplemented],
  ['POST', /^\/api\/ai-background-research$/, notImplemented],
  ['GET', /^\/api\/tender-daily\/latest$/, notImplemented],
  ['POST', /^\/api\/tender-daily\/run$/, notImplemented],
  ['POST', /^\/api\/ai\//, notImplemented],
  ['GET', /^\/api\/ai\//, notImplemented],
];

function notImplemented() {
  return { status: 501, body: { message: '该端点尚未实现（AI 引擎状态机未接入）', code: 'NOT_IMPLEMENTED' } };
}

function applyCors(req, res) {
  res.setHeader('Access-Control-Allow-Origin', req.headers.origin || '*');
  res.setHeader('Access-Control-Allow-Methods', 'GET, POST, PUT, OPTIONS');
  res.setHeader('Access-Control-Allow-Headers', 'Content-Type, X-Team-Id');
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
        const out = handler({ req, path, body: raw });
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
  res.end(JSON.stringify({ message: 'ai 插件没有这个路径', code: 'NOT_FOUND' }));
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
