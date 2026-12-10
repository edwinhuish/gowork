// documents 插件 · 骨架版（E5）
//
// 对拍基准（既有系统 /tmp/deploy-hoisted/src/routes/trade-documents.ts 与
// advanced-document-templates.ts，调研结论见 AGENTS.md 插件一节）：
//   贸易单据域共 39 条端点：导入分析（analyze / analyze-ocr / confirm）、单据 CRUD 与
//   审批流（submit-approval / approve / reject）、转换与导出（convert / export /
//   export-xlsx / preview-xlsx / customs-documents/export）、单据资产（letterheads /
//   stamps / signatures / upload）、团队默认配置（document-defaults）与模板目录
//   （trade-document-templates）。全部挂在业务库（getStore）与 Excel 渲染器上。
//
// 形态选择：default runtime（宿主内嵌 goja 引擎，ctx 统一上下文模型）。
// 理由：审批状态机与 xlsx XML 级 Excel 渲染都是纯计算逻辑，goja 沙箱完全能承载
// （同目录 ai 插件的引擎作业状态机同形）；进程内 Map 状态跨请求常驻，无需独立进程。
// 只有当未来引入真实二进制资产处理（如图片 stamp 的图像库）或 Node 专用依赖时，
// 才值得升级 nodejs runtime（显式豁免，docs/plugin-dev.md 第 3 节）。
//
// 骨架已实现（形状对拍，渲染与存储未接）：
//   GET /api/documents/health        健康检查
//   GET /api/trade-document-templates 内置模板目录：7 份内置模板的清单字段
//                                    （id/name/category/description/fileName/
//                                    recommendedTypes/maxItems/dynamicItems/
//                                    compatibility/warnings/assetCapabilities）
//                                    与既有系统逐字段一致
//   GET /api/document-defaults       团队默认配置：出厂默认全量返回（profile + canManage）
//   PUT /api/document-defaults       校验（资产 ID 允许、字段形状）后内存态保存
// 其余端点 501 + {message, code}，让前端按统一错误形状识别「未实现」。
//
// 骨架欠账（见 AGENTS.md 插件一节）：
//   - Excel 渲染器（xlsx XML 级操作 + 7 份内置模板 build 函数）未接入；
//   - 业务库（单据 / 资产 / 审批状态存储）未接，需经 bridge 调宿主动作；
//   - 导入分析与 OCR、报关导出、Excel 导入导出未实现；
//   - 权限（system.settings.manage）依赖宿主透传用户身份，宿主侧未开放。

import { definePlugin } from '@edwinhuish/gowork-plugin-sdk';
import type { Response, Middleware, PluginApp, Context } from '@edwinhuish/gowork-plugin-sdk';

