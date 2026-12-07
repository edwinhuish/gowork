# Trae 轻量入口：规则正本是仓库根 AGENTS.md（自动加载），这里只做引导。

在分析或修改代码前：先按根 AGENTS.md 第 1 节的路由表决定读哪份端级规范；
移植 / 业务批次另读 apps/server/docs/goodjob-porting.md（含固定代码模式速查）。

省上下文纪律：包级签名速查在 `.ai/doc/*.txt`（`go doc -all` 产物），
签名够用就不要打开 repository / model / service 的实现文件——只有改实现本身才读它。
