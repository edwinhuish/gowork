// mcp 插件 · 集成控制面（对拍既有系统 integration control plane）
//
// 既有系统的「MCP」不是 stdio 子进程，而是集成控制面里的 native_mcp 连接器：
// 连接器 manifest 携带 streamable HTTP 型 MCP endpoint；工具经 discover → 审核
// → stableAlias 只读调用。本插件把控制面的**闭环形状**做出来（进程内 default
// 引擎沙箱，纯 JSON 业务，无外部网络出口）：
//
//   连接器
//   GET    /api/integrations/catalog                连接器目录（内置 + 私有）
//   POST   /api/integrations/connectors/private     注册私有连接器 → 202（status=review）
//   GET    /api/integrations/connectors/reviews     连接器审核列表 ?status=
//   POST   /api/integrations/connectors/{id}/review 审核私有连接器 {decision,note}
//   连接与工具
//   GET    /api/integrations/connections            连接列表（?teamId=）
//   GET    /api/integrations/connections/{id}       连接详情
//   POST   /api/integrations/connections            建连接 → 202（同步发现内置目录工具）
//   POST   /api/integrations/connections/{id}/refresh-tools   重发现（409 守卫对拍）
//   POST   /api/integrations/connections/{id}/disconnect      断开（工具全部 retired）
//   GET    /api/integrations/tools                  工具快照列表（?connectionId=）
//   POST   /api/integrations/tools/{id}/approve     审核通过（stableAlias/riskLevel/permissionCode）
//   POST   /api/integrations/tools/{id}/reject      审核拒绝 {note≤500}
//   POST   /api/integrations/tools/{id}/test        试调用（仅 active 工具，同步回声）
//   RPC（保持骨架期形状，工具表改为控制面 approved 工具）
//   POST   /api/integrations/rpc                    JSON-RPC tools/list、tools/call
//
// 状态机与语义对拍（详见 AGENTS.md 插件一节）：
//   - 工具状态 discovered → pending_review → active | rejected；重发现 schema 变化
//     时 active → quarantined、其余 → retired；连接断开时全部 retired；
//   - 发现语义：原始实现是 BullMQ 异步入队，HTTP 侧只回 discovering 态连接；本插件
//     无队列设施，改为**进程内同步发现**：内置 fake-mcp 目录工具直接落快照
//     （pending_review），连接建完即 pending_review 态；私有连接器携带真实 MCP
//     endpoint 的发现需要出站 HTTP（进程内引擎沙箱无网络出口），仍 501；
//   - 审核：approve 必填 stableAlias（^[a-z][a-z0-9._:-]{2,119}$）、riskLevel 0-5、
//     permissionCode；R≥4 强制 approvalPolicy=always（写入 review）；reject 清
//     stableAlias；pending 清零且有 active 时连接 pending_review → active（对拍）；
//   - 权限：读 integration.read、管理 integration.manage（X-Iam-Permissions，
//     宿主身份透传下发）；未登录（无头）按无权限处理。
//
// 存储：进程内 Map 即写即读 + 整库 JSON 经 storage.write（键 mcp_control_plane）写穿落
// 宿主 app_settings，启动期 storage.read 回填（同 whatsapp 写穿模式；64KB 上限，尽力落库）。
//
// 仍欠账：真实 MCP 协议客户端（tools/list、tools/call、SSE）、OAuth 型连接器授权
// 闭环、调用记录/审批流（R≥4 always 的执行审批）、用量与 webhook 事件。

import { definePlugin } from '@edwinhuish/gowork-plugin-sdk';
import type { Context, Response, Middleware, PluginApp, LifecycleContext } from '@edwinhuish/gowork-plugin-sdk';

// ---------------------------------------------------------------------------
// 数据形状（对拍 integration-types.ts 的子集；id 前缀沿用原始口径）
// ---------------------------------------------------------------------------
type ConnectorType = 'native_mcp' | 'official_api' | 'webhook' | 'internal';
type ConnectorStatus = 'draft' | 'review' | 'active' | 'disabled' | 'deprecated';

