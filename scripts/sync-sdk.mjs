#!/usr/bin/env node
//
// 把插件 SDK 正本（packages/sdk/index.ts）同步为 apps/server 的构建副本
// （internal/plugin/sdk/sdk.ts，随包提交、go:embed 内嵌进二进制）。
//
// 由 task install（根 Taskfile）调用。副本已随包提交；拷贝失败（如单端
// 拷出仓库时 packages/sdk 不在）只 warn 不 fail——用旧副本照常构建。

import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const src = path.join(root, 'packages', 'sdk', 'index.ts');
const dest = path.join(root, 'apps', 'server', 'internal', 'plugin', 'sdk', 'sdk.ts');

if (!fs.existsSync(src)) {
  console.warn('WARN: packages/sdk/index.ts 不存在，继续用已提交副本');
  process.exit(0);
}

try {
  fs.copyFileSync(src, dest);
  console.log('已同步插件 SDK 副本（packages/sdk -> internal/plugin/sdk）');
} catch (err) {
  console.warn('WARN: 插件 SDK 副本同步失败，继续用已提交副本：' + err.message);
}
