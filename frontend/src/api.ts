import { encryptPayload } from "./transport";

export interface Account {
  id: string;
  username: string;
}
export interface Book {
  id: string;
  title: string;
  author: string;
  createdAt: string;
  status: "empty" | "imported" | "ready";
}
export interface Source {
  id: string;
  bookId: string;
  filename: string;
  encoding: string;
  byteSize: number;
  charCount: number;
  cleaned: boolean;
  split: boolean;
  createdAt: string;
  preview: string;
}
export interface Chapter {
  id: string;
  title: string;
  position: number;
  startOffset: number;
  endOffset: number;
  charCount: number;
  confidence: "high" | "medium" | "low" | "manual" | "model";
  abnormal: "" | "TOO_SHORT" | "TOO_LONG";
  updatedAt: string;
}
export interface ChapterContent {
  chapter: Chapter;
  content: string;
}
export interface CleaningPreview {
  rules: { id: string; description: string }[];
  matches: { line: number; offset: number; text: string; ruleId: string }[];
}
export interface SearchResult {
  query: string;
  total: number;
  hits: {
    chapterId: string;
    chapterTitle: string;
    offset: number;
    snippet: string;
    matchStart: number;
    matchEnd: number;
  }[];
}
export interface ModelSettings {
  baseUrl: string;
  model: string;
  inputPrice: number;
  outputPrice: number;
  hasKey: boolean;
  updatedAt: string | null;
}
export interface AnalysisEstimate {
  chapters: number;
  inputTokens: number;
  outputTokens: number;
  cost: number;
  model: string;
  charCount: number;
}
export interface AnalysisTask {
  id: string;
  bookId: string;
  status:
    | "running"
    | "completed"
    | "partial_failed"
    | "cancelled"
    | "interrupted"
    | "budget_stopped";
  model: string;
  promptVersion: string;
  budget: number | null;
  estimate: number;
  totalChapters: number;
  doneChapters: number;
  failedChapters: number;
  inputTokens: number;
  outputTokens: number;
  cost: number;
  error: string;
  createdAt: string;
  updatedAt: string;
}
export interface AnalysisChapterRow {
  id: string;
  taskId: string;
  chapterId: string;
  position: number;
  title: string;
  status: "pending" | "done" | "failed";
  attempts: number;
  cached: boolean;
  error: string;
  inputTokens: number;
  outputTokens: number;
  elapsedMs: number;
  hasResult: boolean;
}
export interface Evidence {
  start: number;
  end: number;
}
export interface ClaimItem {
  content?: string;
  name?: string;
  note?: string;
  claimType?: "fact" | "inference" | "evaluation";
  quote?: string | null;
  evidence?: Evidence;
  unsupported?: boolean;
}
export interface ChapterAnalysisResult {
  summary: string;
  function: string;
  viewpoint: string;
  events: ClaimItem[];
  characters: ClaimItem[];
  conflict: (ClaimItem & { content: string }) | null;
  emotion: {
    from: string;
    to: string;
    trigger?: string;
    quote?: string | null;
    evidence?: Evidence;
    unsupported?: boolean;
  };
  hook: {
    content: string;
    strength: number;
    quote?: string | null;
    evidence?: Evidence;
    unsupported?: boolean;
  } | null;
}
export interface ChapterAnalysis {
  chapterId: string;
  taskId: string;
  promptVersion: string;
  result: ChapterAnalysisResult;
  source: "ai" | "user";
  stale: boolean;
  updatedAt: string | null;
  editedAt: string | null;
  aiResult: ChapterAnalysisResult | null;
  contentSha: string;
}
export interface CharacterAppearance {
  chapterId: string;
  position: number;
  title: string;
  note: string;
  quote: string;
  evidence: Evidence | null;
  unsupported: boolean;
  stale: boolean;
}
export interface CharacterCard {
  id: string;
  name: string;
  aliases: string[];
  identity: string;
  userConfirmed: boolean;
  firstAppearance: CharacterAppearance | null;
  lastAppearance: CharacterAppearance | null;
  appearances: CharacterAppearance[];
  stale: boolean;
  createdAt: string;
  updatedAt: string;
}
export interface Foreshadow {
  id: string;
  chapterId: string | null;
  chapterTitle: string;
  position: number;
  content: string;
  quote: string;
  evidence: Evidence | null;
  unsupported: boolean;
  strength: number;
  status: "suspected" | "confirmed" | "rejected";
  origin: "model" | "user";
  stale: boolean;
  createdAt: string;
  updatedAt: string;
}
export interface SplitSuggestion {
  proposals: { title: string; start: number }[];
  inputTokens: number;
  outputTokens: number;
  cost: number;
}
export interface StoryboardTask {
  id: string;
  bookId: string;
  status:
    | "running"
    | "completed"
    | "failed"
    | "cancelled"
    | "interrupted"
    | "budget_stopped";
  model: string;
  promptVersion: string;
  budget: number | null;
  estimate: number;
  totalCalls: number;
  doneCalls: number;
  inputTokens: number;
  outputTokens: number;
  cost: number;
  error: string;
  createdAt: string;
  updatedAt: string;
}
export interface StoryboardLane {
  id: string;
  name: string;
}
export interface StoryboardScene {
  index: number;
  title: string;
  summary: string;
  fromChapter: number;
  toChapter: number;
  firstChapterId: string | null;
  lane: string;
  conflict: string;
  emotion: { from: string; to: string; trigger: string };
}
export interface StoryboardBoard {
  taskId: string;
  generatedAt: string;
  model: string;
  stale: boolean;
  editedAt: string | null;
  lanes: StoryboardLane[];
  scenes: StoryboardScene[];
}
export interface StoryboardView {
  task: StoryboardTask | null;
  board: StoryboardBoard | null;
  ready: boolean;
  totalChapters: number;
  analyzedChapters: number;
  missingAnalyses: number;
  staleAnalyses: number;
  blockedReason: string;
}
export interface StoryboardEstimate {
  chapters: number;
  analyzedChapters: number;
  calls: number;
  inputTokens: number;
  outputTokens: number;
  cost: number;
  model: string;
}

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
  }
}

