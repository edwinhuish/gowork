// ai 插件 · 入口（definePlugin 声明式定义，统一上下文 ctx 模型）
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
// 形态：default runtime（宿主内嵌引擎）。definePlugin 声明式定义
// （docs/plugin-dev.md 2.2/9 节）：宿主把 default 导出识别为 CompiledPlugin，按
// init/start/stop/dispatch 四方法对接。setup 只拿 PluginApp——生命周期钩子用
// app.on("start"/"stop")，路由在 app.router 上注册。
//
// 已实现（形状对拍，真实引擎未接）：
//   GET  /api/ai/health      健康检查
//   GET  /api/ai-engine/settings           白名单与出厂默认全量返回（可写清单/来源/模型/档位
//                                              与既有系统一致），runner/cliReady 恒 false（骨架无 Runner）
//   PUT  /api/ai-engine/settings           校验 + clamp 超时（60..86400）+ 白名单回落，内存态保存
//   GET  /api/ai-engine/jobs/{id}          404 {message}（引擎作业存储未接）
// 其余端点 501 + {message, code}，让前端按统一错误形状识别「未实现」。
//
// 骨架欠账（见 AGENTS.md 插件一节）：
//   - 引擎作业状态机与持久化（ai_engine_jobs、20s 长轮询、结果留档幂等）未实现；
//   - 获客 prompt 组装与 CLI 派单（Runner 通道）、背调三源（crm/ai/cli）未实现；
//   - 竞标日报抓取与生成未实现；
//   - 设置落库（团队级持久化）未实现——当前是进程内存态，重启即回出厂默认；
//   - 权限（system.settings.manage）依赖宿主把用户身份传进插件，宿主侧未开放。

import { definePlugin } from '@edwinhuish/gowork-plugin-sdk';
import { registerRoutes } from './routes';

export default definePlugin({
  name: 'ai',
  version: '0.1.0',

  setup(app) {
    app.on('start', () => {
      app.logger.info('[ai] plugin started (default runtime, ctx model)');
    });
    app.on('stop', () => {
      // 无长驻资源需要清理
    });
    registerRoutes(app);
  },
});
