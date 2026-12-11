<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { NButton, NInput, NModal } from "naive-ui";
import { useRouter } from "vue-router";
import {
  ApiError,
  errorMessage,
  type TrinovelIdea,
  type TrinovelNovel,
} from "../../api";
import AppFooter from "../../components/AppFooter.vue";
import { askConfirm } from "../../confirm";
import { message } from "../../notify";
import { useAuthStore } from "../../stores/auth";
import {
  createTrinovelNovel,
  deleteTrinovelNovel,
  drawTrinovelIdea,
  listTrinovelNovels,
  updateTrinovelNovel,
} from "./trinovel.api";

const MAX_CONTENT = 2000;

const auth = useAuthStore();
const router = useRouter();
const novels = ref<TrinovelNovel[]>([]);
const loading = ref(true);
const error = ref("");

const idea = ref<TrinovelIdea | null>(null);
const drawing = ref(false);
const drawError = ref("");
const draft = ref("");
const saving = ref(false);

const viewOpen = ref(false);
const viewTarget = ref<TrinovelNovel | null>(null);
const editOpen = ref(false);
const editTarget = ref<TrinovelNovel | null>(null);
const editContent = ref("");
const editSaving = ref(false);

const draftLength = computed(() => [...draft.value].length);
const canSave = computed(
  () =>
    idea.value !== null &&
    draft.value.trim().length > 0 &&
    draftLength.value <= MAX_CONTENT,
);

function redirectIfUnauthorized(cause: unknown): boolean {
  if (cause instanceof ApiError && cause.status === 401) {
    auth.clear();
    void router.replace({ name: "login" });
    return true;
  }
  return false;
}

function date(value: string) {
  return new Intl.DateTimeFormat("zh-CN", { dateStyle: "medium" }).format(
    new Date(value),
  );
}

async function load() {
  error.value = "";
  try {
    novels.value = await listTrinovelNovels();
  } catch (cause) {
    if (redirectIfUnauthorized(cause)) {
      error.value = "登录已过期，请重新登录";
      return;
    }
    error.value = errorMessage(cause);
  } finally {
    loading.value = false;
  }
}

async function draw() {
  if (drawing.value) return;
  if (idea.value && draft.value.trim()) {
    const confirmed = await askConfirm({
      title: "换一个题目？",
      message: "当前未保存的正文会被清空，已保存的小说不受影响。",
      confirmLabel: "换题",
    });
    if (!confirmed) return;
  }
  drawing.value = true;
  drawError.value = "";
  try {
    idea.value = await drawTrinovelIdea();
    draft.value = "";
  } catch (cause) {
    if (!redirectIfUnauthorized(cause)) drawError.value = errorMessage(cause);
  } finally {
    drawing.value = false;
  }
}

async function save() {
  const current = idea.value;
  if (!current || saving.value) return;
  const content = draft.value.trim();
  if (!content) return;
  if ([...content].length > MAX_CONTENT) {
    message.error(`正文不能超过 ${MAX_CONTENT} 字`);
    return;
  }
  saving.value = true;
  try {
    const novel = await createTrinovelNovel({
      protagonist: current.protagonist,
      words: current.words,
      fragment: current.fragment,
      content,
    });
    novels.value = [novel, ...novels.value];
    idea.value = null;
    draft.value = "";
    message.success("已收进小说集");
  } catch (cause) {
    if (!redirectIfUnauthorized(cause)) message.error(errorMessage(cause));
  } finally {
    saving.value = false;
  }
}

function openView(novel: TrinovelNovel) {
  viewTarget.value = novel;
  viewOpen.value = true;
}

function openEdit(novel: TrinovelNovel) {
  editTarget.value = novel;
  editContent.value = novel.content;
  editOpen.value = true;
}

function editFromView() {
  const target = viewTarget.value;
  if (!target) return;
  viewOpen.value = false;
  openEdit(target);
}

async function saveEdit() {
  const target = editTarget.value;
  if (!target || editSaving.value) return;
  const content = editContent.value.trim();
  if (!content) return;
  if ([...content].length > MAX_CONTENT) {
    message.error(`正文不能超过 ${MAX_CONTENT} 字`);
    return;
  }
  editSaving.value = true;
  try {
    const updated = await updateTrinovelNovel(target.id, content);
    novels.value = novels.value.map((item) =>
      item.id === updated.id ? updated : item,
    );
    if (viewTarget.value?.id === updated.id) viewTarget.value = updated;
    editOpen.value = false;
    message.success("正文已更新");
  } catch (cause) {
    if (!redirectIfUnauthorized(cause)) message.error(errorMessage(cause));
  } finally {
    editSaving.value = false;
  }
}

