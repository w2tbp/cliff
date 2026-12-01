<script setup lang="ts">
import { computed } from "vue";
import StrengthMeter from "./StrengthMeter.vue";
import type {
  AnalysisEstimate,
  AnalysisTask,
  ChapterAnalysis,
  ChapterContent,
  ClaimItem,
} from "../../../api";

const props = defineProps<{
  current: ChapterContent | null;
  task: AnalysisTask | null;
  analysis: ChapterAnalysis | null;
  estimate: AnalysisEstimate | null;
  budget: string | number;
  busy: boolean;
}>();

const emit = defineEmits<{
  collapse: [];
  cancel: [];
  retry: [];
  reset: [];
  "load-estimate": [];
  start: [];
  edit: [];
  revert: [];
  "open-evidence": [item: { evidence?: { start: number; end: number } }];
  "update:budget": [value: string];
}>();

const taskStatusLabel: Record<AnalysisTask["status"], string> = {
  running: "运行中",
  completed: "已完成",
  partial_failed: "部分失败",
  cancelled: "已取消",
  interrupted: "已中断",
  budget_stopped: "达预算上限",
};
const claimTypeLabel: Record<string, string> = {
  fact: "事实",
  inference: "推断",
  evaluation: "评价",
};
const functionClassMap: Record<string, string> = {
  铺垫: "fn-setup",
  升级: "fn-rise",
  推进: "fn-rise",
  转折: "fn-turn",
  高潮: "fn-climax",
  过渡: "fn-bridge",
  收束: "fn-payoff",
  回收: "fn-payoff",
};
const functionCodeMap: Record<string, string> = {
  铺垫: "SETUP",
  升级: "RISE",
  推进: "PUSH",
  转折: "TURN",
  高潮: "CLIMAX",
  过渡: "BRIDGE",
  收束: "CLOSE",
  回收: "PAYOFF",
};

function functionClass(value: string): string {
  return functionClassMap[value] ?? "fn-default";
}

function functionCode(value: string): string {
  return functionCodeMap[value] ?? "NOTE";
}

function claimClass(item: ClaimItem): string {
  return item.unsupported ? "unsupported" : (item.claimType ?? "fact");
}

const taskProgress = computed(() => {
  const task = props.task;
  if (!task || task.totalChapters === 0) return 0;
  return Math.round((task.doneChapters / task.totalChapters) * 100);
});

function onBudgetInput(event: Event) {
  emit("update:budget", (event.target as HTMLInputElement).value);
}
</script>