// ---- 内置模板目录（对拍 advanced-document-templates.ts INTERNAL_TEMPLATES 的公开字段）----
const TEMPLATE_TYPES_ALL = ['PI', 'CI', 'PO', 'CUSTOMS', 'PL', 'CONTRACT', 'QUOTATION', 'COO', 'SHIPPING'];
const INTERNAL_TEMPLATES = [
  {
    id: 'universal-trade-document',
    name: '通用动态单据 Excel',
    category: 'sales',
    description: '适用于导入、转换和手工创建的所有单据，直接使用当前单据数据并动态扩展商品明细。',
    fileName: 'Trade-Document.xlsx',
    recommendedTypes: TEMPLATE_TYPES_ALL,
    maxItems: 80,
    dynamicItems: false,
    compatibility: 'full',
    warnings: ['预览、修改和正式导出使用同一份已保存数据', '报关专属字段仍需在正式申报前人工复核'],
    assetCapabilities: ['letterhead', 'productImages', 'stamp', 'signature']
  },
  {
    id: 'packing-list-sample',
    name: '样品订单装箱单',
    category: 'shipping',
    description: '紫色标题带、包装汇总与动态商品明细，适合样品及批量发货。',
    fileName: 'Packing-List.xlsx',
    recommendedTypes: ['PL', 'SHIPPING'],
    maxItems: 80,
    dynamicItems: true,
    compatibility: 'full',
    warnings: ['支持抬头、产品示例图和盖章', '商品明细、合计与打印区域自动扩展'],
    assetCapabilities: ['letterhead', 'productImages', 'stamp', 'signature']
  },
  {
    id: 'proforma-invoice-dual-currency',
    name: '形式发票（美元 / 欧元）',
    category: 'sales',
    description: '保留美元和欧元两个工作表，自动填充客户、条款、银行信息并动态扩展商品明细。',
    fileName: 'Proforma-Invoice.xlsx',
    recommendedTypes: ['PI', 'CI'],
    maxItems: 80,
    dynamicItems: false,
    compatibility: 'full',
    warnings: ['支持抬头、产品示例图和盖章'],
    assetCapabilities: ['letterhead', 'productImages', 'stamp', 'signature']
  },
  {
    id: 'proforma-invoice-variable-base',
    name: '形式发票变量模板',
    category: 'sales',
    description: '由原始 PI 复制的独立变量模板，按 {{变量}} 填充客户、条款和动态商品明细。',
    fileName: 'Proforma-Invoice-Variable.xlsx',
    recommendedTypes: ['PI', 'CI'],
    maxItems: 80,
    dynamicItems: false,
    compatibility: 'full',
    warnings: ['支持抬头、产品示例图、盖章和动态明细', '变量基础模板独立维护，不影响原始 PI 模板'],
    assetCapabilities: ['letterhead', 'productImages', 'stamp', 'signature']
  },
  {
    id: 'quotation-blue',
    name: '专业蓝色报价单',
    category: 'sales',
    description: '深蓝商务报价版式，支持最多 11 项商品及金额公式。',
    fileName: 'Quotation.xlsx',
    recommendedTypes: ['QUOTATION', 'PI'],
    maxItems: 11,
    dynamicItems: false,
    compatibility: 'full',
    warnings: ['支持抬头、产品示例图和盖章', '内部核价辅助列已清空'],
    assetCapabilities: ['letterhead', 'productImages', 'stamp', 'signature']
  },
  {
    id: 'supplier-work-order-zh',
    name: '供应商加工任务单',
    category: 'procurement',
    description: '中文生产协同模板，包含加工重点、生产确认、质检及包装要求。',
    fileName: 'Supplier-Work-Order.xlsx',
    recommendedTypes: ['CONTRACT'],
    maxItems: 8,
    dynamicItems: false,
    compatibility: 'partial',
    warnings: ['支持抬头、产品示例图和盖章', '当前 CRM 尚无图纸版本、材料和表面处理专用字段'],
    assetCapabilities: ['letterhead', 'productImages', 'stamp', 'signature']
  },
  {
    id: 'purchase-contract-blue-gray',
    name: '专业蓝灰采购合同',
    category: 'procurement',
    description: '包含物料明细、交付、质量、保密和签章条款的采购合同。',
    fileName: 'Purchase-Contract.xlsx',
    recommendedTypes: ['CONTRACT'],
    maxItems: 10,
    dynamicItems: false,
    compatibility: 'partial',
    warnings: ['支持抬头和盖章；原模板无商品图片栏', '正式签署前需人工复核合同条款'],
    assetCapabilities: ['letterhead', 'stamp', 'signature']
  }
];

// ---- 团队默认配置（对拍 defaultDocumentProfile / documentDefaultProfileForTeam）----
// 骨架期单团队内存态；键名与既有系统 DocumentDefaultProfile 一致。
const teamProfiles = new Map();

function defaultProfile() {
  return {
    teamId: '',
    seller: '',
    brandMarkText: '',
    sellerAddress: '',
    sellerContact: '',
    sellerPhone: '',
    sellerEmail: '',
    sellerWebsite: '',
    sellerTaxNo: '',
    bankInfo: '',
    currency: 'USD',
    incoterm: 'DAP',
    paymentTerm: 'T/T 100% in advance',
    shippingMethod: 'Sea freight',
    portLoading: '',
    validityDays: 0,
    notes: '',
    language: 'EN',
    templateStyle: 'rose',
    letterheadId: '',
    stampId: '',
    signatureId: '',
    includeProductImages: false,
    updatedBy: '',
    updatedAt: ''
  };
}

function profileFor(ctx: Context) {
  const teamId = String(ctx.req.header('x-team-id') || 'default');
  if (!teamProfiles.has(teamId)) teamProfiles.set(teamId, defaultProfile());
  const profile = teamProfiles.get(teamId);
  // updatedBy 记操作人（宿主身份透传，见 registerRoutes 里的 canManage 注释）。
  const operator = String(ctx.req.header('x-user-name') || ctx.req.header('x-user-id') || '');
  if (operator) profile.updatedBy = operator;
  return profile;
}

