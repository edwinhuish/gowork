# @edwinhuish/gowork-plugin-sdk

GoWork 插件侧 SDK 的**正本包**：`default` 内嵌引擎插件与 `nodejs` 插件共用同一份
零依赖实现——ES + TypeScript 单文件，类型声明与实现在同一个 `index.ts` 里，
不分 CJS / ESM 两份。

插件作者不需要 `npm install`：宿主在装载插件时预构建（esbuild bundle），
产物写入 `runtime/plugins/<plugin>/`，goja 执行 IIFE 产物、node 执行 CJS 产物。
两种 runtime 消费的都是这份源码，没有第二份实现。

## 文件

| 文件 | 角色 |
|---|---|
| `index.ts` | 实现与类型正本（单文件，纯 TS 零依赖） |
| `package.json` | 包元数据；`exports` 指向 `index.ts`（宿主 esbuild 直接吃 TS 源码） |

## 导出

| 导出 | 适用 runtime | 说明 |
|---|---|---|
| `createRouter()` | default | 插件侧路由器：`get/post/put/patch/delete(path, handler)` + `handle(req)`；路径参数 `{param}`，未匹配 404、方法不符 405（带 `Allow`） |
| `jsonResponse(data, init?)` | default | JSON 响应（body base64，Content-Type 默认 `application/json; charset=utf-8`） |
| `decodeBase64(s)` | default | base64（UTF-8 文本）→ 字符串；非 UTF-8 按 latin1 原样返回 |
| `notifyHTTPProxy(url)` | nodejs | 把插件自起 HTTP 服务地址通知宿主（`httpProxy: "dynamic"` 必调一次）；只接受本机回环地址，写到 stdout 行 `GOWORK_PLUGIN_ENDPOINT <url>` |

## 入口约定（宿主查找）

`onStart?(ctx)` / `onStop?()` / `onRequest?(req)`，宿主按
`__plugin_exports` → `__plugin` → 全局 三级查找。

## 消费方式

```ts
// default 插件（onRequest 模型）
import { createRouter, jsonResponse, decodeBase64 } from '@edwinhuish/gowork-plugin-sdk';

// nodejs 插件（httpProxy: "dynamic"）
import { notifyHTTPProxy } from '@edwinhuish/gowork-plugin-sdk';
```

语义细节（HTTP 过桥协议、治理规则、httpProxy 时限）以宿主侧规范
`apps/server/docs/plugins.md` 为准；本包不复制那份内容。

## 同步机制

`apps/server` 构建期需要本包的 TS 源码（esbuild alias 注入）。同步由仓库根的
`scripts/sync-sdk.mjs`（`task install` 会跑）执行：把 `index.ts` 拷进
`internal/plugin/sdk/sdk.ts`；副本随包提交，`packages/sdk` 缺失时（单端拷出仓库）
用已提交的副本照常构建（缺失即降级）。改 SDK 只改本目录，然后跑一次
`task install` 让副本跟上。
