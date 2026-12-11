# web/AGENTS.md — 前端开发规范

先读根 [AGENTS.md](../AGENTS.md) 与 [docs/api.md](../docs/api.md)。

## 技术栈与目录

- Vue 3 `<script setup lang="ts">` + Vite + Vue Router（history 模式）+ Pinia + Axios + Naive UI。
- Naive UI 只用于表单、对话框、表格、标签、消息提示等控件；必须经 `src/theme/naive.ts` 的 themeOverrides 统一主题，保留暖色/纸张风格，禁止直接使用默认外观。页面布局与整体视觉用 `src/styles/` 既有设计语言（`style.css` 只是按顺序 `@import` 各分域文件的入口，勿调整引入顺序，新增样式放入对应分域文件；移动端适配集中在 `mobile.css`）。
- 组件按需显式 `import { NInput, NButton } from "naive-ui"`（无全局注册）；模板用到的每个 `N*` 组件都必须出现在 import 里，漏写会退化为无样式原生元素且不报错。
- 查 Naive UI 组件 API/示例：`https://www.naiveui.com/zh-CN/components/<组件>.md`（含 API 与示例源码）；索引 `https://www.naiveui.com/zh-CN/llms.txt`。安装版本（^2.45.3）细节以 `node_modules/naive-ui` 类型定义为准。
- 目录分层：
  - `src/api/`：`http.ts`（axios 实例、CSRF、信封解包、关键请求加密）、`types.ts`（后端 DTO 类型）、`index.ts` 统一导出；
  - `src/modules/{auth,library,workspace,analysis,storyboard,inspiration,trinovel,settings,ai}/`：视图 + 模块内 `*.api.ts` 请求封装；
  - `src/stores/`：`auth` 与 `books` 两个 Pinia store；
  - `src/components/`：跨模块组件（`AppVersion` 读取构建版本、`AppFooter` 统一页脚）；
  - `src/router/index.ts`：路由与登录守卫；`src/theme/naive.ts`：Naive 主题覆盖；`src/confirm.ts` / `src/notify.ts`：全局离散 dialog/message；`src/transport.ts`：X25519 请求加密。
- 路由：`/login`、`/`（书库）、`/inspirations`（灵感碎片）、`/trinovel`（三词小说）、`/settings`（系统配置：账号信息 + 模型设置）、`/books/:bookId`（工作区：阅读 / 场景分析 / 故事板三个标签页）；history 模式依赖后端 SPA 回退。
- 应用外壳：登录后左侧固定导航（拆书 / 灵感碎片 / 三词小说 / 系统配置），底部账号与退出；≤960px 折叠为汉堡抽屉；登录页不显示侧栏。产品定位为「创作工作台」，拆书是功能模块名，不要改写成其他术语。
- 版本号：唯一来源为后端 `main.version`，经 `GET /api/v1/health` 的 `version` 字段返回；统一用 `AppVersion` 展示，禁止前端硬编码。
- 范围红线：拆书主线只有拆书闭环（导入 → 清洗切章 → 场景分析 → 故事板）；报告页、知识库、全文搜索已砍；灵感碎片、三词小说已落地为独立模块；大纲生成未确认前不写代码。

## API 约定

- 所有请求必须走 `src/api/http.ts` 的 `request<T>()`（或模块 `*.api.ts`）；禁止组件内直接 fetch/axios。
- 后端统一前缀 `/api/v1`，响应信封 `{code,message,data,errorCode,timestamp}`；`request()` 成功返回 `data`，失败抛 `ApiError(status, code, message)`。
- CSRF 由客户端自动获取与刷新（403 `CSRF_INVALID` 自动重试一次）；登出后 store 会刷新 CSRF，保持登录页可用。
- 登录、注册、模型设置请求体自动走传输加密（X25519 + AES-256-GCM），前端不要手工处理信封。
- 类型集中在 `src/api/types.ts`，与后端 DTO 字段一一对应；修改 API 时同步所有使用点。

## TypeScript 与状态

- 禁止 any；后端可空字段显式 `| null`。
- 状态放 Pinia store 或组件内 ref；跨页共享只放 store；不在前端做业务校验代替服务端（可做输入提示）。
- 修改 API 类型时同步检查所有使用点（vue-tsc 会全量检查）。
- 后端章节 `position` 从 0 开始：界面展示一律 `position + 1`。

## 交互与显示

- 破坏性操作（重新导入、删除书籍/章节、重新切分、回退校正、清除 Key 等）必须用 `src/confirm.ts` 的 `askConfirm()` 二次确认，禁止 window.confirm；文案写明后果与是否可撤销。
- 操作反馈统一用 `src/notify.ts` 的 `message`；错误显示优先用后端 message（中文），不要自造文案覆盖服务端语义。
- 金额显示保留 4 位小数（元）；字数用 toLocaleString。
- 面板弹窗统一使用 NModal + 内部 `.modal-panel`（宽度类如 `.edit-dialog`），复用既有暖色样式。
- CSP 已为 Naive UI 的 CSS-in-JS 放开 `style-src 'unsafe-inline'`；script-src 仍为 'self'，不要为样式以外的需求放宽 CSP。

## 验证

- `npm run build` 含 vue-tsc --noEmit，必须零类型错误（Node 22）。
- UI 改动必须用 Qoder 自带浏览器（in-app browser）走真实流程验收（方法见 [docs/development.md](../docs/development.md)），控制台零报错（导入前 `/source` 404、未生成分析时故事板 409 属预期）。
- 构建产物输出到 `internal/webui/dist`，需重新 `go build` 才会嵌入二进制。