// ---- 字段上限对拍 documentDefaultProfileSchema（z.string().trim().max(N)）----
const PROFILE_STR_LIMITS: Record<string, number> = {
  seller: 240, brandMarkText: 8, sellerAddress: 4000, sellerContact: 200, sellerPhone: 120,
  sellerEmail: 180, sellerWebsite: 500, sellerTaxNo: 160, bankInfo: 8000, portLoading: 120,
  notes: 8000, letterheadId: 64, stampId: 64, signatureId: 64
};
const LANGUAGES = ['EN', 'ES', 'RU', 'AR', 'ZH'];
const TEMPLATE_STYLES = ['executive', 'classic', 'compact', 'indigo', 'emerald', 'rose',
  'slate', 'amber', 'longtec', 'custom-b', 'custom-c'];

function sanitizeProfile(next: Record<string, unknown>, current: Record<string, unknown>) {
  const p = { ...current };
  for (const [f, max] of Object.entries(PROFILE_STR_LIMITS)) {
    if (next[f] !== undefined && typeof next[f] === 'string') p[f] = (next[f] as string).trim().slice(0, max);
  }
  if (next.currency !== undefined && typeof next.currency === 'string') p.currency = next.currency.trim().slice(0, 12) || current.currency;
  if (next.incoterm !== undefined && typeof next.incoterm === 'string') p.incoterm = next.incoterm.trim().slice(0, 80) || current.incoterm;
  if (next.paymentTerm !== undefined && typeof next.paymentTerm === 'string') p.paymentTerm = next.paymentTerm.trim().slice(0, 255) || current.paymentTerm;
  if (next.shippingMethod !== undefined && typeof next.shippingMethod === 'string') p.shippingMethod = next.shippingMethod.trim().slice(0, 120) || current.shippingMethod;
  // 枚举字段：白名单外回落旧值（原始 z.enum 校验失败即拒绝，这里取保守回落语义）。
  if (typeof next.language === 'string' && LANGUAGES.includes(next.language.trim())) p.language = next.language.trim();
  if (typeof next.templateStyle === 'string' && TEMPLATE_STYLES.includes(next.templateStyle.trim())) p.templateStyle = next.templateStyle.trim();
  // validityDays：coerce 后必须落在 [0, 365]，出界回落 0（原始 min(0).max(365)）。
  if (next.validityDays !== undefined) {
    const v = Number(next.validityDays);
    p.validityDays = Number.isFinite(v) && v >= 0 && v <= 365 ? Math.floor(v) : 0;
  }
  if (next.includeProductImages !== undefined) p.includeProductImages = Boolean(next.includeProductImages);
  return p;
}

// ---- 错误载荷（只构造数据；发出动作留在 handler：ctx.status(...).json(...)）----
function notImplemented(): Record<string, unknown> {
  return { message: '该端点尚未实现（单据存储与渲染未接入）', code: 'NOT_IMPLEMENTED' };
}

function fail404(): Record<string, unknown> {
  return { message: 'documents 插件没有这个路径', code: 'NOT_FOUND' };
}

