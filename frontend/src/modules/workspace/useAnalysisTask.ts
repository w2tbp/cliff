import { onUnmounted, ref, watch, type Ref } from "vue";
import {
  ApiError,
  request,
  type AnalysisChapterRow,
  type AnalysisEstimate,
  type AnalysisTask,
  type ChapterAnalysis,
  type ChapterContent,
} from "../../api";
import { askConfirm } from "../../confirm";

interface AnalysisOptions {
  bookId: string;
  current: Ref<ChapterContent | null>;
  run: (action: () => Promise<void>) => Promise<void>;
  report: (cause: unknown) => void;
  error: Ref<string>;
  notice: Ref<string>;
}

export function useAnalysisTask(options: AnalysisOptions) {
  const showAnalysis = ref(false);
  const task = ref<AnalysisTask | null>(null);
  const rows = ref<AnalysisChapterRow[]>([]);
  const estimate = ref<AnalysisEstimate | null>(null);
  const budget = ref<string | number>("");
  const chapterAnalysis = ref<ChapterAnalysis | null>(null);
  let pollTimer: number | undefined;

  function schedulePoll() {
    window.clearTimeout(pollTimer);
    if (task.value?.status === "running") {
      pollTimer = window.setTimeout(() => void loadAnalysis(true), 3000);
    }
  }

  function stopPoll() {
    window.clearTimeout(pollTimer);
  }

  async function loadAnalysis(silent = false) {
    const previousStatus = task.value?.status;
    try {
      const data = await request<{
        task: AnalysisTask | null;
        chapters: AnalysisChapterRow[];
      }>(`/books/${options.bookId}/analysis`);
      task.value = data.task;
      rows.value = data.chapters;
      if (previousStatus === "running" && task.value?.status !== "running")
        await loadChapterAnalysis();
    } catch (cause) {
      if (!silent) options.report(cause);
    }
    schedulePoll();
  }

  async function loadChapterAnalysis() {
    chapterAnalysis.value = null;
    if (!showAnalysis.value || !options.current.value) return;
    try {
      chapterAnalysis.value = await request<ChapterAnalysis>(
        `/books/${options.bookId}/analysis/chapters/${options.current.value.chapter.id}`,
      );
    } catch (cause) {
      if (!(cause instanceof ApiError && cause.code === "ANALYSIS_NOT_FOUND"))
        options.report(cause);
    }
  }

  async function loadEstimate() {
    await options.run(async () => {
      estimate.value = await request<AnalysisEstimate>(
        `/books/${options.bookId}/analysis/estimate`,
        { method: "POST" },
      );
    });
  }

  async function start() {
    const raw = String(budget.value ?? "").trim();
    const budgetValue = raw ? Number(raw) : null;
    if (
      budgetValue !== null &&
      (!Number.isFinite(budgetValue) || budgetValue <= 0)
    ) {
      options.error.value = "预算需为正数（元）";
      return;
    }
    await options.run(async () => {
      task.value = await request<AnalysisTask>(
        `/books/${options.bookId}/analysis/start`,
        { method: "POST", body: JSON.stringify({ budget: budgetValue }) },
      );
      options.notice.value = "分析任务已启动，可离开页面，进度会持续保存";
      await loadAnalysis();
    });
  }

  async function cancel() {
    if (!task.value) return;
    await options.run(async () => {
      task.value = await request<AnalysisTask>(
        `/books/${options.bookId}/analysis/${task.value!.id}/cancel`,
        { method: "POST" },
      );
      options.notice.value = "任务已取消，已完成结果保留";
      await loadAnalysis();
    });
  }

  async function retry() {
    if (!task.value) return;
    await options.run(async () => {
      task.value = await request<AnalysisTask>(
        `/books/${options.bookId}/analysis/${task.value!.id}/retry`,
        { method: "POST" },
      );
      options.notice.value = "已重新执行未完成章节";
      await loadAnalysis();
    });
  }

  async function revert() {
    if (!options.current.value) return;
    if (
      !(await askConfirm({
        title: "回退人工校正？",
        message: "本章将恢复为 AI 原版结果，当前人工修改会丢失。",
        confirmLabel: "回退校正",
        danger: true,
      }))
    )
      return;
    await options.run(async () => {
      await request(
        `/books/${options.bookId}/analysis/chapters/${options.current.value!.chapter.id}/edit`,
        { method: "DELETE" },
      );
      options.notice.value = "已回退到 AI 原版结果";
      await loadChapterAnalysis();
    });
  }

  function resetTask() {
    task.value = null;
    estimate.value = null;
  }

  watch(
    () => options.current.value?.chapter.id,
    () => void loadChapterAnalysis(),
  );

  onUnmounted(stopPoll);

  return {
    showAnalysis,
    task,
    estimate,
    budget,
    chapterAnalysis,
    loadAnalysis,
    loadChapterAnalysis,
    loadEstimate,
    start,
    cancel,
    retry,
    revert,
    resetTask,
    stopPoll,
  };
}
