<script setup lang="ts">
import { ref } from "vue";
import { NModal } from "naive-ui";
import StrengthMeter from "../workspace/components/StrengthMeter.vue";
import { askConfirm } from "../../confirm";
import { request, type ReportView } from "../../api";

const props = defineProps<{ bookId: string }>();
const emit = defineEmits<{ locate: [chapterId: string] }>();

const show = ref(false);
const report = ref<ReportView | null>(null);
const loading = ref(false);
const busy = ref(false);
const editing = ref(false);
const error = ref("");
const notice = ref("");
const draftSynopsis = ref("");
const draftStages = ref<string[]>([]);
const draftConclusions = ref<string[]>([]);
const quotes = ref(false);
const excerpts = ref(false);

async function load() {
  loading.value = true;
  error.value = "";
  try {
    report.value = await request<ReportView>(`/books/${props.bookId}/report`);
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : "报告加载失败";
  } finally {
    loading.value = false;
  }
}

function open() {
  editing.value = false;
  notice.value = "";
  show.value = true;
  void load();
}

function close() {
  show.value = false;
}

function startEdit() {
  if (!report.value) return;
  draftSynopsis.value = report.value.synopsis;
  draftStages.value = report.value.stages.map((stage) => stage.summary);
  draftConclusions.value = report.value.conclusions.map((item) => item.text);
  editing.value = true;
  error.value = "";
}

async function saveEdit() {
  if (busy.value || !report.value) return;
  busy.value = true;
  error.value = "";
  try {
    report.value = await request<ReportView>(`/books/${props.bookId}/report/edit`, {
      method: "PUT",
      body: JSON.stringify({
        synopsis: draftSynopsis.value,
        stages: draftStages.value.map((summary, index) => ({ index, summary })),
        conclusions: draftConclusions.value.map((text, index) => ({ index, text })),
      }),
    });
    editing.value = false;
    notice.value = "报告编辑已保存，导出将使用编辑后的内容";
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : "保存失败";
  } finally {
    busy.value = false;
  }
}

async function resetEdit() {
  if (busy.value) return;
  if (
    !(await askConfirm({
      title: "恢复自动生成的报告？",
      message: "报告的人工编辑会被丢弃，恢复到自动聚合内容。",
      confirmLabel: "恢复自动生成",
      danger: true,
    }))
  )
    return;
  busy.value = true;
  error.value = "";
  try {
    report.value = await request<ReportView>(`/books/${props.bookId}/report/edit`, {
      method: "DELETE",
    });
    editing.value = false;
    notice.value = "已恢复自动生成的报告";
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : "恢复失败";
  } finally {
    busy.value = false;
  }
}

function download(kind: "report.md" | "data.json") {
  window.location.href =
    `/api/v1/books/${props.bookId}/export/${kind}?quotes=${quotes.value}&excerpts=${excerpts.value}`;
}

function jump(chapterId: string) {
  emit("locate", chapterId);
  close();
}

defineExpose({ open, close });
</script>