/** 把 documents 插件的全部路由、中间件与兜底注册到根路由器上（ctx 模型）。 */
function registerRoutes(app: PluginApp): void {
  const r = app.router;

  // OPTIONS 预检短路（204 + CORS 头，中间件前置截住，不落路由/兜底）。
  r.use((ctx, next) => {
    if (ctx.req.method === 'OPTIONS') {
      return ctx.status(204)
        .header('Access-Control-Allow-Origin', ctx.req.header('origin') || '*')
        .header('Access-Control-Allow-Methods', 'GET, POST, PUT, PATCH, DELETE, OPTIONS')
        .header('Access-Control-Allow-Headers', 'Content-Type, X-Team-Id')
        .empty(204);
    }
    return next();
  });

  // CORS 后置改写：next() 返回内层响应值，整体复制补头后 return 新对象。
  const corsMiddleware: Middleware = (ctx, next) => {
    const out = next();
    const cors = {
      'Access-Control-Allow-Origin': ctx.req.header('origin') || '*',
      'Access-Control-Allow-Methods': 'GET, POST, PUT, PATCH, DELETE, OPTIONS',
      'Access-Control-Allow-Headers': 'Content-Type, X-Team-Id',
    };
    const merge = (res: Response): Response => ({ ...res, headers: { ...(res.headers || {}), ...cors } });
    if (out instanceof Promise) return out.then((res) => merge(res));
    return merge(out);
  };
  r.use(corsMiddleware);

  // 身份透传（宿主 host.go identityHeaders）：canManage = X-Iam-Permissions 含
  // system.settings.manage（宿主服务端同码表 document_asset.go）。X-Team-Id 缺省
  // default 与骨架期口径一致；未登录（测试直调）时无该头 → canManage=false。
  const canManage = (ctx: Context): boolean =>
    String(ctx.req.header('x-iam-permissions') || '')
      .split(',')
      .map((s) => s.trim())
      .includes('system.settings.manage');

  r.get('/api/documents/health', (ctx) => ctx.json({ status: 'ok', version: '0.1.0' }));
  r.get('/api/trade-document-templates', (ctx) => ctx.json({ templates: INTERNAL_TEMPLATES }));
  r.get('/api/document-defaults', (ctx) => ctx.json({ profile: profileFor(ctx), canManage: canManage(ctx) }));
  r.put('/api/document-defaults', (ctx) => {
    const body = ctx.req.json();
    if (!body || typeof body !== 'object' || Array.isArray(body)) {
      return ctx.status(400).json({ message: '请求体必须是对象', code: 'BAD_REQUEST' });
    }
    const teamId = String(ctx.req.header('x-team-id') || 'default');
    const next = sanitizeProfile(body as Record<string, unknown>, profileFor(ctx));
    next.teamId = teamId;
    next.updatedAt = new Date().toISOString();
    teamProfiles.set(teamId, next);
    return ctx.json({ profile: next, canManage: canManage(ctx) });
  });

  // 骨架未覆盖的业务端点（导入分析、单据 CRUD、审批流、转换导出、单据资产）一律 501。
  const ni = (ctx: Context) => ctx.status(501).json(notImplemented());
  r.get('/api/trade-documents', ni);
  r.get('/api/trade-documents/history', ni);
  r.get('/api/quote-history', ni);
  r.get('/api/trade-document-imports', ni);
  r.post('/api/trade-document-imports/analyze', ni);
  r.post('/api/trade-document-imports/analyze-ocr', ni);
  r.post('/api/trade-document-imports/{id}/confirm', ni);
  r.post('/api/trade-document-imports/{id}/recognition-template', ni);
  r.post('/api/trade-document-recognition-templates/{id}/archive', ni);
  r.post('/api/trade-document-recognition-templates/{id}/restore', ni);
  r.get('/api/trade-document-recognition-templates', ni);
  r.get('/api/trade-document-imports/{id}/source', ni);
  r.delete('/api/trade-document-imports/{id}', ni);
  r.post('/api/trade-documents', ni);
  r.patch('/api/trade-documents/{id}', ni);
  r.post('/api/trade-documents/{id}/revision', ni);
  r.post('/api/trade-documents/{id}/convert', ni);
  r.post('/api/trade-documents/{id}/submit-approval', ni);
  r.post('/api/trade-documents/{id}/approve', ni);
  r.post('/api/trade-documents/{id}/reject', ni);
  r.post('/api/trade-documents/{id}/send', ni);
  r.post('/api/trade-documents/{id}/export', ni);
  r.post('/api/trade-documents/{id}/export-xlsx', ni);
  r.post('/api/trade-documents/{id}/preview-xlsx', ni);
  r.patch('/api/trade-documents/{id}/excel-options', ni);
  r.get('/api/quote-history/{id}', ni);
  r.post('/api/customs-documents/export', ni);
  r.get('/api/document-assets', ni);
  r.post('/api/document-assets/letterheads', ni);
  r.post('/api/document-assets/stamps', ni);
  r.post('/api/document-assets/signatures', ni);
  r.post('/api/document-assets/upload', ni);
  r.delete('/api/document-assets/letterheads/{id}', ni);
  r.delete('/api/document-assets/stamps/{id}', ni);
  r.delete('/api/document-assets/signatures/{id}', ni);

  // 未匹配兜底（保持原 404 形状）。
  r.fallback((ctx) => ctx.status(404).json(fail404()));
}

export default definePlugin({
  name: 'documents',
  version: '0.1.0',

  setup(app) {
    app.on('start', () => {
      app.logger.info('[documents] plugin started (default runtime, ctx model)');
    });
    app.on('stop', () => {
      // 无长驻资源需要清理
    });
    registerRoutes(app);
  },
});
