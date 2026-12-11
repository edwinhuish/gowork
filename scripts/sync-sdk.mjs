#!/usr/bin/env node
//
// 生成插件 SDK 的能力命名空间类型段 apps/server/sdk-caps.d.ts。
//
// SDK 正本是 apps/server/internal/plugin/sdk/sdk.ts（go:embed 内嵌进二进制、
// 宿主装载期经 esbuild 插件注入）；插件源码 import "@edwinhuish/gowork-plugin-sdk"
// 的编辑器解析靠 apps/server/tsconfig.json 的 paths 别名**直接指向 sdk.ts 正本**
//（基础类型零生成时差），本脚本只补能力命名空间的类型成员——每能力一个
// <Ns>Capability 接口 + PluginApp / Context / LifecycleContext 三个 declare module
// 增强接口（SDK 正本接口不手写 storage/crm/secret 成员，declaration merging 在
// 生成段里补）。能力段由 Go 侧能力目录（cmd/dumpcaps 输出 CatalogJSON）生成。
//
// 生成物 apps/server/sdk-caps.d.ts 已 gitignore，随 dev / build / lint 前置任务刷新；
// 缺失只影响能力成员的编辑器提示（ctx.crm 之类失去类型），不影响宿主构建。
//
// 由 apps/server 的 dev / build / lint 任务前置调用（node scripts/sync-sdk.mjs，
// 工作目录 = 仓库根）。能力目录拿不到时 warn 后跳过（旧文件还在，降级不 fail）。
// 纯文本拼接，不依赖 typescript。

import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const serverRoot = path.join(root, 'apps', 'server');
const dest = path.join(serverRoot, 'sdk-caps.d.ts');

let catalog;
try {
  const raw = execFileSync('go', ['run', './cmd/dumpcaps'], { cwd: serverRoot, encoding: 'utf8' });
  catalog = JSON.parse(raw);
} catch (err) {
  console.warn('WARN: 能力目录 dump 失败（go run ./cmd/dumpcaps），sdk-caps.d.ts 不刷新：' + (err.message ?? err));
  process.exit(0);
}
if (!catalog || !Array.isArray(catalog.capabilities) || catalog.capabilities.length === 0) {
  console.warn('WARN: 能力目录为空，sdk-caps.d.ts 不刷新');
  process.exit(0);
}

const cap = (ns) => ns.charAt(0).toUpperCase() + ns.slice(1) + 'Capability';
const lines = [];
lines.push('// 本文件由 scripts/sync-sdk.mjs 生成（来源：Go 能力目录 internal/plugin/capabilities），请勿手改。');
lines.push('// SDK 正本接口在 internal/plugin/sdk/sdk.ts（tsconfig.json paths 直接指向它）；');
lines.push('// 本段只做模块增强：把能力命名空间成员 merge 进 PluginApp / Context / LifecycleContext。');
lines.push('// 缺失只影响能力成员的编辑器提示，不影响宿主构建。');
lines.push('');
lines.push('import type { PluginApp, Context, LifecycleContext } from \'@edwinhuish/gowork-plugin-sdk\';');
lines.push('');
lines.push('declare module \'@edwinhuish/gowork-plugin-sdk\' {');

// 每能力：types 原样输出 + <Ns>Capability 接口。
for (const c of catalog.capabilities) {
  if (c.types) {
    lines.push('  // ' + c.ns + ' 能力附带类型（正本 capabilities.go 的 Types 文本）：');
    for (const l of c.types.trim().split('\n')) lines.push('  ' + l);
    lines.push('');
  }
  lines.push('  /** ' + c.doc + ' */');
  lines.push('  export interface ' + cap(c.ns) + ' {');
  for (const m of c.methods) {
    lines.push('    /** ' + m.doc + ' */');
    lines.push('    ' + m.sig + ';');
  }
  lines.push('  }');
  lines.push('');
}

// 三个 merge 接口：按目录命名空间动态生成（未授权命名空间运行期为 undefined）。
const members = catalog.capabilities
  .map((c) => '    readonly ' + c.ns + ': ' + cap(c.ns) + ';')
  .join('\n');
lines.push('  /** PluginApp 的能力成员（merge 进 SDK 正本接口）。 */');
lines.push('  export interface PluginApp {');
lines.push(members);
lines.push('  }');
lines.push('');
lines.push('  /** Context 的能力成员（merge 进 SDK 正本接口；未授权命名空间运行期为 undefined）。 */');
lines.push('  export interface Context {');
lines.push(members);
lines.push('  }');
lines.push('');
lines.push('  /** LifecycleContext 的能力成员（merge 进 SDK 正本接口）。 */');
lines.push('  export interface LifecycleContext {');
lines.push(members);
lines.push('  }');
lines.push('}');
lines.push('');

// 保留字表核对（warn 级，不阻断生成）：sdk.ts 的 ReservedNames 与目录 reserved
// 两侧必须一致；漂移只提示，由人按正本对齐。
try {
  const sdkText = fs.readFileSync(path.join(serverRoot, 'internal', 'plugin', 'sdk', 'sdk.ts'), 'utf8');
  const m = sdkText.match(/export const ReservedNames[^=]*=\s*\[([^\]]*)\]/);
  if (m) {
    const sdkNames = m[1].split(',').map((s) => s.trim().replace(/['"]/g, '')).filter(Boolean);
    const goNames = Array.isArray(catalog.reserved) ? catalog.reserved : [];
    const onlySdk = sdkNames.filter((n) => !goNames.includes(n));
    const onlyGo = goNames.filter((n) => !sdkNames.includes(n));
    if (onlySdk.length > 0 || onlyGo.length > 0) {
      console.warn(
        'WARN: ReservedNames 与能力目录 reserved 不一致（sdk 独有: [' + onlySdk.join(',') +
        '] 目录独有: [' + onlyGo.join(',') + ']），请按 capabilities.go 正本对齐',
      );
    }
  } else {
    console.warn('WARN: sdk.ts 里找不到 ReservedNames 导出，保留字核对跳过');
  }
} catch {
  console.warn('WARN: 保留字核对失败（读 sdk.ts 出错），跳过');
}

fs.writeFileSync(dest, lines.join('\n'));
console.log('已生成插件 SDK 能力段（internal/plugin/capabilities -> apps/server/sdk-caps.d.ts）');