<template>
  <aside class="analysis-panel" aria-label="AI 拆解">
    <div class="analysis-heading">
      <div>
        <p class="sheet-kicker">ANALYSIS SHEET</p>
        <h3>拆解单</h3>
      </div>
      <button class="text-button" @click="emit('collapse')">收起</button>
    </div>
    <section class="task-card">
      <template v-if="task">
        <p>
          <span
            class="badge"
            :class="{
              ok: task.status === 'completed',
              warn: task.status !== 'completed',
            }"
            >{{ taskStatusLabel[task.status] }}</span
          >
          <span class="muted">
            {{ task.doneChapters }}/{{ task.totalChapters }} 章<template
              v-if="task.failedChapters > 0"
            >
              · 失败 {{ task.failedChapters }}</template
            >
          </span>
        </p>
        <div
          class="task-progress"
          role="progressbar"
          :aria-valuenow="taskProgress"
          aria-valuemin="0"
          aria-valuemax="100"
          :aria-label="`分析进度 ${taskProgress}%`"
        >
          <i
            :style="{ width: taskProgress + '%' }"
            :class="{ failed: task.failedChapters > 0 }"
          ></i>
        </div>
        <p class="muted">
          实际 {{ task.cost.toFixed(4) }} 元 / 预估
          {{ task.estimate.toFixed(4) }} 元<template v-if="task.budget !== null">
            · 上限 {{ task.budget }} 元</template
          >
        </p>
        <p class="muted">
          token：输入 {{ task.inputTokens.toLocaleString() }} / 输出
          {{ task.outputTokens.toLocaleString() }}
        </p>
        <p v-if="task.error" class="error-message">
          {{ task.error }}
        </p>
        <div class="prepare-actions">
          <button
            v-if="task.status === 'running'"
            class="secondary-button"
            :disabled="busy"
            @click="emit('cancel')"
          >
            取消任务
          </button>
          <button
            v-if="
              ['partial_failed', 'interrupted', 'cancelled'].includes(task.status)
            "
            class="secondary-button"
            :disabled="busy"
            @click="emit('retry')"
          >
            续跑未完成章节
          </button>
          <button
            v-if="task.status === 'budget_stopped'"
            class="secondary-button"
            :disabled="busy"
            @click="emit('reset')"
          >
            调整预算并发起新任务
          </button>
        </div>
      </template>
      <template v-else>
        <p class="muted">需先在右上角「模型设置」填写 Key。</p>
        <div v-if="estimate" class="estimate-card">
          <p>
            预估：{{ estimate.chapters }} 章 · 输入
            {{ estimate.inputTokens.toLocaleString() }} token · 输出
            {{ estimate.outputTokens.toLocaleString() }} token
          </p>
          <p>
            约 <strong>{{ estimate.cost.toFixed(4) }}</strong> 元（{{
              estimate.model
            }}）
          </p>
        </div>
        <label class="budget-label"
          >费用上限（元，选填）<input
            :value="budget"
            type="number"
            min="0.01"
            step="0.01"
            placeholder="不限"
            :disabled="busy"
            @input="onBudgetInput"
        /></label>
        <div class="prepare-actions">
          <button
            class="secondary-button"
            :disabled="busy"
            @click="emit('load-estimate')"
          >
            成本预估
          </button>
          <button
            class="primary-button"
            :disabled="busy"
            @click="emit('start')"
          >
            启动分析
          </button>
        </div>
      </template>
    </section>
    <section v-if="current" :key="current.chapter.id" class="chapter-analysis">
      <template v-if="analysis">
        <header class="analysis-sheet-head">
          <div class="sheet-id">
            <p class="sheet-kicker">CHAPTER ASSAY</p>
            <h4>{{ current.chapter.title }}</h4>
            <p class="analysis-meta">
              <span
                class="badge"
                :class="{ vermilion: analysis.source === 'user' }"
                >{{ analysis.source === "user" ? "人工校正" : "AI 原版" }}</span
              >
              <span v-if="analysis.stale" class="badge warn"
                >待更新：章节文本已变化</span
              >
              <button
                class="text-button"
                :disabled="busy"
                @click="emit('edit')"
              >
                校正
              </button>
              <button
                v-if="analysis.source === 'user'"
                class="text-button"
                :disabled="busy"
                @click="emit('revert')"
              >
                回退 AI 原版
              </button>
            </p>
          </div>
          <dl class="readout" aria-label="本章读数">
            <div class="readout-cell">
              <dt>功能</dt>
              <dd>
                <span
                  class="function-stamp"
                  :class="functionClass(analysis.result.function)"
                  >{{ analysis.result.function
                  }}<em>{{ functionCode(analysis.result.function) }}</em></span
                >
              </dd>
            </div>
            <div class="readout-cell">
              <dt>视角</dt>
              <dd>{{ analysis.result.viewpoint }}</dd>
            </div>
            <div class="readout-cell">
              <dt>事件</dt>
              <dd class="readout-num">
                {{ analysis.result.events.length }}
              </dd>
            </div>
            <div class="readout-cell">
              <dt>钩子</dt>
              <dd class="readout-num">
                {{ analysis.result.hook?.strength ?? "—"
                }}<small v-if="analysis.result.hook">/5</small>
              </dd>
            </div>
          </dl>
        </header>
        <p class="analysis-summary">
          {{ analysis.result.summary }}
        </p>
        <section class="sheet-block">
          <div class="sheet-label">
            <h5>事件</h5>
            <span>EVENTS</span><i></i><b>{{ analysis.result.events.length }}</b>
          </div>
          <div class="claim-legend" aria-hidden="true">
            <span><i class="claim-dot fact"></i>事实</span>
            <span><i class="claim-dot inference"></i>推断</span>
            <span><i class="claim-dot evaluation"></i>评价</span>
          </div>
          <ol class="event-rail">
            <li
              v-for="(event, index) in analysis.result.events"
              :key="index"
            >
              <span
                class="event-tick"
                :class="claimClass(event)"
                aria-hidden="true"
              ></span>
              <span class="event-index" aria-hidden="true">{{
                String(index + 1).padStart(2, "0")
              }}</span>
              <div class="event-body">
                <p class="event-content">{{ event.content }}</p>
                <div class="event-meta">
                  <span class="claim-tag" :class="claimClass(event)">{{
                    event.unsupported
                      ? "无证据"
                      : claimTypeLabel[event.claimType ?? "fact"]
                  }}</span>
                  <button
                    v-if="event.evidence"
                    class="text-button evidence-link"
                    @click="emit('open-evidence', event)"
                  >
                    原文 ↗
                  </button>
                </div>
              </div>
            </li>
          </ol>
          <p v-if="analysis.result.events.length === 0" class="muted">
            本章未提取到事件。
          </p>
        </section>
        <section class="sheet-block">
          <div class="sheet-label">
            <h5>人物</h5>
            <span>CAST</span><i></i><b>{{ analysis.result.characters.length }}</b>
          </div>
          <ul class="cast-table">
            <li
              v-for="(person, index) in analysis.result.characters"
              :key="index"
            >
              <span class="cast-initial" aria-hidden="true">{{
                (person.name ?? "？").slice(0, 1)
              }}</span>
              <div class="cast-body">
                <strong>{{ person.name }}</strong>
                <span>{{ person.note }}</span>
              </div>
              <button
                v-if="person.evidence"
                class="text-button evidence-link"
                @click="emit('open-evidence', person)"
              >
                原文 ↗
              </button>
            </li>
          </ul>
        </section>
        <section v-if="analysis.result.conflict" class="sheet-block">
          <div class="sheet-label">
            <h5>冲突</h5>
            <span>CONFLICT</span><i></i>
          </div>
          <div class="conflict-card">
            <p>{{ analysis.result.conflict.content }}</p>
            <button
              v-if="analysis.result.conflict.evidence"
              class="text-button evidence-link"
              @click="emit('open-evidence', analysis.result.conflict)"
            >
              原文 ↗
            </button>
          </div>
        </section>
        <section class="sheet-block">
          <div class="sheet-label">
            <h5>情绪</h5>
            <span>EMOTION</span><i></i>
          </div>
          <div class="emotion-scale">
            <div class="emotion-ends">
              <span class="emotion-state"
                ><em>起</em>{{ analysis.result.emotion.from }}</span
              >
              <span class="emotion-arrow" aria-hidden="true">→</span>
              <span class="emotion-state to"
                ><em>落</em>{{ analysis.result.emotion.to }}</span
              >
            </div>
            <div class="emotion-bar" aria-hidden="true">
              <i v-for="tick in 24" :key="tick"></i>
            </div>
            <p
              v-if="analysis.result.emotion.trigger"
              class="emotion-trigger"
            >
              <span>触发</span>{{ analysis.result.emotion.trigger }}
              <button
                v-if="analysis.result.emotion.evidence"
                class="text-button evidence-link"
                @click="emit('open-evidence', analysis.result.emotion)"
              >
                原文 ↗
              </button>
            </p>
          </div>
        </section>
        <section v-if="analysis.result.hook" class="sheet-block">
          <div class="sheet-label">
            <h5>章末钩子</h5>
            <span>HOOK</span><i></i>
          </div>
          <div class="hook-card">
            <div class="hook-readout">
              <strong>{{ analysis.result.hook.strength }}</strong
              ><span>/ 5</span>
              <p>强度读数</p>
            </div>
            <div class="hook-body">
              <StrengthMeter :value="analysis.result.hook.strength" />
              <p>{{ analysis.result.hook.content }}</p>
              <button
                v-if="analysis.result.hook.evidence"
                class="text-button evidence-link"
                @click="emit('open-evidence', analysis.result.hook)"
              >
                原文 ↗
              </button>
            </div>
          </div>
        </section>
      </template>
      <p v-else class="muted">本章暂无分析结果；启动任务后按章生成。</p>
    </section>
    <p v-else class="muted">选择章节后在此查看拆解结果。</p>
  </aside>
</template>