async function removeNovel(novel: TrinovelNovel) {
  if (
    !(await askConfirm({
      title: "删除这篇三词小说？",
      message: "删除后不可恢复，正文也不会再出现在小说集里。",
      confirmLabel: "删除",
      danger: true,
    }))
  )
    return;
  try {
    await deleteTrinovelNovel(novel.id);
    novels.value = novels.value.filter((item) => item.id !== novel.id);
    if (viewTarget.value?.id === novel.id) viewOpen.value = false;
    message.success("小说已删除");
  } catch (cause) {
    if (!redirectIfUnauthorized(cause)) message.error(errorMessage(cause));
  }
}

onMounted(load);
</script>

<template>
  <main class="workspace trinovel-workspace">
    <div class="workspace-heading trinovel-heading">
      <div>
        <p class="eyebrow">THREE WORDS / A STORY</p>
        <h1>三词小说<span class="book-count">{{ novels.length }}</span></h1>
        <p class="muted">
          抽一个主人公、三个词，也许还有一片灵感碎片，然后坐下来写完它。
        </p>
      </div>
    </div>

    <section class="trinovel-draw" aria-label="抽取题目">
      <div class="trinovel-draw-head">
        <p class="eyebrow">DRAW A PROMPT</p>
        <span class="trinovel-hint">每次抽取由一次模型调用完成</span>
      </div>

      <p v-if="drawError" class="error-message" role="alert">
        {{ drawError }}
      </p>

      <div v-if="!idea" class="trinovel-draw-empty">
        <p>
          {{
            drawing
              ? "正在从堆肥堆里翻找名字和词语…"
              : "准备好后，抽一个主人公名字、三个词，以及一片随机的灵感碎片。"
          }}
        </p>
        <NButton type="primary" :loading="drawing" :disabled="drawing" @click="draw">
          {{ drawing ? "正在出题…" : "抽取题目" }}
        </NButton>
      </div>

      <template v-else>
        <div class="trinovel-prompt">
          <div class="trinovel-protagonist">
            <span class="trinovel-label">主人公</span>
            <strong>{{ idea.protagonist }}</strong>
          </div>
          <div>
            <span class="trinovel-label">三个词</span>
            <div class="trinovel-word-list">
              <span v-for="word in idea.words" :key="word" class="trinovel-word">
                {{ word }}
              </span>
            </div>
          </div>
          <div>
            <span class="trinovel-label">灵感碎片</span>
            <p v-if="idea.fragment" class="trinovel-fragment-text">
              {{ idea.fragment.content }}
            </p>
            <p v-else class="muted trinovel-fragment-empty">
              堆肥堆还空着，这次只有名字和三个词。
            </p>
          </div>
        </div>
        <div class="trinovel-draw-actions">
          <span class="muted">题目只负责开头，怎么走由你决定。</span>
          <NButton
            :disabled="drawing || saving"
            :loading="drawing"
            @click="draw"
          >
            {{ drawing ? "正在出题…" : "换一个题目" }}
          </NButton>
        </div>
      </template>
    </section>

    <form v-if="idea" class="trinovel-compose" @submit.prevent="save">
      <div class="trinovel-compose-head">
        <div>
          <p class="eyebrow">WRITE IT DOWN</p>
          <p class="muted">
            {{ idea.protagonist }} · {{ idea.words.join(" / ") }}
          </p>
        </div>
        <span class="trinovel-count">{{ draftLength }} / {{ MAX_CONTENT }}</span>
      </div>
      <label class="sr-only" for="trinovel-content">小说正文</label>
      <NInput
        v-model:value="draft"
        type="textarea"
        placeholder="让主人公走进这三个词里，写下第一句就好…"
        :autosize="{ minRows: 8, maxRows: 22 }"
        :maxlength="MAX_CONTENT"
        :disabled="saving"
        :input-props="{ id: 'trinovel-content' }"
      />
      <div class="trinovel-compose-foot">
        <p class="muted">保存后可随时回来改正文；题目与碎片会作为快照留下。</p>
        <NButton
          type="primary"
          attr-type="submit"
          :loading="saving"
          :disabled="saving || !canSave"
        >
          {{ saving ? "正在保存…" : "收进小说集" }}
        </NButton>
      </div>
    </form>

    <div class="trinovel-toolbar">
      <h2>小说集 <span>{{ novels.length }}</span></h2>
      <span class="trinovel-hint">三个词，一篇小说</span>
    </div>

    <p v-if="error" class="error-message" role="alert">{{ error }}</p>

    <section v-if="loading" class="empty-library">
      <span class="loading-line"></span>
      <p class="muted">正在翻开小说集…</p>
    </section>
    <section v-else-if="novels.length === 0" class="empty-library">
      <div class="empty-book" aria-hidden="true"><span>词</span></div>
      <p class="eyebrow">THREE WORDS, ONE STORY</p>
      <h2>还没有写下第一篇。</h2>
      <p class="muted">
        先抽一个题目，让名字和三个词替你开个头。写完保存，它会留在这里。
      </p>
    </section>
    <section v-else class="trinovel-grid" aria-label="三词小说列表">
      <article
        v-for="(novel, index) in novels"
        :key="novel.id"
        class="trinovel-card"
        role="button"
        tabindex="0"
        :aria-label="`查看三词小说：${novel.protagonist}`"
        @click="openView(novel)"
        @keydown.enter.self.prevent="openView(novel)"
        @keydown.space.self.prevent="openView(novel)"
      >
        <div class="trinovel-card-head">
          <span class="trinovel-serial"
            >NOVEL / {{ String(index + 1).padStart(2, "0") }}</span
          >
          <time class="trinovel-time" :datetime="novel.createdAt">{{
            date(novel.createdAt)
          }}</time>
        </div>
        <div class="trinovel-card-title-row">
          <h3 class="trinovel-card-title">{{ novel.protagonist }}</h3>
          <div class="trinovel-card-words">
            <span v-for="word in novel.words" :key="word" class="trinovel-card-word">
              {{ word }}
            </span>
          </div>
        </div>
        <p class="trinovel-card-content">{{ novel.content }}</p>
        <footer class="trinovel-card-footer">
          <span class="trinovel-time"
            >正文 {{ [...novel.content].length }} 字</span
          >
          <div class="trinovel-card-actions">
            <button type="button" class="text-button" @click.stop="openEdit(novel)">
              编辑
            </button>
            <button
              type="button"
              class="text-button trinovel-delete"
              @click.stop="removeNovel(novel)"
            >
              删除
            </button>
          </div>
        </footer>
      </article>
    </section>

    <AppFooter note="三个词，一篇小说" />

    <NModal v-model:show="viewOpen" :auto-focus="false">
      <div
        class="modal-panel trinovel-view-dialog"
        aria-labelledby="trinovel-view-title"
      >
        <div class="dialog-heading">
          <p class="eyebrow">THREE WORD NOVEL</p>
          <button
            class="close-button"
            aria-label="关闭小说详情"
            @click="viewOpen = false"
          >
            ×
          </button>
        </div>
        <h2 id="trinovel-view-title" class="sr-only">三词小说详情</h2>
        <template v-if="viewTarget">
          <div class="trinovel-view-prompt">
            <strong class="trinovel-view-name">{{ viewTarget.protagonist }}</strong>
            <span v-for="word in viewTarget.words" :key="word" class="trinovel-word">
              {{ word }}
            </span>
          </div>
          <p v-if="viewTarget.fragment" class="trinovel-view-fragment">
            当时的碎片：{{ viewTarget.fragment.content }}
          </p>
          <p class="trinovel-view-content">{{ viewTarget.content }}</p>
          <footer class="trinovel-view-footer">
            <time class="trinovel-time" :datetime="viewTarget.createdAt"
              >写于 {{ date(viewTarget.createdAt) }}</time
            >
            <NButton type="primary" size="small" @click="editFromView">
              去编辑
            </NButton>
          </footer>
        </template>
      </div>
    </NModal>

    <NModal
      v-model:show="editOpen"
      :mask-closable="!editSaving"
      :close-on-esc="!editSaving"
      :auto-focus="false"
    >
      <div
        class="modal-panel trinovel-edit-dialog"
        aria-labelledby="trinovel-edit-title"
      >
        <div class="dialog-heading">
          <p class="eyebrow">EDIT NOVEL</p>
          <button
            class="close-button"
            aria-label="关闭编辑"
            :disabled="editSaving"
            @click="editOpen = false"
          >
            ×
          </button>
        </div>
        <h2 id="trinovel-edit-title">修改小说正文</h2>
        <form class="stack dialog-form" @submit.prevent="saveEdit">
          <label>
            正文
            <NInput
              v-model:value="editContent"
              type="textarea"
              :autosize="{ minRows: 8, maxRows: 18 }"
              :maxlength="MAX_CONTENT"
              show-count
              :disabled="editSaving"
            />
          </label>
          <div class="dialog-actions">
            <NButton :disabled="editSaving" @click="editOpen = false">
              取消
            </NButton>
            <NButton
              type="primary"
              attr-type="submit"
              :loading="editSaving"
              :disabled="editSaving || !editContent.trim()"
            >
              {{ editSaving ? "正在保存…" : "保存修改" }}
            </NButton>
          </div>
        </form>
      </div>
    </NModal>
  </main>
</template>
