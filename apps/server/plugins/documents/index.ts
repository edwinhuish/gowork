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
// 形态选择：nodejs runtime + httpProxy: "dynamic"（独立 worker，同 whatsapp/mcp）。
// 理由：审批状态机（draft→pending→approved/rejected）与 Excel 渲染（xlsx XML 级操作
// + 二进制资产）都是真实后端逻辑，必须有独立进程承载；纯静态插件无法承载状态机。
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

'use strict';
import { definePlugin, startNodeServer, HTTPRequest, HTTPResponse } from '@edwinhuish/gowork-plugin-sdk';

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

function profileFor(req: HTTPRequest) {
  const teamId = String(req.headers['x-team-id'] || 'default');
  if (!teamProfiles.has(teamId)) teamProfiles.set(teamId, defaultProfile());
  return teamProfiles.get(teamId);
}

const PROFILE_STR_FIELDS = ['seller', 'brandMarkText', 'sellerAddress', 'sellerContact', 'sellerPhone',
  'sellerEmail', 'sellerWebsite', 'sellerTaxNo', 'bankInfo', 'portLoading', 'notes',
  'letterheadId', 'stampId', 'signatureId'];

function sanitizeProfile(next: Record<string, unknown>, current: Record<string, unknown>) {
  const p = { ...current };
  for (const f of PROFILE_STR_FIELDS) {
    if (next[f] !== undefined) p[f] = String(next[f]).trim();
  }
  if (next.currency !== undefined) p.currency = String(next.currency).trim().slice(0, 8) || current.currency;
  if (next.incoterm !== undefined) p.incoterm = String(next.incoterm).trim().slice(0, 16) || current.incoterm;
  if (next.paymentTerm !== undefined) p.paymentTerm = String(next.paymentTerm).trim().slice(0, 120) || current.paymentTerm;
  if (next.shippingMethod !== undefined) p.shippingMethod = String(next.shippingMethod).trim().slice(0, 60) || current.shippingMethod;
  if (next.language !== undefined) p.language = String(next.language).trim().slice(0, 8) || current.language;
  if (next.templateStyle !== undefined) p.templateStyle = String(next.templateStyle).trim().slice(0, 30) || current.templateStyle;
  if (next.validityDays !== undefined) {
    const v = Number(next.validityDays);
    p.validityDays = Number.isFinite(v) && v > 0 ? Math.floor(v) : 0;
  }
  if (next.includeProductImages !== undefined) p.includeProductImages = Boolean(next.includeProductImages);
  return p;
}

// ---- 路由（SDK 路由器，形状与迁移前正则表逐条对应）----
// handler 收 (req, params)；body 为 base64（SDK 值模型），JSON 端点自行解码。
function jsonOut(body: unknown, status = 200): HTTPResponse {
  return { status, headers: { 'Content-Type': 'application/json' }, body: Buffer.from(JSON.stringify(body), 'utf8').toString('base64') };
}

function notImplemented(): HTTPResponse {
  return jsonOut({ message: '该端点尚未实现（单据存储与渲染未接入）', code: 'NOT_IMPLEMENTED' }, 501);
}

function decodeBody(req: HTTPRequest): string {
  try { return Buffer.from(req.body || '', 'base64').toString('utf8'); } catch { return ''; }
}

export default definePlugin({
  name: 'documents',
  version: '0.1.0',

  setup(app) {
    // OPTIONS 预检短路 + CORS（与迁移前 applyCors 逐头一致）。
    app.use((req, res) => {
      const cors = {
        'Access-Control-Allow-Origin': req.headers.origin || '*',
        'Access-Control-Allow-Methods': 'GET, POST, PUT, PATCH, DELETE, OPTIONS',
        'Access-Control-Allow-Headers': 'Content-Type, X-Team-Id',
      };
      if (req.method === 'OPTIONS') return { status: 204, headers: cors, body: '' };
      return { ...res, headers: { ...(res.headers || {}), ...cors } };
    });

    const r = app.createRouter();
    r.get('/api/documents/health', () => jsonOut({ status: 'ok', version: '0.1.0' }));
    r.get('/api/trade-document-templates', () => jsonOut({ templates: INTERNAL_TEMPLATES }));
    r.get('/api/document-defaults', (req) => jsonOut({ profile: profileFor(req), canManage: false }));
    r.put('/api/document-defaults', (req) => {
      let body;
      try { body = JSON.parse(decodeBody(req) || ''); } catch { return jsonOut({ message: '请求体不是合法 JSON', code: 'BAD_REQUEST' }, 400); }
      if (!body || typeof body !== 'object' || Array.isArray(body)) {
        return jsonOut({ message: '请求体必须是对象', code: 'BAD_REQUEST' }, 400);
      }
      const teamId = String(req.headers['x-team-id'] || 'default');
      const next = sanitizeProfile(body, profileFor(req));
      next.teamId = teamId;
      next.updatedAt = new Date().toISOString();
      teamProfiles.set(teamId, next);
      return jsonOut({ profile: next, canManage: true });
    });
    // 骨架未覆盖的业务端点（导入分析、单据 CRUD、审批流、转换导出、单据资产）一律 501。
    const ni = () => notImplemented();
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
    app.onFallback(() => jsonOut({ message: 'documents 插件没有这个路径', code: 'NOT_FOUND' }, 404));
  },
});

// nodejs 通用外壳：HTTP 服务 + notifyHTTPProxy 握手 + SIGTERM 优雅停机
//（docs/plugins.md 8.6）。插件本体只剩 definePlugin 定义。
// IIFE 打包时 module.exports 形状：CJS bundle 里 default 导出即本文件唯一导出。
const self = typeof module !== 'undefined' && module.exports ? module.exports : undefined;
if (typeof process !== 'undefined' && process.versions?.node && self && self.default) {
  startNodeServer(self.default);
}
