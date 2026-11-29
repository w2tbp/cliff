<script setup lang="ts">
import { ref } from "vue";
import { NModal } from "naive-ui";
import StrengthMeter from "../workspace/components/StrengthMeter.vue";
import { askConfirm } from "../../confirm";
import {
  request,
  type Chapter,
  type CharacterCard,
  type Foreshadow,
} from "../../api";

const props = defineProps<{ bookId: string }>();
const emit = defineEmits<{
  locate: [chapterId: string, start: number, end: number];
}>();

const show = ref(false);
const tab = ref<"characters" | "foreshadows">("characters");
const cards = ref<CharacterCard[]>([]);
const foreshadows = ref<Foreshadow[]>([]);
const chapters = ref<Chapter[]>([]);
const filter = ref<"all" | Foreshadow["status"]>("all");
const loading = ref(false);
const busy = ref(false);
const error = ref("");
const notice = ref("");
const expanded = ref<Set<string>>(new Set());
const editingCard = ref<CharacterCard | null>(null);
const cardForm = ref({ name: "", aliases: "", identity: "" });
const creatingCard = ref(false);
const mergeTarget = ref<Record<string, string>>({});
const editingForeshadow = ref<Foreshadow | null>(null);
const foreshadowForm = ref({
  content: "",
  chapterId: "",
  quote: "",
  strength: 3,
});
const creatingForeshadow = ref(false);

const statusLabel: Record<Foreshadow["status"], string> = {
  suspected: "疑似",
  confirmed: "已确认",
  rejected: "已否定",
};

function report(cause: unknown) {
  error.value = cause instanceof Error ? cause.message : "操作失败，请重试";
}

async function open() {
  show.value = true;
  await refresh();
}

function close() {
  show.value = false;
}

defineExpose({ open, close });

async function refresh() {
  loading.value = true;
  error.value = "";
  try {
    const [people, shadows, chapterList] = await Promise.all([
      request<CharacterCard[]>(`/books/${props.bookId}/knowledge/characters`),
      request<Foreshadow[]>(`/books/${props.bookId}/knowledge/foreshadows`),
      request<Chapter[]>(`/books/${props.bookId}/chapters`),
    ]);
    cards.value = people;
    foreshadows.value = shadows;
    chapters.value = chapterList;
  } catch (cause) {
    report(cause);
  } finally {
    loading.value = false;
  }
}

async function run(action: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  error.value = "";
  notice.value = "";
  try {
    await action();
  } catch (cause) {
    report(cause);
  } finally {
    busy.value = false;
  }
}

function aliasesOf(text: string): string[] {
  return text
    .split(/[,，、]/)
    .map((alias) => alias.trim())
    .filter(Boolean);
}

function toggleExpanded(id: string) {
  const next = new Set(expanded.value);
  if (next.has(id)) next.delete(id);
  else next.add(id);
  expanded.value = next;
}

function startCreateCard() {
  creatingCard.value = true;
  editingCard.value = null;
  cardForm.value = { name: "", aliases: "", identity: "" };
}

function startEditCard(card: CharacterCard) {
  editingCard.value = card;
  creatingCard.value = false;
  cardForm.value = {
    name: card.name,
    aliases: card.aliases.join("、"),
    identity: card.identity,
  };
}

async function submitCard() {
  const body = {
    name: cardForm.value.name.trim(),
    aliases: aliasesOf(cardForm.value.aliases),
    identity: cardForm.value.identity.trim(),
  };
  await run(async () => {
    if (editingCard.value) {
      await request(
        `/books/${props.bookId}/knowledge/characters/${editingCard.value.id}`,
        { method: "PATCH", body: JSON.stringify(body) },
      );
      notice.value = "人物档案已更新";
    } else {
      await request(`/books/${props.bookId}/knowledge/characters`, {
        method: "POST",
        body: JSON.stringify(body),
      });
      notice.value = "人物档案已创建";
    }
    editingCard.value = null;
    creatingCard.value = false;
    await refresh();
  });
}