interface Connector {
  id: string; // icn_system_<code> / icn_private_<n>
  code: string;
  name: string;
  description: string;
  connectorType: ConnectorType;
  trustLevel: 'system' | 'certified' | 'private';
  status: ConnectorStatus;
  source: 'builtin' | 'private';
  endpoint: string; // 真实 MCP endpoint（内置目录为空 = 无出站）
  manifest: Record<string, unknown>;
  reviewNote: string;
  createdAt: string;
}

type ConnStatus = 'discovering' | 'pending_review' | 'active' | 'paused' | 'disconnected';

interface Connection {
  id: string; // icon_<n>
  connectorId: string;
  connectorCode: string;
  teamId: string;
  scope: 'personal' | 'team' | 'platform';
  displayName: string;
  status: ConnStatus;
  serverInfo: string;
  createdAt: string;
  updatedAt: string;
}

type ToolStatus = 'discovered' | 'pending_review' | 'active' | 'quarantined' | 'rejected' | 'retired';

interface ToolSnapshot {
  id: string; // its_<n>
  connectionId: string;
  remoteName: string;
  stableAlias: string;
  displayName: string;
  description: string;
  riskLevel: number;
  status: ToolStatus;
  permissionCode: string;
  approvalPolicy: '' | 'always';
  schemaHash: string;
  discoveredAt: string;
  reviewedAt: string;
  reviewNote: string;
}

// ---------------------------------------------------------------------------
// 存储：进程内 Map + storage 写穿（能力命名空间见 plugin-dev-guide.md「能力命名空间」节）
// ---------------------------------------------------------------------------
const KV_KEY = 'mcp_control_plane';

interface Store {
  connectors: Connector[];
  connections: Connection[];
  tools: ToolSnapshot[];
  seq: number;
}

const store: Store = { connectors: [], connections: [], tools: [], seq: 0 };

let kvAvailable = false;
type StoreLogger = { warn(msg: string, ...meta: unknown[]): void };
let storeLogger: StoreLogger | null = null;
// setup 里回填的插件应用引用（persistStore 经它调 storage.write）。
let appRef: PluginApp;

function serializeStore(): string {
  return JSON.stringify(store);
}

/** 写穿：缓存已改，异步落库（尽力而为）。 */
function persistStore(): void {
  if (!kvAvailable) return;
  const payload = serializeStore();
  appRef.storage.write(KV_KEY, payload).catch((err: unknown) => {
    if (storeLogger) storeLogger.warn('mcp 控制面落库失败（进程内缓存仍生效）', String(err));
  });
}

/** 启动期回填：宿主存储有落库值则重建缓存。 */
async function hydrateStore(lctx: LifecycleContext): Promise<void> {
  try {
    const { value } = await lctx.storage.read(KV_KEY);
    const stored = JSON.parse(value) as Partial<Store>;
    store.connectors = stored.connectors || [];
    store.connections = stored.connections || [];
    store.tools = stored.tools || [];
    store.seq = stored.seq || 0;
    kvAvailable = true;
  } catch (err) {
    // 404（首次部署无落库值）也算存储可用——后续 storage.write 照常写穿。
    if (err instanceof Error && /\b404\b|NOT_FOUND/i.test(err.message)) kvAvailable = true;
    else if (storeLogger) storeLogger.warn('mcp 控制面回填失败（storage 可能不可用）', String(err));
  }
}

function nextId(prefix: string): string {
  store.seq += 1;
  return `${prefix}_${store.seq}`;
}

// 内置目录连接器（对拍 connector-catalog.ts 的 fake-mcp 项）。
const BUILTIN_FAKE_MCP: Connector = {
  id: 'icn_system_fake-mcp',
  code: 'fake-mcp',
  name: 'Fake MCP 测试连接',
  description: '内置测试连接器：目录工具 + 回声调用，验证发现/审核/调用闭环',
  connectorType: 'native_mcp',
  trustLevel: 'system',
  status: 'active',
  source: 'builtin',
  endpoint: '',
  manifest: { transport: 'streamable-http', catalogTools: ['company.lookup', 'schema.version'] },
  reviewNote: '',
  createdAt: ''
};

