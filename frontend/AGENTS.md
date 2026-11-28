# frontend/AGENTS.md — 前端开发规范

先读根 [AGENTS.md](../AGENTS.md) 与 [docs/api.md](../docs/api.md)。

## 技术约定

- Vue 3 `<script setup lang="ts">` + Vite；无 UI 框架、无 Pinia/Router——状态用组件内 ref/reactive，页面切换由 App.vue 条件渲染。沿用现状，不擅自引入库。
- API 请求统一走 `src/api.ts` 的 `request<T>()`（自动带 CSRF、统一错误处理）；类型定义集中在 api.ts，与后端 record 字段一一对应。
- 组件划分沿用现有粒度：BookWorkspace（导入/章节工作台）、KnowledgePanel、ReportPanel、StoryboardPanel、ModelSettings、AnalysisEditDialog。新面板优先做成同级组件，不拆碎。

## TypeScript

- 禁止 any；后端可空字段显式 `| null`（Jackson record null → JSON null）。
- 不在组件里散落 fetch；不在前端做业务校验代替服务端（可做输入提示）。
- 修改 API 类型时同步检查所有使用点（vue-tsc 会全量检查）。

## 交互与显示

- 破坏性操作（替换导入、删除书籍/章节/档案、回退校正、清除 Key）必须用 `./confirm` 的 `askConfirm()` 二次确认，禁止 window.confirm（浏览器可能静默原生弹窗）。`ConfirmDialog` 已在 App.vue 挂载一次，文案需写明后果与是否可撤销。
- 错误显示用后端 message（中文），不要自造错误文案覆盖服务端语义。
- 未关联章节的条目：`chapterId && chapterTitle` 同时存在才可点击跳转，否则显示"未关联章节"纯文本。
- 金额显示保留 4 位小数（元）；字数用 toLocaleString。
- 样式写在组件 scoped style 或全局 style.css 的既有类（muted/eyebrow/primary-button 等），不引入 CSS 框架。

## 验证

- `npm run build` 含 vue-tsc --noEmit，必须零类型错误。
- UI 改动必须浏览器走真实流程验收（方法见 docs/development.md）；控制台零报错（导入前 /source 404 属预期）。
- 构建产物刷新到运行中服务：见 docs/development.md 的静态资源热刷新命令。