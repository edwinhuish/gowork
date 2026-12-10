// agent-skills 插件 · 纯静态（无 setup，只声明元数据；对外只暴露 public/）。
//
// 对拍基准（既有系统 packages/backend/src/agent-skills.ts + resources/agent-skills/，
// 调研结论见 AGENTS.md 插件一节）：原始实现是库函数形态（目录扫描 + manifest zod
// 校验 + SKILL.md 加载 + 触发词/关键词匹配排序），没有独立 HTTP 路由表——匹配算法
// 在 Agent 对话侧调用。因此本插件保持纯静态形态：
//   public/skills.json          8 份内置技能的公开投影（publicAgentSkill 形状：
//                               id/name/version/category/description/status/
//                               priority/triggers/keywords/modules/toolRefs/
//                               sourceType/author/directory），不含 instructions
//                               正文，与原始投影字段逐字段一致；
//   public/skills/<id>/         每技能的 skill.json（原始 manifest 原样）与
//                               SKILL.md（指令正文，Agent 对话侧按 directory 取用）。
// 原始的匹配排序算法（rankAgentSkills/selectAgentSkills）属于 Agent 编排层，
// 归宿主 Agent 能力域，不在本插件复刻（见 AGENTS.md 插件一节欠账清单）。
import { definePlugin } from '@edwinhuish/gowork-plugin-sdk';

export default definePlugin({
  name: 'agent-skills',
  version: '0.2.0',
});