// 内置目录工具（discover 种子；对拍 fake-mcp-server.ts 的只读工具）。
const CATALOG_SEED_TOOLS = [
  {
    remoteName: 'company.lookup',
    displayName: '公司资料查询',
    description: '按公司名查询公开资料（只读，返回 source 与 observedAt 证据字段）',
    riskLevel: 2
  },
  {
    remoteName: 'schema.version',
    displayName: 'Schema 版本查询',
    description: '返回目录 schema 版本（只读）',
    riskLevel: 0
  }
];

function ensureBuiltin(): void {
  if (!store.connectors.some((c) => c.id === BUILTIN_FAKE_MCP.id)) {
    store.connectors.unshift({ ...BUILTIN_FAKE_MCP, createdAt: new Date().toISOString() });
  }
}

// ---------------------------------------------------------------------------
// 工具函数
// ---------------------------------------------------------------------------
function now(): string {
  return new Date().toISOString();
}

function hashOf(s: string): string {
  // 轻量 schema 指纹（骨架口径：长度 + 首尾字符；真实实现为内容 hash）。
  return `h${s.length}_${s.slice(0, 8)}_${s.slice(-8)}`;
}

function notImplemented(): Record<string, unknown> {
  return { message: '该端点尚未实现（真实 MCP 协议 / OAuth 授权未接入）', code: 'NOT_IMPLEMENTED' };
}

function fail404(): Record<string, unknown> {
  return { message: 'mcp 插件没有这个路径', code: 'NOT_FOUND' };
}

function badRequest(message: string, code = 'INTEGRATION_INPUT_INVALID'): Record<string, unknown> {
  return { message, code };
}

function forbidden(): Record<string, unknown> {
  return { message: '没有执行该操作的权限', code: 'FORBIDDEN' };
}

function permsOf(ctx: Context): string[] {
  return String(ctx.req.header('x-iam-permissions') || '')
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean);
}

function canRead(ctx: Context): boolean {
  const perms = permsOf(ctx);
  return perms.includes('integration.read') || perms.includes('integration.manage');
}

function canManage(ctx: Context): boolean {
  return permsOf(ctx).includes('integration.manage');
}

function findConnector(id: string): Connector | undefined {
  return store.connectors.find((c) => c.id === id);
}

function findConnection(id: string): Connection | undefined {
  return store.connections.find((c) => c.id === id);
}

function findTool(id: string): ToolSnapshot | undefined {
  return store.tools.find((t) => t.id === id);
}

/** 连接的可见性：平台身份（x-team-id 缺省 default）见全部，其余只见本团队。 */
function connectionVisible(conn: Connection, ctx: Context): boolean {
  const teamId = String(ctx.req.header('x-team-id') || 'default');
  return teamId === 'default' || conn.teamId === teamId;
}

/** 工具快照的对外形状（对拍 ToolSnapshot 字段子集）。 */
function publicTool(t: ToolSnapshot): Record<string, unknown> {
  return {
    id: t.id,
    connectionId: t.connectionId,
    remoteName: t.remoteName,
    stableAlias: t.stableAlias,
    displayName: t.displayName,
    description: t.description,
    riskLevel: t.riskLevel,
    status: t.status,
    permissionCode: t.permissionCode,
    approvalPolicy: t.approvalPolicy,
    discoveredAt: t.discoveredAt,
    reviewedAt: t.reviewedAt,
    reviewNote: t.reviewNote
  };
}

/** 审核后的收尾：pending 清零且有 active 时连接 pending_review → active。 */
function settleConnection(conn: Connection): void {
  const tools = store.tools.filter((t) => t.connectionId === conn.id);
  const pending = tools.filter((t) => t.status === 'pending_review').length;
  const active = tools.filter((t) => t.status === 'active').length;
  if (pending === 0 && active > 0 && conn.status === 'pending_review') {
    conn.status = 'active';
    conn.updatedAt = now();
  }
}