async function confirmCard(card: CharacterCard) {
  await run(async () => {
    await request(
      `/books/${props.bookId}/knowledge/characters/${card.id}`,
      {
        method: "PATCH",
        body: JSON.stringify({ userConfirmed: true }),
      },
    );
    notice.value = `已确认「${card.name}」`;
    await refresh();
  });
}

async function mergeCard(card: CharacterCard) {
  const targetId = mergeTarget.value[card.id];
  if (!targetId) {
    error.value = "请先选择合并目标档案";
    return;
  }
  await run(async () => {
    await request(
      `/books/${props.bookId}/knowledge/characters/${card.id}/merge`,
      { method: "POST", body: JSON.stringify({ targetId }) },
    );
    notice.value = `「${card.name}」已并入目标档案`;
    await refresh();
  });
}

async function deleteCard(card: CharacterCard) {
  if (
    !(await askConfirm({
      title: `删除「${card.name}」档案？`,
      message: "人物档案会从知识库移除，同名提及不会再自动建档。",
      confirmLabel: "删除档案",
      danger: true,
    }))
  )
    return;
  await run(async () => {
    await request(
      `/books/${props.bookId}/knowledge/characters/${card.id}`,
      { method: "DELETE" },
    );
    notice.value = `已删除「${card.name}」`;
    await refresh();
  });
}

function startCreateForeshadow() {
  creatingForeshadow.value = true;
  editingForeshadow.value = null;
  foreshadowForm.value = { content: "", chapterId: "", quote: "", strength: 3 };
}

function startEditForeshadow(item: Foreshadow) {
  editingForeshadow.value = item;
  creatingForeshadow.value = false;
  foreshadowForm.value = {
    content: item.content,
    chapterId: item.chapterId ?? "",
    quote: item.quote,
    strength: item.strength,
  };
}

async function submitForeshadow() {
  const body = {
    content: foreshadowForm.value.content.trim(),
    chapterId: foreshadowForm.value.chapterId || null,
    quote: foreshadowForm.value.quote.trim(),
    strength: foreshadowForm.value.strength,
  };
  await run(async () => {
    if (editingForeshadow.value) {
      await request(
        `/books/${props.bookId}/knowledge/foreshadows/${editingForeshadow.value.id}`,
        { method: "PATCH", body: JSON.stringify(body) },
      );
      notice.value = "伏笔已更新";
    } else {
      await request(`/books/${props.bookId}/knowledge/foreshadows`, {
        method: "POST",
        body: JSON.stringify(body),
      });
      notice.value = "伏笔已补充";
    }
    editingForeshadow.value = null;
    creatingForeshadow.value = false;
    await refresh();
  });
}

async function decide(item: Foreshadow, decision: "confirmed" | "rejected") {
  await run(async () => {
    await request(
      `/books/${props.bookId}/knowledge/foreshadows/${item.id}/decide`,
      { method: "POST", body: JSON.stringify({ decision }) },
    );
    notice.value = decision === "confirmed" ? "伏笔已确认" : "伏笔已否定";
    await refresh();
  });
}

async function deleteForeshadow(item: Foreshadow) {
  if (
    !(await askConfirm({
      title: "删除伏笔？",
      message: `「${item.content}」将被移除，无法恢复。`,
      confirmLabel: "删除伏笔",
      danger: true,
    }))
  )
    return;
  await run(async () => {
    await request(
      `/books/${props.bookId}/knowledge/foreshadows/${item.id}`,
      { method: "DELETE" },
    );
    notice.value = "伏笔已删除";
    await refresh();
  });
}

function locate(chapterId: string | null, evidence: { start: number; end: number } | null) {
  if (!chapterId || !evidence) return;
  emit("locate", chapterId, evidence.start, evidence.end);
  close();
}

function visibleForeshadows(): Foreshadow[] {
  return filter.value === "all"
    ? foreshadows.value
    : foreshadows.value.filter((item) => item.status === filter.value);
}
</script>