<template>
  <NModal
    v-model:show="show"
    :mask-closable="!busy"
    :close-on-esc="!busy"
    :auto-focus="false"
  >
    <div class="modal-panel report-dialog" aria-labelledby="report-title">
    <div class="dialog-heading">
      <p class="eyebrow">REPORT &amp; EXPORT</p>
      <button class="close-button" aria-label="关闭报告" @click="close">×</button>
    </div>
    <h2 id="report-title">《{{ report?.title ?? "" }}》拆书报告</h2>
    <p v-if="loading" class="muted">正在聚合全书报告…</p>
    <template v-else-if="report">
      <p class="analysis-meta">
        <span class="badge ok">已拆解 {{ report.analyzedCount }}/{{ report.chapterTable.length }}</span>
        <span v-if="report.staleCount" class="badge warn">待更新 {{ report.staleCount }} 章</span>
        <span v-if="report.editedAt" class="badge vermilion">人工编辑</span>
        <button v-if="!editing" class="text-button" :disabled="busy" @click="startEdit">
          编辑报告
        </button>
        <button
          v-if="report.editedAt && !editing"
          class="text-button"
          :disabled="busy"
          @click="resetEdit"
        >
          恢复自动生成
        </button>
        <template v-if="editing">
          <button class="text-button" :disabled="busy" @click="saveEdit">保存编辑</button>
          <button class="text-button" :disabled="busy" @click="editing = false">取消</button>
        </template>
      </p>
      <p v-if="error" class="error-message" role="alert">{{ error }}</p>
      <p v-if="notice" class="success-message" role="status">{{ notice }}</p>
      <div class="knowledge-toolbar">
        <label class="check-label"
          ><input v-model="quotes" type="checkbox" />含证据引用</label
        >
        <label class="check-label"
          ><input v-model="excerpts" type="checkbox" />含短摘录（60 字/章）</label
        >
        <button class="secondary-button" @click="download('report.md')">导出 Markdown</button>
        <button class="secondary-button" @click="download('data.json')">导出 JSON</button>
      </div>
      <div class="report-body">
        <section>
          <h3>全书梗概</h3>
          <textarea v-if="editing" v-model="draftSynopsis" rows="4" maxlength="2000"></textarea>
          <p v-else>{{ report.synopsis }}</p>
        </section>
        <section>
          <h3>阶段摘要</h3>
          <div v-for="(stage, index) in report.stages" :key="stage.index" class="report-stage">
            <h4>阶段 {{ stage.index + 1 }}（第 {{ stage.fromPosition + 1 }}–{{ stage.toPosition + 1 }} 章）</h4>
            <textarea
              v-if="editing"
              v-model="draftStages[index]"
              rows="3"
              maxlength="6000"
            ></textarea>
            <p v-else>{{ stage.summary }}</p>
          </div>
        </section>
        <section>
          <h3>主要人物</h3>
          <p v-if="report.characters.length === 0" class="muted">暂无人物档案。</p>
          <ul v-else class="knowledge-list">
            <li v-for="character in report.characters" :key="character.name">
              <strong>{{ character.name }}</strong>
              <span v-if="character.aliases.length" class="muted">（{{ character.aliases.join("、") }}）</span>
              {{ character.identity || "身份待补充" }} · 出场 {{ character.appearances }} 章
              <template v-if="character.firstChapter"> · 首次《{{ character.firstChapter }}》</template>
              · {{ character.userConfirmed ? "已确认" : "未确认" }}
            </li>
          </ul>
        </section>
        <section>
          <h3>主线事件</h3>
          <p v-if="report.mainEvents.length === 0" class="muted">暂无事实类事件。</p>
          <ul v-else class="knowledge-list">
            <li v-for="(event, index) in report.mainEvents" :key="index">
              {{ event.content }}
              <button class="text-button" @click="jump(event.chapterId)">
                《{{ event.chapterTitle }}》
              </button>
            </li>
          </ul>
        </section>
        <section>
          <h3>伏笔清单（已确认）</h3>
          <p v-if="report.foreshadows.length === 0" class="muted">暂无已确认伏笔。</p>
          <ul v-else class="knowledge-list">
            <li v-for="shadow in report.foreshadows" :key="shadow.id">
              {{ shadow.content }}
              <StrengthMeter :value="shadow.strength" />
              <button v-if="shadow.chapterId && shadow.chapterTitle" class="text-button" @click="jump(shadow.chapterId)">
                《{{ shadow.chapterTitle }}》
              </button>
              <span v-else class="muted">未关联章节</span>
            </li>
          </ul>
        </section>
        <section>
          <h3>章节功能表</h3>
          <div class="report-table-scroll">
            <table class="report-table">
              <thead>
                <tr><th>章</th><th>标题</th><th>字数</th><th>功能</th><th>钩子</th><th>来源</th><th>状态</th></tr>
              </thead>
              <tbody>
                <tr v-for="row in report.chapterTable" :key="row.chapterId">
                  <td>{{ row.position + 1 }}</td>
                  <td>
                    <button class="text-button" @click="jump(row.chapterId)">{{ row.title }}</button>
                  </td>
                  <td>{{ row.charCount }}</td>
                  <td>{{ row.function ?? "未拆解" }}</td>
                  <td>
                    <StrengthMeter
                      v-if="row.hookStrength !== null"
                      :value="row.hookStrength"
                    />
                    <template v-else>-</template>
                  </td>
                  <td>{{ row.source === "user" ? "人工校正" : row.source === "ai" ? "AI 原版" : "-" }}</td>
                  <td>{{ !row.analyzed ? "未拆解" : row.stale ? "待更新" : "正常" }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
        <section>
          <h3>结论</h3>
          <ol class="report-conclusions">
            <li v-for="(conclusion, index) in report.conclusions" :key="index">
              <textarea
                v-if="editing"
                v-model="draftConclusions[index]"
                rows="2"
                maxlength="300"
              ></textarea>
              <template v-else>{{ conclusion.text }}</template>
              <span v-for="ref in conclusion.refs" :key="ref.chapterId">
                <button class="text-button" @click="jump(ref.chapterId)">《{{ ref.chapterTitle }}》</button>
              </span>
            </li>
          </ol>
        </section>
      </div>
    </template>
    <p v-else-if="error" class="error-message" role="alert">{{ error }}</p>
    </div>
  </NModal>
</template>