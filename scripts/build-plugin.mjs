// 内置插件第一段构建（packages 侧）：把 packages/builtin-plugins/<name>/index.ts
// bundle 成 apps/server/plugins/<name>/index.js。第三方 npm 依赖在这里解析与内联；
// @edwinhuish/* 一律 external，不进产物——SDK 始终由宿主装载期注入（go:embed
// 副本 + esbuild 虚拟解析器），随宿主二进制升级，插件不锁定自己的 SDK 副本。
//
// 第二段在宿主：apps/server/internal/plugin/host 拿到 index.js 后用内嵌 esbuild
// 再 bundle 一次（default→IIFE 进 goja，nodejs→CJS 进 node 子进程），产物落
// runtime/plugins/<name>/。
//
// 产物（index.js + plugin.json，entry 已改写为 index.js）随包提交：缺 packages/
// 或缺 node 时，server 用已提交的旧产物照常装载（缺失即降级）。
//
// 目录名 = 插件名：packages/builtin-plugins/ai/ 产出 apps/server/plugins/ai/，
// 两侧一一对应；新增内置插件 = 在 builtin-plugins/ 下建子目录，零配置。
//
// 用 Node 脚本而非 esbuild CLI：未来加 default 型内置插件需要 IIFE +
// globalName（CLI 不支持），脚本在此扩展即可。
import { build } from 'esbuild';
import { existsSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import path from 'node:path';

const root = path.resolve(import.meta.dirname, '..');
const srcRoot = path.join(root, 'packages', 'builtin-plugins');
const outRoot = path.join(root, 'apps', 'server', 'plugins');

// 可选参数：插件名列表；缺省 = 全部构建（task plugins:build 覆盖所有插件）。
const names = process.argv.slice(2);
const targets = names.length > 0
  ? names
  : readdirSync(srcRoot).filter((n) => existsSync(path.join(srcRoot, n, 'plugin.json')));

let failed = false;
for (const name of targets) {
  const srcDir = path.join(srcRoot, name);
  const outDir = path.join(outRoot, name);
  try {
    await build({
      entryPoints: [path.join(srcDir, 'index.ts')],
      bundle: true,
      platform: 'node',
      format: 'cjs',
      target: 'es2020',
      // SDK 不内联：保留裸引用，由宿主装载期从内存注入同一份实现。
      external: ['@edwinhuish/*'],
      outfile: path.join(outDir, 'index.js'),
      sourcemap: false,
      logLevel: 'warning',
    });
    // plugin.json 随产物投递，entry 指向第一段产物。
    const manifest = JSON.parse(readFileSync(path.join(srcDir, 'plugin.json'), 'utf8'));
    manifest.entry = 'index.js';
    writeFileSync(path.join(outDir, 'plugin.json'), JSON.stringify(manifest, null, 2) + '\n');
    console.log(`已构建插件 ${name} -> apps/server/plugins/${name}`);
  } catch (e) {
    console.error(`构建插件 ${name} 失败:`, e.message ?? e);
    failed = true;
  }
}
process.exit(failed ? 1 : 0);