// ---------------------------------------------------------------------------
// 同步发现（骨架口径：内置目录种子；真实 endpoint 出站发现仍 501）
// ---------------------------------------------------------------------------
function discoverBuiltin(conn: Connection): void {
  for (const seed of CATALOG_SEED_TOOLS) {
    const schemaHash = hashOf(seed.remoteName + seed.description);
    const existing = store.tools.find(
      (t) => t.connectionId === conn.id && t.remoteName === seed.remoteName && t.schemaHash === schemaHash);
    if (existing) {
      // 已发现且 schema 未变：新发现（initial）不动 active/rejected 工具。
      continue;
    }
    store.tools.push({
      id: nextId('its'),
      connectionId: conn.id,
      remoteName: seed.remoteName,
      stableAlias: '',
      displayName: seed.displayName,
      description: seed.description,
      riskLevel: seed.riskLevel,
      status: 'pending_review',
      permissionCode: '',
      approvalPolicy: '',
      schemaHash,
      discoveredAt: now(),
      reviewedAt: '',
      reviewNote: ''
    });
  }
  conn.status = 'pending_review';
  conn.serverInfo = 'fake-mcp://catalog (builtin seed)';
  conn.updatedAt = now();
}

// ---------------------------------------------------------------------------
// 路由
// ---------------------------------------------------------------------------
/** 把 mcp 插件的全部路由、中间件与兜底注册到根路由器上（ctx 模型）。 */
function registerRoutes(app: PluginApp): void {
  const r = app.router;

  // OPTIONS 预检短路（204 + CORS 头）。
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

  // CORS 后置改写。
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

  r.get('/api/integrations/health', (ctx) => ctx.json({
    status: 'ok', version: '0.1.0', mode: 'control-plane-skeleton', persisted: kvAvailable
  }));

  // ---- 连接器 ----
  r.get('/api/integrations/catalog', (ctx) => {
    if (!canRead(ctx)) return ctx.status(403).json(forbidden());
    return ctx.json({
      connectors: store.connectors.map((c) => ({
        id: c.id, code: c.code, name: c.name, description: c.description,
        connectorType: c.connectorType, trustLevel: c.trustLevel, status: c.status,
        source: c.source, available: c.status === 'active'
      }))
    });
  });

  r.post('/api/integrations/connectors/private', (ctx) => {
    if (!canManage(ctx)) return ctx.status(403).json(forbidden());
    const body = (ctx.req.json() || {}) as Record<string, unknown>;
    const code = String(body.code || '').trim();
    const name = String(body.name || '').trim();
    if (!/^[a-z][a-z0-9-]{1,63}$/.test(code)) {
      return ctx.status(400).json(badRequest('连接器编码必须是 2-64 位小写字母/数字/连字符，且以字母开头'));
    }
    if (!name) return ctx.status(400).json(badRequest('连接器名称不能为空'));
    if (store.connectors.some((c) => c.code === code)) {
      return ctx.status(409).json({ message: '连接器编码已被占用', code: 'CONNECTOR_DUPLICATE' });
    }
    const connector: Connector = {
      id: nextId('icn_private'),
      code, name,
      description: String(body.description || ''),
      connectorType: 'native_mcp',
      trustLevel: 'private',
      status: 'review',
      source: 'private',
      endpoint: String((body.manifest as Record<string, unknown> | undefined)?.endpoint || ''),
      manifest: (body.manifest && typeof body.manifest === 'object' && !Array.isArray(body.manifest))
        ? body.manifest as Record<string, unknown> : {},
      reviewNote: '',
      createdAt: now()
    };
    store.connectors.push(connector);
    persistStore();
    return ctx.status(202).json({ requestId: `req_${Date.now()}`, connector: { id: connector.id, code, status: connector.status } });
  });

  r.get('/api/integrations/connectors/reviews', (ctx) => {
    if (!canRead(ctx)) return ctx.status(403).json(forbidden());
    const status = String(ctx.req.query('status') || 'review');
    const items = store.connectors
      .filter((c) => c.source === 'private' && (status === 'all' || c.status === status))
      .map((c) => ({ id: c.id, code: c.code, name: c.name, status: c.status, reviewNote: c.reviewNote, createdAt: c.createdAt }));
    return ctx.json({ reviews: items });
  });

  r.post('/api/integrations/connectors/{id}/review', (ctx) => {
    if (!canManage(ctx)) return ctx.status(403).json(forbidden());
    const connector = findConnector(ctx.req.param('id') || '');
    if (!connector || connector.source !== 'private') {
      return ctx.status(404).json({ message: '连接器不存在或不可审核', code: 'NOT_FOUND' });
    }
    const body = (ctx.req.json() || {}) as Record<string, unknown>;
    const decision = String(body.decision || '');
    if (decision !== 'approved' && decision !== 'rejected') {
      return ctx.status(400).json(badRequest('decision 必须是 approved 或 rejected'));
    }
    connector.status = decision === 'approved' ? 'active' : 'disabled';
    connector.reviewNote = String(body.note || '').slice(0, 500);
    persistStore();
    return ctx.status(202).json({ requestId: `req_${Date.now()}`, connector: { id: connector.id, status: connector.status } });
  });

  // ---- 连接 ----
  r.get('/api/integrations/connections', (ctx) => {
    if (!canRead(ctx)) return ctx.status(403).json(forbidden());
    const teamId = String(ctx.req.query('teamId') || '');
    const items = store.connections
      .filter((c) => connectionVisible(c, ctx) && (!teamId || c.teamId === teamId))
      .map((c) => ({ ...c }));
    return ctx.json({ connections: items });
  });

  r.get('/api/integrations/connections/{id}', (ctx) => {
    if (!canRead(ctx)) return ctx.status(403).json(forbidden());
    const conn = findConnection(ctx.req.param('id') || '');
    if (!conn || !connectionVisible(conn, ctx)) {
      return ctx.status(404).json({ message: '连接不存在或无权访问', code: 'NOT_FOUND' });
    }
    return ctx.json({ connection: conn });
  });

  r.post('/api/integrations/connections', (ctx) => {
    if (!canRead(ctx)) return ctx.status(403).json(forbidden());
    const body = (ctx.req.json() || {}) as Record<string, unknown>;
    const connector = findConnector(String(body.connectorId || ''));
    if (!connector || connector.status !== 'active') {
      return ctx.status(400).json(badRequest('连接器不存在或未启用'));
    }
    const scope = String(body.scope || 'team');
    if (scope !== 'personal' && scope !== 'team' && scope !== 'platform') {
      return ctx.status(400).json(badRequest('scope 必须是 personal、team 或 platform'));
    }
    const displayName = String(body.displayName || connector.name).trim();
    if (!displayName) return ctx.status(400).json(badRequest('连接名称不能为空'));
    const teamId = String(ctx.req.header('x-team-id') || 'default');
    const conn: Connection = {
      id: nextId('icon'),
      connectorId: connector.id,
      connectorCode: connector.code,
      teamId: scope === 'platform' ? 'default' : teamId,
      scope: scope as Connection['scope'],
      displayName,
      status: 'discovering',
      serverInfo: '',
      createdAt: now(),
      updatedAt: now()
    };
    store.connections.push(conn);
    if (connector.endpoint) {
      // 真实 MCP endpoint 的发现需要出站 HTTP（沙箱无网络出口）：连接落库为
      // discovering，工具发现留给宿主侧的队列设施（欠账见文件头）。
      persistStore();
      return ctx.status(501).json(notImplemented());
    }
    // 内置目录：进程内同步发现（原始实现为 BullMQ 异步入队 + discovering 态，
    // 这里做完即 pending_review，HTTP 形状仍 202）。
    discoverBuiltin(conn);
    persistStore();
    return ctx.status(202).json({ requestId: `req_${Date.now()}`, connection: conn });
  });

  r.post('/api/integrations/connections/{id}/refresh-tools', (ctx) => {
    if (!canRead(ctx)) return ctx.status(403).json(forbidden());
    const conn = findConnection(ctx.req.param('id') || '');
    if (!conn || !connectionVisible(conn, ctx)) {
      return ctx.status(404).json({ message: '连接不存在或无权访问', code: 'NOT_FOUND' });
    }
    if (conn.status !== 'active' && conn.status !== 'paused' && conn.status !== 'pending_review') {
      return ctx.status(409).json({ message: '当前连接不能刷新工具', code: 'INTEGRATION_CONNECTION_STATE' });
    }
    if (findConnector(conn.connectorId)?.endpoint) {
      return ctx.status(501).json(notImplemented());
    }
    // 重发现（refresh 口径）：schema 变化时 active → quarantined、其余 → retired；
    // 新 (remote_name, schema_hash) 落 pending_review（对拍 applyDiscovery）。
    const before = store.tools.filter((t) => t.connectionId === conn.id);
    for (const t of before) t.status = t.status === 'active' ? 'quarantined' : 'retired';
    discoverBuiltin(conn);
    persistStore();
    return ctx.status(202).json({ requestId: `req_${Date.now()}`, connection: conn });
  });

  r.post('/api/integrations/connections/{id}/disconnect', (ctx) => {
    if (!canRead(ctx)) return ctx.status(403).json(forbidden());
    const conn = findConnection(ctx.req.param('id') || '');
    if (!conn || !connectionVisible(conn, ctx)) {
      return ctx.status(404).json({ message: '连接不存在或无权访问', code: 'NOT_FOUND' });
    }
    if (conn.status === 'disconnected') {
      return ctx.status(409).json({ message: '连接已断开', code: 'INTEGRATION_CONNECTION_STATE' });
    }
    conn.status = 'disconnected';
    conn.updatedAt = now();
    for (const t of store.tools) {
      if (t.connectionId === conn.id) t.status = 'retired';
    }
    persistStore();
    return ctx.status(202).json({ requestId: `req_${Date.now()}`, connection: conn });
  });

  // ---- 工具 ----
  r.get('/api/integrations/tools', (ctx) => {
    if (!canRead(ctx)) return ctx.status(403).json(forbidden());
    const connectionId = String(ctx.req.query('connectionId') || '');
    const visible = new Set(
      store.connections.filter((c) => connectionVisible(c, ctx)).map((c) => c.id));
    const items = store.tools
      .filter((t) => visible.has(t.connectionId) && (!connectionId || t.connectionId === connectionId))
      .map(publicTool);
    return ctx.json({ tools: items });
  });

  const ALIAS_RE = /^[a-z][a-z0-9._:-]{2,119}$/;

  r.post('/api/integrations/tools/{id}/approve', (ctx) => {
    if (!canManage(ctx)) return ctx.status(403).json(forbidden());
    const tool = findTool(ctx.req.param('id') || '');
    const conn = tool ? findConnection(tool.connectionId) : undefined;
    if (!tool || !conn) return ctx.status(404).json({ message: '工具不存在', code: 'NOT_FOUND' });
    if (tool.status !== 'pending_review' && tool.status !== 'rejected') {
      return ctx.status(409).json({ message: '工具不在待审核状态', code: 'INTEGRATION_TOOL_STATE' });
    }
    const body = (ctx.req.json() || {}) as Record<string, unknown>;
    const stableAlias = String(body.stableAlias || '').trim();
    if (!ALIAS_RE.test(stableAlias)) {
      return ctx.status(400).json(badRequest('stableAlias 必须匹配 ^[a-z][a-z0-9._:-]{2,119}$'));
    }
    if (store.tools.some((t) => t.id !== tool.id && t.stableAlias === stableAlias && t.status === 'active')) {
      return ctx.status(409).json({ message: 'stableAlias 已被其他 active 工具占用', code: 'ALIAS_DUPLICATE' });
    }
    const riskLevel = Number(body.riskLevel);
    if (!Number.isInteger(riskLevel) || riskLevel < 0 || riskLevel > 5) {
      return ctx.status(400).json(badRequest('riskLevel 必须是 0-5 的整数'));
    }
    const permissionCode = String(body.permissionCode || '').trim();
    if (!permissionCode) return ctx.status(400).json(badRequest('permissionCode 不能为空'));
    // R≥4 强制 always（对拍原始 reviewSchema 校验）。
    let approvalPolicy: ToolSnapshot['approvalPolicy'] = '';
    const requested = String(body.approvalPolicy || '');
    if (requested === 'always' || riskLevel >= 4) approvalPolicy = 'always';

    tool.stableAlias = stableAlias;
    tool.riskLevel = riskLevel;
    tool.permissionCode = permissionCode;
    tool.approvalPolicy = approvalPolicy;
    tool.status = 'active';
    tool.reviewedAt = now();
    tool.reviewNote = String(body.note || '').slice(0, 500);
    settleConnection(conn);
    persistStore();
    return ctx.status(202).json({ requestId: `req_${Date.now()}`, tool: publicTool(tool) });
  });

  r.post('/api/integrations/tools/{id}/reject', (ctx) => {
    if (!canManage(ctx)) return ctx.status(403).json(forbidden());
    const tool = findTool(ctx.req.param('id') || '');
    const conn = tool ? findConnection(tool.connectionId) : undefined;
    if (!tool || !conn) return ctx.status(404).json({ message: '工具不存在', code: 'NOT_FOUND' });
    if (tool.status !== 'pending_review') {
      return ctx.status(409).json({ message: '工具不在待审核状态', code: 'INTEGRATION_TOOL_STATE' });
    }
    const body = (ctx.req.json() || {}) as Record<string, unknown>;
    const note = String(body.note || '');
    if (note.length > 500) return ctx.status(400).json(badRequest('note 不能超过 500 字'));
    tool.status = 'rejected';
    tool.stableAlias = '';
    tool.reviewedAt = now();
    tool.reviewNote = note;
    settleConnection(conn);
    persistStore();
    return ctx.status(202).json({ requestId: `req_${Date.now()}`, tool: publicTool(tool) });
  });

  r.post('/api/integrations/tools/{id}/test', (ctx) => {
    if (!canManage(ctx)) return ctx.status(403).json(forbidden());
    const tool = findTool(ctx.req.param('id') || '');
    if (!tool) return ctx.status(404).json({ message: '工具不存在', code: 'NOT_FOUND' });
    if (tool.status !== 'active') {
      return ctx.status(404).json({ message: '工具不存在、未审核或连接不可用', code: 'INTEGRATION_TOOL_NOT_APPROVED' });
    }
    // 试调用（骨架口径）：内置目录工具同步回声；真实端点 501。
    if (findConnection(tool.connectionId)?.connectorCode !== 'fake-mcp') {
      return ctx.status(501).json(notImplemented());
    }
    return ctx.status(202).json({
      requestId: `req_${Date.now()}`,
      result: {
        content: [{ type: 'text', text: JSON.stringify({
          source: `fake-mcp://${tool.remoteName}`,
          observedAt: now(),
          echo: '试调用成功（内置目录工具无外部副作用）'
        }) }],
        isError: false
      }
    });
  });

  // ---- JSON-RPC（形状沿用骨架期；工具表改为控制面 approved 工具）----
  function rpcErrorBody(id: unknown, code: number, message: string) {
    return { jsonrpc: '2.0', id, error: { code, message } };
  }

  const rpc = (ctx: Context): Response => {
    const msg = ctx.req.json();
    if (!msg || typeof msg !== 'object' || Array.isArray(msg)) {
      return ctx.json(rpcErrorBody(null, -32600, 'Invalid Request'));
    }
    const m = msg as Record<string, unknown>;
    if (m.jsonrpc !== '2.0' || typeof m.method !== 'string' || m.id === undefined) {
      return ctx.json(rpcErrorBody(m.id ?? null, -32600, 'Invalid Request'));
    }
    if (m.method === 'tools/list') {
      // 只列 active 且 stableAlias 非空的工具（对拍 agentToolCatalog 口径）。
      const tools = store.tools
        .filter((t) => t.status === 'active' && t.stableAlias)
        .map((t) => ({
          name: t.stableAlias,
          remoteName: t.remoteName,
          displayName: t.displayName,
          description: t.description,
          riskLevel: t.riskLevel,
          permissionCode: t.permissionCode,
          approvalRequired: t.approvalPolicy === 'always'
        }));
      return ctx.json({ jsonrpc: '2.0', id: m.id, result: { tools } });
    }
    if (m.method === 'tools/call') {
      const params = (m.params && typeof m.params === 'object' && !Array.isArray(m.params))
        ? (m.params as Record<string, unknown>) : null;
      const name = params ? String(params.name || '') : '';
      const tool = store.tools.find((t) => (t.stableAlias === name || t.remoteName === name) && t.status === 'active');
      if (!tool) {
        return ctx.json(rpcErrorBody(m.id, -32602, `工具未批准或不存在: ${name || '(缺 name)'}`));
      }
      const args = (params!.arguments && typeof params!.arguments === 'object' && !Array.isArray(params!.arguments))
        ? (params!.arguments as Record<string, unknown>) : {};
      if (tool.approvalPolicy === 'always') {
        // R≥4 / always：执行前需要审批（原始走 /approvals；骨架期直接拒绝并提示）。
        return ctx.json(rpcErrorBody(m.id, -32602, '该工具的调用需要先走执行审批（执行审批流未接入）'));
      }
      if (tool.remoteName === 'schema.version') {
        return ctx.json({
          jsonrpc: '2.0', id: m.id,
          result: {
            content: [{ type: 'text', text: JSON.stringify({
              source: 'fake-mcp://schema.version', observedAt: now(), version: 'skeleton-0.1.0'
            }) }],
            isError: false
          }
        });
      }
      // 其余内置工具按回声处理（无外部副作用）。
      return ctx.json({
        jsonrpc: '2.0', id: m.id,
        result: {
          content: [{ type: 'text', text: JSON.stringify({
            source: `fake-mcp://${tool.remoteName}`, observedAt: now(), arguments: args
          }) }],
          isError: false
        }
      });
    }
    return ctx.json(rpcErrorBody(m.id, -32601, 'Method not found'));
  };
  r.post('/api/integrations/rpc', rpc);

  // 其余端点 501（OAuth / 审批流 / 用量 / webhook 事件等欠账，见文件头）。
  r.post('/api/integrations/{rest}', (ctx) => ctx.status(501).json(notImplemented()));
  r.get('/api/integrations/{rest}', (ctx) => ctx.status(501).json(notImplemented()));
  r.get('/api/mcp/health', (ctx) => ctx.json({ status: 'ok', version: '0.1.0', mode: 'control-plane-skeleton' }));

  r.fallback((ctx) => ctx.status(404).json(fail404()));
}

export default definePlugin({
  name: 'mcp',
  version: '0.2.0',
  // bridge 守门：控制面持久化走宿主 storage 能力（app_settings）。
  permissions: ['action:call:storage'],

  setup(app) {
    appRef = app;
    storeLogger = console as unknown as StoreLogger;
    app.on('start', (lctx: LifecycleContext) => {
      void hydrateStore(lctx).then(() => {
        ensureBuiltin();
        persistStore();
        console.info('[mcp] control plane started (storage persisted: ' + kvAvailable + ')');
      });
    });
    app.on('stop', () => {
      // 无长驻资源需要清理
    });
    registerRoutes(app);
  },
});
