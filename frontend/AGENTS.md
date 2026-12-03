# frontend/AGENTS.md — 前端开发规范

> **遗留模块（迁移中，只读参考）**：2026-12-03 起前端随 Go 重写重建于根目录 `web/`。本目录为旧 Vue 前端，仅用于迁移参照：**不新增功能、不修不相关 bug**；新前端完成后将本规范迁移为 `web/AGENTS.md` 并删除本目录。

先读根 [AGENTS.md](../AGENTS.md) 与 [docs/api.md](../docs/api.md)。

## 技术栈与目录

- Vue 3 `<script setup lang="ts">` + Vite + Vue Router（history 模式）+ Pinia + Axios + Naive UI。
- Naive UI 只用于表单、对话框、表格、标签、消息提示等控件；必须经 `src/theme/naive.ts` 的 themeOverrides 统一主题，保留现有暖色/纸张风格，禁止直接使用默认外观。页面布局与整体视觉仍用 `src/styles/` 既有设计语言（`style.css` 只是按原书写顺序 `@import` 各分域文件的入口，勿调整引入顺序，新增样式放入对应分域文件）。
- 组件按需显式 `import { NInput, NButton } from "naive-ui"`（无全局注册）；模板用到的每个 `N*` 组件都必须出现在 import 里，漏写会退化为无样式原生元素且不报错。
- 查 Naive UI 组件 API/示例：官方已发布 LLM 格式文档，按需拉取 `https://www.naiveui.com/zh-CN/components/<组件>.md`（如 button.md，含 API 与示例源码）；索引 `https://www.naiveui.com/zh-CN/llms.txt`，全量合集 `https://www.naiveui.com/zh-CN/llms-full.txt`。安装版本（^2.45.3）细节以 `node_modules/naive-ui` 类型定义为准。
- 目录分层：
  - `src/api/`：`http.ts`（axios 实例、CSRF、信封解包、加密、blob）、`types.ts`（后端 DTO 类型）、`index.ts` 统一导出；
  - `src/modules/{auth,library,workspace,knowledge,storyboard,report,ai}/`：视图 + 模块内 `*.api.ts` 请求封装；
  - `src/stores/`：`auth` 与 `books` 两个 Pinia store；
  - `src/router/index.ts`：路由与登录守卫；`src/theme/naive.ts`：Naive 主题覆盖；`src/confirm.ts` / `src/notify.ts`：全局离散 dialog/message；`src/transport.ts`：X25519 请求加密。
- 路由：`/login`、`/`（书库）、`/books/:bookId`（工作区）；history 模式依赖后端 `SpaController` 回退，新增顶层页面需同步放行并加回退。

## API 约定

- 所有请求必须走 `src/api/http.ts` 的 `request<T>()`（或模块 `*.api.ts`）；禁止组件内直接 fetch/axios。
- 后端统一前缀 `/api/v1`，响应信封 `{code,message,data,errorCode,timestamp}`；`request()` 成功返回 `data`，失败抛 `ApiError(status, code, message)`。
- CSRF 由客户端自动获取与刷新（403 `CSRF_INVALID` 自动重试一次）；登出后 store 会刷新 CSRF，保持登录页可用。
- 登录、注册、模型设置请求体自动走传输加密，前端不要手工处理信封。
- 导出下载是原始响应（绕过信封），用 `window.location.href = "/api/v1/..."`。
- 类型集中在 `src/api/types.ts`，与后端 record 字段一一对应；修改 API 时同步所有使用点。

## TypeScript 与状态

- 禁止 any；后端可空字段显式 `| null`（Jackson record null → JSON null）。
- 状态放 Pinia store 或组件内 ref；跨页共享只放 store；不在前端做业务校验代替服务端（可做输入提示）。
- 修改 API 类型时同步检查所有使用点（vue-tsc 会全量检查）。

## 交互与显示

- 破坏性操作（替换导入、删除书籍/章节/档案、回退校正、清除 Key）必须用 `src/confirm.ts` 的 `askConfirm()` 二次确认，禁止 window.confirm。文案需写明后果与是否可撤销。
- 操作反馈统一用 `src/notify.ts` 的 `message`；错误显示用后端 message（中文），不要自造错误文案覆盖服务端语义。
- 未关联章节的条目：`chapterId && chapterTitle` 同时存在才可点击跳转，否则显示"未关联章节"纯文本。
- 金额显示保留 4 位小数（元）；字数用 toLocaleString。
- 面板弹窗统一使用 NModal + 内部 `.modal-panel`（宽度类：`.knowledge-dialog`、`.edit-dialog`、`.report-dialog`、`.storyboard-dialog`），复用既有暖色样式。
- CSP 已为 Naive UI 的 CSS-in-JS 放开 `style-src 'unsafe-inline'`；script-src 仍为 'self'，不要为样式以外的需求放宽 CSP。

## 验证

- `npm run build` 含 vue-tsc --noEmit，必须零类型错误（Node 22）。
- UI 改动必须用 Qoder 自带浏览器（in-app browser）走真实流程验收（方法见 docs/development.md）；headless 浏览器脚本仅用于视口仿真等自带浏览器做不到的场景。控制台零报错（导入前 /source 404、无分析结果时章节分析 404 属预期）。
- 构建产物刷新到运行中服务：见 docs/development.md 的静态资源热刷新命令。