<template>
  <NModal
    v-model:show="show"
    :mask-closable="!busy"
    :close-on-esc="!busy"
    :auto-focus="false"
  >
    <div
      class="modal-panel knowledge-dialog"
      aria-labelledby="knowledge-title"
    >
    <div class="dialog-heading">
      <p class="eyebrow">KNOWLEDGE BASE</p>
      <button class="close-button" aria-label="关闭知识库" @click="close">
        ×
      </button>
    </div>
    <h2 id="knowledge-title">知识库</h2>
    <div class="knowledge-tabs">
      <button
        class="secondary-button"
        :class="{ active: tab === 'characters' }"
        @click="tab = 'characters'"
      >
        人物 {{ cards.length }}
      </button>
      <button
        class="secondary-button"
        :class="{ active: tab === 'foreshadows' }"
        @click="tab = 'foreshadows'"
      >
        伏笔 {{ foreshadows.length }}
      </button>
      <button class="text-button" :disabled="loading" @click="refresh">
        刷新
      </button>
    </div>
    <p v-if="error" class="error-message">{{ error }}</p>
    <p v-if="notice" class="success-message">{{ notice }}</p>
    <p v-if="loading" class="muted">加载中…</p>

    <section v-if="tab === 'characters'" class="knowledge-body">
      <div class="knowledge-toolbar">
        <button class="secondary-button" :disabled="busy" @click="startCreateCard">
          新增人物
        </button>
      </div>
      <form
        v-if="creatingCard || editingCard"
        class="stack knowledge-form"
        @submit.prevent="submitCard"
      >
        <label
          >姓名<input
            v-model="cardForm.name"
            maxlength="30"
            required
            :disabled="busy"
        /></label>
        <label
          >别名（顿号或逗号分隔）<input
            v-model="cardForm.aliases"
            maxlength="200"
            :disabled="busy"
        /></label>
        <label
          >身份描述<input
            v-model="cardForm.identity"
            maxlength="200"
            :disabled="busy"
        /></label>
        <div class="dialog-actions">
          <button
            type="button"
            class="secondary-button"
            :disabled="busy"
            @click="creatingCard = false; editingCard = null"
          >
            取消</button
          ><button class="primary-button" type="submit" :disabled="busy">
            保存
          </button>
        </div>
      </form>
      <p v-if="!loading && cards.length === 0" class="muted">
        暂无人物档案；完成章节分析后自动聚合。
      </p>
      <ul class="knowledge-list">
        <li v-for="card in cards" :key="card.id" class="knowledge-card">
          <div class="knowledge-card-head">
            <strong>{{ card.name }}</strong>
            <span v-if="card.userConfirmed" class="badge vermilion">已确认</span>
            <span v-else class="badge">待确认</span>
            <span v-if="card.stale" class="badge warn">待更新</span>
            <span class="muted">出场 {{ card.appearances.length }} 章</span>
          </div>
          <p v-if="card.aliases.length" class="muted">
            别名：{{ card.aliases.join("、") }}
          </p>
          <p v-if="card.identity">{{ card.identity }}</p>
          <p v-if="card.firstAppearance" class="muted">
            首次：{{ card.firstAppearance.title }} · 最近：{{
              card.lastAppearance?.title
            }}
          </p>
          <div class="knowledge-actions">
            <button
              class="text-button"
              @click="toggleExpanded(card.id)"
            >
              {{ expanded.has(card.id) ? "收起出场" : "出场记录" }}
            </button>
            <button
              v-if="!card.userConfirmed"
              class="text-button"
              :disabled="busy"
              @click="confirmCard(card)"
            >
              确认
            </button>
            <button class="text-button" :disabled="busy" @click="startEditCard(card)">
              编辑
            </button>
            <select v-model="mergeTarget[card.id]" :disabled="busy">
              <option value="">合并到…</option>
              <option
                v-for="other in cards.filter((item) => item.id !== card.id)"
                :key="other.id"
                :value="other.id"
              >
                {{ other.name }}
              </option>
            </select>
            <button
              class="text-button"
              :disabled="busy || !mergeTarget[card.id]"
              @click="mergeCard(card)"
            >
              合并
            </button>
            <button class="text-button danger" :disabled="busy" @click="deleteCard(card)">
              删除
            </button>
          </div>
          <ul v-if="expanded.has(card.id)" class="claim-list">
            <li v-for="(appearance, index) in card.appearances" :key="index">
              <span class="badge">{{ appearance.title }}</span>
              <span v-if="appearance.stale" class="badge warn">待更新</span>
              <span>{{ appearance.note }}</span>
              <button
                v-if="appearance.evidence"
                class="text-button evidence-link"
                @click="locate(appearance.chapterId, appearance.evidence)"
              >
                原文
              </button>
              <span v-else-if="appearance.unsupported" class="badge warn">无证据</span>
            </li>
          </ul>
        </li>
      </ul>
    </section>

    <section v-else class="knowledge-body">
      <div class="knowledge-toolbar">
        <select v-model="filter">
          <option value="all">全部状态</option>
          <option value="suspected">疑似</option>
          <option value="confirmed">已确认</option>
          <option value="rejected">已否定</option>
        </select>
        <button
          class="secondary-button"
          :disabled="busy"
          @click="startCreateForeshadow"
        >
          补充伏笔
        </button>
      </div>
      <form
        v-if="creatingForeshadow || editingForeshadow"
        class="stack knowledge-form"
        @submit.prevent="submitForeshadow"
      >
        <label
          >内容<input
            v-model="foreshadowForm.content"
            maxlength="200"
            required
            :disabled="busy"
        /></label>
        <label
          >归属章节<select v-model="foreshadowForm.chapterId" :disabled="busy">
            <option value="">不指定</option>
            <option v-for="chapter in chapters" :key="chapter.id" :value="chapter.id">
              {{ chapter.title }}
            </option>
          </select></label
        >
        <label
          >原文引用（≤50 字）<input
            v-model="foreshadowForm.quote"
            maxlength="50"
            :disabled="busy"
        /></label>
        <label
          >强度<select v-model.number="foreshadowForm.strength" :disabled="busy">
            <option v-for="level in 5" :key="level" :value="level">
              {{ level }}
            </option>
          </select></label
        >
        <div class="dialog-actions">
          <button
            type="button"
            class="secondary-button"
            :disabled="busy"
            @click="creatingForeshadow = false; editingForeshadow = null"
          >
            取消</button
          ><button class="primary-button" type="submit" :disabled="busy">
            保存
          </button>
        </div>
      </form>
      <p v-if="!loading && visibleForeshadows().length === 0" class="muted">
        暂无伏笔；章节分析的章末钩子会生成疑似项。
      </p>
      <ul class="knowledge-list">
        <li v-for="item in visibleForeshadows()" :key="item.id" class="knowledge-card">
          <div class="knowledge-card-head">
            <span
              class="badge"
              :class="{ vermilion: item.status === 'confirmed', warn: item.status === 'suspected' }"
              >{{ statusLabel[item.status] }}</span
            >
            <span class="badge">{{ item.origin === "model" ? "模型" : "人工" }}</span>
            <span v-if="item.stale" class="badge warn">待更新</span>
            <span v-if="item.unsupported" class="badge warn">无证据</span>
            <StrengthMeter :value="item.strength" />
          </div>
          <p>{{ item.content }}</p>
          <p class="muted">
            <template v-if="item.chapterId">{{ item.chapterTitle }}</template>
            <template v-else>未指定章节</template>
            <template v-if="item.quote"> · 「{{ item.quote }}」</template>
          </p>
          <div class="knowledge-actions">
            <button
              v-if="item.evidence"
              class="text-button evidence-link"
              @click="locate(item.chapterId, item.evidence)"
            >
              原文
            </button>
            <button
              v-if="item.status !== 'confirmed'"
              class="text-button"
              :disabled="busy"
              @click="decide(item, 'confirmed')"
            >
              确认
            </button>
            <button
              v-if="item.status !== 'rejected'"
              class="text-button"
              :disabled="busy"
              @click="decide(item, 'rejected')"
            >
              否定
            </button>
            <button
              class="text-button"
              :disabled="busy"
              @click="startEditForeshadow(item)"
            >
              编辑
            </button>
            <button
              class="text-button danger"
              :disabled="busy"
              @click="deleteForeshadow(item)"
            >
              删除
            </button>
          </div>
        </li>
      </ul>
    </section>
    </div>
  </NModal>
</template>