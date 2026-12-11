export interface Account {
  id: string;
  username: string;
}

export interface HealthStatus {
  status: string;
  version: string;
}

export interface Book {
  id: string;
  title: string;
  author: string;
  createdAt: string;
  status: "empty" | "imported" | "ready";
}

export interface Inspiration {
  id: string;
  content: string;
  tags: string[];
  createdAt: string;
  updatedAt: string;
}

export interface TrinovelFragment {
  id: string;
  content: string;
}

export interface TrinovelIdea {
  protagonist: string;
  words: string[];
  fragment: TrinovelFragment | null;
}

export interface TrinovelNovel {
  id: string;
  protagonist: string;
  words: string[];
  fragment: TrinovelFragment | null;
  content: string;
  createdAt: string;
  updatedAt: string;
}

export interface TrinovelNovelInput {
  protagonist: string;
  words: string[];
  fragment: TrinovelFragment | null;
  content: string;
}

export interface SourceView {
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
  contentSha: string;
  confidence: "high" | "medium" | "low" | "manual";
  abnormal: "" | "TOO_SHORT" | "TOO_LONG";
}

export interface ChapterContent {
  chapter: Chapter;
  content: string;
}

export interface CleaningMatch {
  line: number;
  offset: number;
  text: string;
  ruleId: string;
}

export interface CleaningPreview {
  rules: { id: string; description: string }[];
  matches: CleaningMatch[];
}

export interface ModelSettingsView {
  baseUrl: string;
  model: string;
  inputPrice: number;
  outputPrice: number;
  hasKey: boolean;
  updatedAt: string;
}

export interface ModelTestResult {
  ok: boolean;
  elapsedMs: number;
  model: string;
}

export interface ModelOption {
  model: string;
  inputPrice: number;
  outputPrice: number;
}

export interface ModelOptionList {
  models: ModelOption[];
}

export type AnalysisTaskStatus =
  | "RUNNING"
  | "SUCCEEDED"
  | "FAILED"
  | "CANCELED";

export type ChapterAnalysisStatus =
  | "PENDING"
  | "RUNNING"
  | "SUCCEEDED"
  | "FAILED"
  | "CACHED";

export interface AnalysisTask {
  id: string;
  status: AnalysisTaskStatus;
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

export interface ChapterStatus {
  chapterId: string;
  title: string;
  position: number;
  status: ChapterAnalysisStatus;
  attempts: number;
  cached: boolean;
  inputTokens: number;
  outputTokens: number;
  elapsedMs: number;
  error: string;
  stale: boolean;
  updatedAt: string;
}

export interface AnalysisOverview {
  task: AnalysisTask | null;
  chapters: ChapterStatus[];
  ready: boolean;
  analyzed: number;
  unanalyzed: number;
  stale: number;
}

export interface AnalysisEstimate {
  chapters: number;
  calls: number;
  inputTokens: number;
  outputTokens: number;
  cost: number;
}

export type SceneType =
  | "normal"
  | "flashback"
  | "dream"
  | "letter"
  | "retelling"
  | "embedded";

export type SceneFunction = "铺垫" | "推进" | "转折" | "高潮" | "收束" | "过渡";

export type ClaimType = "fact" | "inference" | "evaluation";

export interface SceneEvent {
  content: string;
  claimType: ClaimType;
  quote: string | null;
}

export interface SceneCharacter {
  name: string;
  note: string;
  quote: string | null;
}

export interface Emotion {
  from: string;
  to: string;
  trigger: string;
}

export interface Hook {
  content: string;
  strength: number;
}

export interface SceneAnalysis {
  title: string;
  type: SceneType;
  summary: string;
  function: SceneFunction;
  viewpoint: string;
  events: SceneEvent[];
  characters: SceneCharacter[];
  conflict: string | null;
  emotion: Emotion;
  hook: Hook | null;
}

export interface SegmentView {
  chapterId: string;
  chapterTitle: string;
  position: number;
  startOffset: number;
  endOffset: number;
  charCount: number;
  linked: boolean;
}

export interface SceneView {
  id: string;
  ordinal: number;
  type: SceneType;
  segments: SegmentView[];
  analysis: SceneAnalysis;
  edited: boolean;
  editStale: boolean;
  sourceSha: string;
}

export interface SceneCatalog {
  scenes: SceneView[];
  warnings: string[];
}

export interface SceneOverrides {
  title?: string;
  summary?: string;
  function?: SceneFunction;
  conflict?: string | null;
  emotion?: Emotion;
  hook?: Hook | null;
  events?: { content: string }[];
  characters?: { note: string }[];
}

export interface SceneEditInput {
  baseSourceSha: string;
  overrides: SceneOverrides;
}

export type StoryboardTaskStatus =
  | "RUNNING"
  | "SUCCEEDED"
  | "FAILED"
  | "CANCELED";

export interface StoryboardTask {
  id: string;
  status: StoryboardTaskStatus;
  model: string;
  promptVersion: string;
  budget: number | null;
  estimate: number;
  totalScenes: number;
  doneScenes: number;
  inputTokens: number;
  outputTokens: number;
  cost: number;
  error: string;
  createdAt: string;
  updatedAt: string;
}

export interface StoryboardEstimate {
  sceneCount: number;
  calls: number;
  inputTokens: number;
  outputTokens: number;
  cost: number;
}

export interface StoryboardLane {
  id: string;
  name: string;
}

export interface StoryboardGroup {
  id: string;
  name: string;
  sceneIds: string[];
}

export interface StoryboardScene {
  id: string;
  ordinal: number;
  title: string;
  type: SceneType;
  fromChapter: number;
  toChapter: number;
  firstChapterId?: string;
  conflict: string | null;
  emotion: Emotion;
  lane: string;
  groupId?: string;
}

export interface StoryboardBoard {
  taskId: string;
  generatedAt: string;
  model: string;
  stale: boolean;
  editedAt: string | null;
  lanes: StoryboardLane[];
  scenes: StoryboardScene[];
  groups: StoryboardGroup[];
}

export interface StoryboardView {
  task: StoryboardTask | null;
  board: StoryboardBoard | null;
  ready: boolean;
  totalChapters: number;
  analyzedChapters: number;
  sceneCount: number;
  missingAnalyses: number;
  staleAnalyses: number;
  blockedReason: string;
}

export interface StoryboardEditInput {
  lanes: { id: string; name: string }[];
  assignments: { sceneId: string; lane: string }[];
  groups: StoryboardGroup[];
}