const ENCRYPTED_PATHS = new Set([
  "/auth/login",
  "/auth/register",
  "/model/settings",
]);

let csrf: { token: string; headerName: string } | null = null;

export async function refreshCsrf(): Promise<void> {
  csrf = await request("/auth/csrf");
}

export async function request<T>(
  path: string,
  options: RequestInit = {},
  csrfRetried = false,
): Promise<T> {
  let body = options.body;
  if (typeof body === "string" && ENCRYPTED_PATHS.has(path)) {
    try {
      body = await encryptPayload(
        `/api${path}`,
        (options.method ?? "POST").toUpperCase(),
        body,
      );
    } catch {
      throw new ApiError(0, "CRYPTO_UNAVAILABLE", "请求加密失败，请刷新页面后重试");
    }
  }
  const headers = new Headers(options.headers);
  if (body && !(body instanceof FormData))
    headers.set("Content-Type", "application/json");
  if (options.method && options.method !== "GET") {
    if (!csrf) await refreshCsrf();
    headers.set(csrf!.headerName, csrf!.token);
  }
  let response: Response;
  try {
    response = await fetch(`/api${path}`, {
      ...options,
      body,
      headers,
      credentials: "same-origin",
      cache: "no-store",
    });
  } catch {
    throw new ApiError(0, "NETWORK_ERROR", "无法连接服务，请检查网络后重试");
  }
  if (!response.ok) {
    const error = (await response.json().catch(() => ({}))) as {
      code?: string;
      message?: string;
    };
    if (
      response.status === 403 &&
      error.code === "CSRF_INVALID" &&
      !csrfRetried
    ) {
      await refreshCsrf();
      return request<T>(path, options, true);
    }
    throw new ApiError(
      response.status,
      error.code ?? "HTTP_ERROR",
      error.message ?? "操作失败，请稍后重试",
    );
  }
  return response.status === 204
    ? (undefined as T)
    : (response.json() as Promise<T>);
}

export interface ReportRef {
  chapterId: string;
  chapterTitle: string;
}

export interface ReportConclusion {
  text: string;
  refs: ReportRef[];
}

export interface ReportStage {
  index: number;
  fromPosition: number;
  toPosition: number;
  chapterIds: string[];
  summary: string;
}

export interface ReportCharacter {
  name: string;
  aliases: string[];
  identity: string;
  appearances: number;
  firstChapter: string;
  userConfirmed: boolean;
}

export interface ReportEvent {
  chapterId: string;
  chapterTitle: string;
  position: number;
  content: string;
  quote: string;
}

export interface ReportForeshadow {
  id: string;
  chapterId: string | null;
  chapterTitle: string;
  content: string;
  strength: number;
  quote: string | null;
}

export interface ReportChapterRow {
  chapterId: string;
  position: number;
  title: string;
  charCount: number;
  function: string | null;
  hookStrength: number | null;
  source: "ai" | "user" | null;
  stale: boolean;
  analyzed: boolean;
}

export interface ReportView {
  bookId: string;
  title: string;
  author: string;
  generatedAt: string;
  synopsis: string;
  stages: ReportStage[];
  characters: ReportCharacter[];
  mainEvents: ReportEvent[];
  foreshadows: ReportForeshadow[];
  chapterTable: ReportChapterRow[];
  conclusions: ReportConclusion[];
  analyzedCount: number;
  staleCount: number;
  editedAt: string | null;
}
