#!/usr/bin/env node
//
// 生成插件侧 SDK 的类型声明 apps/server/sdk.d.ts。
//
// SDK 正本是 apps/server/internal/plugin/sdk/sdk.ts（go:embed 内嵌进二进制、
// 宿主装载期经 esbuild 插件注入）；插件源码 import "@edwinhuish/gowork-plugin-sdk"
// 的编辑器解析靠本脚本产出的 apps/server/sdk.d.ts + apps/server/tsconfig.json 的
// paths 别名。
// d.ts 是生成产物（apps/server/.gitignore 已忽略），随 dev / build / lint 前置
// 任务刷新；缺失只影响编辑器提示，不影响宿主构建。
//
// 由 apps/server 的 dev / build / lint 任务前置调用（node scripts/sync-sdk.mjs，
// 工作目录 = 仓库根，workspace 根 node_modules 里的 typescript 负责提取声明）。
// 正本缺失或生成失败时 warn 后跳过（旧 d.ts 还在，降级不 fail）。

import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const serverRoot = path.join(root, 'apps', 'server');
const src = path.join(serverRoot, 'internal', 'plugin', 'sdk', 'sdk.ts');
const dest = path.join(serverRoot, 'sdk.d.ts');

if (!fs.existsSync(src)) {
  console.warn('WARN: internal/plugin/sdk/sdk.ts 不存在，跳过 sdk.d.ts 生成');
  process.exit(0);
}

let ts;
try {
  ts = createRequire(import.meta.url)(path.join(root, 'node_modules', 'typescript'));
} catch (err) {
  console.warn('WARN: typescript 不可用（先跑 task install），跳过 sdk.d.ts 生成');
  process.exit(0);
}

try {
  const program = ts.createProgram([src], {
    declaration: true,
    emitDeclarationOnly: true,
    noEmitOnError: false,
    skipLibCheck: true,
    target: ts.ScriptTarget.ES2020,
    module: ts.ModuleKind.ESNext,
    moduleResolution: ts.ModuleResolutionKind.Bundler,
  });
  let out = '';
  program.emit(undefined, (fileName, text) => {
    if (fileName.endsWith('.d.ts')) out = text;
  });
  const diags = ts.getPreEmitDiagnostics(program).filter((d) => d.category === ts.DiagnosticCategory.Error);
  if (!out && diags.length > 0) {
    throw new Error(ts.flattenDiagnosticMessageText(diags[0].messageText, ' '));
  }
  const header =
    '// 本文件由 scripts/sync-sdk.mjs 生成（正本 internal/plugin/sdk/sdk.ts），请勿手改。\n' +
    '// apps/server/tsconfig.json 经 paths 别名把 @edwinhuish/gowork-plugin-sdk 指到这里，\n' +
    '// 供插件源码在编辑器里获得类型；宿主构建用 go:embed 的 sdk.ts，与此文件无关。\n\n';
  fs.writeFileSync(dest, header + out);
  console.log('已生成插件 SDK 类型声明（internal/plugin/sdk/sdk.ts -> apps/server/sdk.d.ts）');
} catch (err) {
  console.warn('WARN: sdk.d.ts 生成失败，继续用旧文件：' + (err.message ?? err));
}
