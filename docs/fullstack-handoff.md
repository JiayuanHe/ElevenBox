# ElevenBox 全栈执行清单
配套文件为同目录 prd.md。此文档记录现状及建议，尚未执行代码变更。请直接使用 merfolk 工作区 hejiayuan/elevenbox-frontend-fix，单独检出分支不会带上未提交文件。

## 1. 保护现场并判断必要性
- [ ] 确认 git status --short、基线及目标版本。盘点时 HEAD 与本地 release 同为 b1ee45d。另存原始差异及未跟踪的 frontend/src/lib/safety.ts、frontend/tests/frontend.test.mjs。遇到新增的他人改动先隔离。
- [ ] 在隔离环境用同一用例对比基线、当前差异和实际集成版本。基线失败且改动解决问题则保留。仍失败则最小修复。目标版已覆盖且移除后回归通过才逐段回滚。证据不足标待确认。禁止整仓重置或清理。
- [ ] frontend/tsconfig.tsbuildinfo 为构建缓存，确认仅自动生成后还原该差异。核对 package.json 与锁文件，仅保留测试所需依赖及对应锁项。预览 mock 行为与真实修复分开评估。

## 2. 按 PRD 编号执行
|编号|frontend/src 下的入口|重点检查|
|---|---|---|
|01、07|lib/safety.ts、lib/bridge.ts、components/RoutingView.tsx|safePreview 当前按键名处理，补测嵌套数组、合法 JSON 内嵌带凭据 URL、非对象及错误回显。验证 validCIDR 和检测失败清空旧结果|
|02、03|App.tsx、components/SettingsView.tsx、lib/safety.ts|核对目录结果与重连提醒。串行队列在执行时获取最新值，只合并本次变更。失败不得阻塞后续操作|
|04、08|App.tsx、types.ts、components 下 DashboardView、DailyTrafficCard、MonitorView、SettingsView|验证状态缺失、轮询晚到、Helper 操作取消、流量清空失败及更新进度错误。不要从配置端口推断运行端口|
|05、06|components/NodesView.tsx、App.tsx、lib/bridge.ts|核对导入草稿、删除路径、批量刷新结果与单组重试。全局优选在 6 和 7 个节点时核对提示是否符合真实执行策略|

## 3. 桌面桥接联调风险
- 本地基线 app.go 提供 RefreshAllSubscriptions()，成功返回整数。仅当详细方法不存在时调用它。旧版缺少失败详情，不能推断全部成功。
- fix/clam-backend-consistency 的 app.go 另有 RefreshAllSubscriptionsDetailed()。前端按 count 与 failures 读取，兼容 failures 为 null。核对实际桌面绑定。该分支返回的是诊断消息，不能当作分组 ID。零更新且无失败时也会追加无远程链接提示。分别测试无链接、有效空订阅、部分失败、全部失败，不能直接把消息数当失败组数。信息不足时展示脱敏提示，不臆测分组。
- types.ts 将 activeMixedPort、activeCorePath、viaHelper、telemetryError 声明为可选。逐项核对真实序列化结果。字段缺失时使用未知或隐藏，不用 mock 证明桌面支持。若需修改接口，先报告原因、兼容影响并等确认。

## 4. 验证与回报
- [ ] 在隔离副本 frontend 目录按锁文件执行 npm ci、npm test、npm run build，记录版本、退出码与失败摘要。检查测试包含未跟踪文件。现有测试基于 JSDOM，补齐 PRD 未覆盖的边界。
- [ ] 用临时配置分别验证旧版和具备详细方法的桌面端。记录实际调用次数、脱敏返回样例和重启后状态。无法验证的环境注明原因。
- [ ] 执行 git diff --check 并复查工作区，排除生成物和敏感信息。按下表逐项回报，等待用户确认后再提交、合并或发布。

|PRD 编号|基线复现及预期|保留、修复、回滚或待确认及理由|涉及文件|自动化与桌面实测|剩余风险|
|---|---|---|---|---|---|
|待填| | | | | |

## 5. Windows 验收记录

- 前端在隔离目录运行 19 项自动化测试，覆盖 PRD 01–08。旧响应晚到、服务操作取消、节点保护、规则删除和清空失败由模拟用例验证。
- 真实 Wails 联调使用临时配置和独立 WebView2 数据目录。旧后端 b1ee45d 与详细刷新后端 70a9108 均验证了预览遮盖、两端口保存、目录迁移与重启、分流规则持久化、批量刷新单次调用和空连接状态。
- 本地 0.4.9 包基于 b1ee45d 后端。详细刷新分支用于兼容性验证。后端字段缺失时继续走前端降级路径。
- 完整启动和退出、系统代理及 TUN、Helper、真实更新安装仍待安全的 Windows 环境验证。
