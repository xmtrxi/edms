<script setup lang="ts">
  import {
    ExternalLinkIcon,
    FileTextIcon,
    FolderIcon,
    MessageSquareTextIcon,
    RefreshCwIcon,
    RotateCcwIcon,
    SearchIcon,
    SendIcon,
    SettingsIcon,
    SparklesIcon,
    XIcon,
  } from "@lucide/vue";
  import { useDebounceFn } from "@vueuse/core";
  import { computed, nextTick, onMounted, ref, shallowRef, watch } from "vue";
  import { toast } from "vue-sonner";

  import DocumentInsightCard from "@/components/ai/DocumentInsightCard.vue";
  import DocumentInsightSkeleton from "@/components/ai/DocumentInsightSkeleton.vue";
  import FileTypeIcon from "@/components/FileTypeIcon.vue";
  import { Button } from "@/components/ui/button";
  import { Input } from "@/components/ui/input";
  import { Skeleton } from "@/components/ui/skeleton";
  import { Textarea } from "@/components/ui/textarea";
  import type { AIAnswer, AICitation, AIStatus, Document, DocumentSummary } from "@/types/api";
  import { fileTypeFromMime, formatDateTime } from "@/utils/format";

  definePageMeta({
    title: "Ask",
    description: "Ask questions about your documents, or get a summary of one, with sources.",
    breadcrumbs: [{ label: "Workspace", to: "/" }, { label: "Ask" }],
  });
  useHead({ title: "Ask" });

  interface Turn {
    question: string;
    result?: AIAnswer;
    error?: string;
  }

  const route = useRoute();
  const router = useRouter();
  const auth = useAuthStore();
  const ai = aiService();
  const folderService = foldersService();
  const recent = documentsService();
  const picker = documentsService();
  const categoryService = categoriesService();

  const status = shallowRef<AIStatus | null>(null);
  const mode = computed<"ask" | "summarize">(() =>
    route.query.mode === "summarize" ? "summarize" : "ask",
  );
  const setMode = (value: "ask" | "summarize") =>
    router.replace({ query: { ...route.query, mode: value === "ask" ? undefined : value } });

  const folderId = computed(() => String(route.query.folder ?? ""));
  const folderName = computed(
    () => folderService.folders.value.find((folder) => folder.id === folderId.value)?.name,
  );

  onMounted(async () => {
    void folderService.fetchFolders();
    void categoryService.fetchCategories();
    void recent.fetchDocuments({ sort: "recent", page_size: 6, status: "ready" });
    status.value = await ai.status();
    if (route.query.doc) void selectById(String(route.query.doc));
  });

  const aiOff = computed(() => status.value !== null && !status.value.enabled);

  const question = shallowRef("");
  const turns = ref<Turn[]>([]);
  const thread = ref<HTMLElement | null>(null);
  const asking = shallowRef(false);

  const suggestions = computed(() => {
    const items: string[] = [];
    for (const doc of recent.documents.value.slice(0, 2)) items.push(`Summarize ${doc.name}`);
    const category = categoryService.categories.value[0];
    if (category) items.push(`What are the key points across my ${category.name} documents?`);
    if (folderName.value) items.push(`What changed recently in ${folderName.value}?`);
    items.push("Which deadlines are coming up?");
    return items.slice(0, 4);
  });

  const segments = (turn: Turn) => {
    const text = turn.result?.answer ?? "";
    const parts: Array<{ text: string; citation?: AICitation }> = [];
    let last = 0;
    for (const match of text.matchAll(/\[(\d{1,2})\]/g)) {
      const source = turn.result?.sources[Number(match[1]) - 1];
      if (!source) continue;
      parts.push({ text: text.slice(last, match.index) });
      parts.push({ text: match[1] ?? "", citation: source });
      last = (match.index ?? 0) + match[0].length;
    }
    parts.push({ text: text.slice(last) });
    return parts;
  };

  const pages = (citation: AICitation) =>
    citation.page_start
      ? citation.page_end && citation.page_end > citation.page_start
        ? `pages ${citation.page_start}–${citation.page_end}`
        : `page ${citation.page_start}`
      : "";

  const scrollDown = async () => {
    await nextTick();
    thread.value?.scrollTo({ top: thread.value.scrollHeight, behavior: "smooth" });
  };

  const runTurn = async (turn: Turn) => {
    asking.value = true;
    turn.error = undefined;
    turn.result = undefined;
    await scrollDown();
    const { data, status: code } = await ai.answer({
      question: turn.question,
      folder_id: folderId.value || undefined,
    });
    asking.value = false;
    if (data) turn.result = data;
    else {
      turn.error =
        code === 503
          ? "AI isn’t set up for this organization yet. Search still works."
          : ai.error.value || "Something went wrong";
      toast.error("Couldn’t answer that", { description: turn.error });
    }
    await scrollDown();
  };

  const ask = async (text = question.value) => {
    const value = text.trim();
    if (!value || asking.value) return;
    question.value = "";
    turns.value.push({ question: value });
    await runTurn(turns.value[turns.value.length - 1]!);
  };

  const clearScope = () => router.push({ query: { ...route.query, folder: undefined } });

  const query = shallowRef("");
  const selected = shallowRef<Pick<Document, "id" | "name" | "mime_type" | "updated_at"> | null>(
    null,
  );
  const summary = shallowRef<DocumentSummary | null>(null);
  const summarizing = shallowRef(false);
  const loadingSummary = shallowRef(false);
  const summaryError = shallowRef("");

  const searchDocuments = useDebounceFn(() => {
    void picker.fetchDocuments({
      q: query.value.trim() || undefined,
      status: "ready",
      page_size: 8,
    });
  }, 250);
  watch(query, searchDocuments);
  watch(mode, (value) => {
    if (value === "summarize" && !picker.documents.value.length) searchDocuments();
  });
  onMounted(() => {
    if (mode.value === "summarize") searchDocuments();
  });

  const candidates = computed(() =>
    query.value.trim() || picker.documents.value.length
      ? picker.documents.value
      : recent.documents.value,
  );

  const generate = async () => {
    if (!selected.value) return;
    summarizing.value = true;
    summaryError.value = "";
    const { data, status: code } = await ai.summarizeDocument(selected.value.id);
    summarizing.value = false;
    if (data) {
      summary.value = data;
      return;
    }
    summaryError.value =
      code === 503
        ? "AI isn’t set up for this organization yet."
        : ai.error.value || "The summary could not be generated";
    toast.error("Couldn’t summarize this document", { description: summaryError.value });
  };

  const select = async (doc: Pick<Document, "id" | "name" | "mime_type" | "updated_at">) => {
    selected.value = doc;
    summary.value = null;
    summaryError.value = "";
    router.replace({ query: { ...route.query, mode: "summarize", doc: doc.id } });
    loadingSummary.value = true;
    const stored = await ai.documentSummary(doc.id);
    loadingSummary.value = false;
    if (selected.value?.id !== doc.id) return;
    if (stored) summary.value = stored;
    else await generate();
  };

  const selectById = async (id: string) => {
    const stored = await ai.documentSummary(id);
    if (stored) {
      selected.value = { id, name: stored.document_name, mime_type: "", updated_at: "" };
      summary.value = stored;
      return;
    }
    const doc = await recent.fetchDocument(id);
    if (doc) await select(doc);
  };

  const clearSelection = () => {
    selected.value = null;
    summary.value = null;
    summaryError.value = "";
    router.replace({ query: { ...route.query, doc: undefined } });
  };
</script>

<template>
  <div class="mx-auto flex h-[calc(100dvh-13rem)] max-w-3xl flex-col gap-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="bg-muted inline-flex rounded-xl p-1" role="tablist" aria-label="Assistant mode">
        <button
          v-for="tab in [
            { id: 'ask', label: 'Ask questions', icon: MessageSquareTextIcon },
            { id: 'summarize', label: 'Summarize a document', icon: FileTextIcon },
          ] as const"
          :key="tab.id"
          type="button"
          role="tab"
          :aria-selected="mode === tab.id"
          class="flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-sm font-medium transition"
          :class="
            mode === tab.id
              ? 'bg-background text-foreground shadow-sm'
              : 'text-muted-foreground hover:text-foreground'
          "
          @click="setMode(tab.id)"
        >
          <component :is="tab.icon" class="size-4" />{{ tab.label }}
        </button>
      </div>
      <Button
        v-if="mode === 'ask' && turns.length"
        variant="ghost"
        size="sm"
        class="gap-1.5"
        :disabled="asking"
        @click="turns = []"
      >
        <RotateCcwIcon class="size-3.5" /> New conversation
      </Button>
    </div>

    <div
      v-if="aiOff"
      class="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-amber-500/30 bg-amber-500/5 p-4"
    >
      <p class="text-sm">
        <span class="font-medium">AI isn’t set up yet.</span>
        <span class="text-muted-foreground">
          {{
            auth.isOrgAdmin
              ? " Connect your organization's AI provider to get answers and summaries."
              : " Ask an administrator to connect an AI provider."
          }}
        </span>
      </p>
      <Button v-if="auth.isOrgAdmin" as-child size="sm" class="gap-1.5">
        <NuxtLink to="/admin/ai"><SettingsIcon class="size-3.5" /> Set up AI</NuxtLink>
      </Button>
    </div>

    <template v-if="mode === 'ask'">
      <div ref="thread" class="min-h-0 flex-1 space-y-6 overflow-y-auto pb-2">
        <div v-if="!turns.length" class="pt-8 text-center">
          <div
            class="bg-primary/10 text-primary mx-auto grid size-12 place-items-center rounded-2xl"
          >
            <SparklesIcon class="size-6" />
          </div>
          <h2 class="mt-4 text-lg font-semibold">Ask your documents</h2>
          <p class="text-muted-foreground mx-auto mt-1 max-w-md text-sm">
            Answers come only from files you can open, and every fact links to the page it came
            from.
          </p>
          <div class="mt-6 flex flex-wrap justify-center gap-2">
            <template v-if="recent.loading.value && !suggestions.length">
              <Skeleton v-for="n in 3" :key="n" class="h-8 w-44 rounded-full" />
            </template>
            <Button
              v-for="item in suggestions"
              :key="item"
              variant="outline"
              size="sm"
              class="rounded-full"
              :disabled="aiOff"
              @click="ask(item)"
            >
              {{ item }}
            </Button>
          </div>
        </div>

        <article v-for="(turn, index) in turns" :key="index" class="space-y-3">
          <p
            class="bg-primary text-primary-foreground ml-auto w-fit max-w-[85%] rounded-2xl rounded-br-sm px-4 py-2.5 text-sm"
          >
            {{ turn.question }}
          </p>

          <div v-if="!turn.result && !turn.error" class="space-y-3" role="status">
            <div class="text-muted-foreground flex items-center gap-2 text-sm">
              <span class="flex gap-1" aria-hidden="true">
                <span
                  v-for="dot in 3"
                  :key="dot"
                  class="bg-primary/70 size-1.5 animate-bounce rounded-full"
                  :style="{ animationDelay: `${(dot - 1) * 150}ms` }"
                />
              </span>
              Reading your documents…
            </div>
            <div class="space-y-2">
              <Skeleton class="h-3.5 w-full rounded" />
              <Skeleton class="h-3.5 w-5/6 rounded" />
              <Skeleton class="h-3.5 w-2/3 rounded" />
            </div>
          </div>
          <div
            v-else-if="turn.error"
            class="bg-destructive/5 text-destructive flex flex-wrap items-center justify-between gap-2 rounded-xl p-3 text-sm"
          >
            <span>{{ turn.error }}</span>
            <Button
              variant="ghost"
              size="sm"
              class="text-destructive hover:text-destructive gap-1.5"
              :disabled="asking"
              @click="runTurn(turn)"
            >
              <RefreshCwIcon class="size-3.5" /> Try again
            </Button>
          </div>
          <template v-else-if="turn.result">
            <p class="text-sm leading-relaxed whitespace-pre-line">
              <template v-for="(part, partIndex) in segments(turn)" :key="partIndex">
                <NuxtLink
                  v-if="part.citation"
                  :to="`/documents/${part.citation.document_id}`"
                  class="bg-primary/10 text-primary hover:bg-primary/20 mx-0.5 inline-grid size-5 place-items-center rounded-full align-text-top text-[10px] font-semibold"
                  :aria-label="`Source ${part.text}: ${part.citation.document_name}`"
                  >{{ part.text }}</NuxtLink
                >
                <template v-else>{{ part.text }}</template>
              </template>
            </p>
            <ol v-if="turn.result.citations.length" class="grid gap-2 sm:grid-cols-2">
              <li v-for="citation in turn.result.citations" :key="citation.index">
                <NuxtLink
                  :to="`/documents/${citation.document_id}`"
                  class="bg-card hover:border-primary/40 block rounded-xl border p-3 transition-colors"
                >
                  <span class="flex items-center gap-2 text-sm font-medium">
                    <span
                      class="bg-primary/10 text-primary grid size-5 shrink-0 place-items-center rounded-full text-[10px]"
                      >{{ turn.result.sources.indexOf(citation) + 1 || citation.index }}</span
                    >
                    <FileTextIcon class="text-muted-foreground size-4 shrink-0" />
                    <span class="truncate">{{ citation.document_name }}</span>
                  </span>
                  <span class="text-muted-foreground mt-1 line-clamp-2 block text-xs">
                    <template v-if="pages(citation)">{{ pages(citation) }} · </template
                    >{{ citation.snippet }}
                  </span>
                </NuxtLink>
              </li>
            </ol>
          </template>
        </article>
      </div>

      <form class="bg-card rounded-2xl border p-2 shadow-sm" @submit.prevent="ask()">
        <div v-if="folderId" class="mb-1 flex items-center gap-2 px-2 pt-1 text-xs">
          <FolderIcon class="size-3.5" />
          <span class="text-muted-foreground">Only in</span>
          <span class="font-medium">{{ folderName ?? "this folder" }}</span>
          <button
            type="button"
            class="hover:text-foreground text-muted-foreground"
            aria-label="Search the whole drive"
            @click="clearScope"
          >
            <XIcon class="size-3.5" />
          </button>
        </div>
        <div class="flex items-end gap-2">
          <label for="ask-input" class="sr-only">Your question</label>
          <Textarea
            id="ask-input"
            v-model="question"
            rows="1"
            class="max-h-40 min-h-10 resize-none border-0 shadow-none focus-visible:ring-0"
            placeholder="Ask about your documents…"
            @keydown.enter.exact.prevent="ask()"
          />
          <Button type="submit" size="icon" :disabled="!question.trim() || asking" aria-label="Ask">
            <SendIcon class="size-4" />
          </Button>
        </div>
      </form>
    </template>

    <div v-else class="min-h-0 flex-1 space-y-4 overflow-y-auto pb-2">
      <section v-if="!selected" class="bg-card rounded-2xl border p-5 shadow-sm">
        <h2 class="text-base font-semibold">Pick a document</h2>
        <p class="text-muted-foreground mt-1 text-sm">
          Get a summary with the key points, dates, parties and action items.
        </p>
        <div class="relative mt-4">
          <SearchIcon
            class="text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2"
          />
          <Input
            v-model="query"
            class="pl-9"
            placeholder="Search by name or content…"
            aria-label="Search documents"
          />
        </div>
        <p
          v-if="!query.trim() && candidates.length"
          class="text-muted-foreground mt-4 mb-2 text-xs font-semibold tracking-wider uppercase"
        >
          Recent
        </p>
        <ul class="mt-2 divide-y">
          <template v-if="picker.loading.value && !candidates.length">
            <li v-for="n in 4" :key="n" class="flex items-center gap-3 py-3">
              <Skeleton class="size-8 rounded-lg" />
              <div class="flex-1 space-y-1.5">
                <Skeleton class="h-3.5 w-1/2 rounded" />
                <Skeleton class="h-3 w-1/4 rounded" />
              </div>
            </li>
          </template>
          <li v-for="doc in candidates" :key="doc.id">
            <button
              type="button"
              class="hover:bg-muted/50 focus-visible:bg-muted/50 -mx-2 flex w-[calc(100%+1rem)] items-center gap-3 rounded-lg px-2 py-2.5 text-left transition focus-visible:outline-none"
              @click="select(doc)"
            >
              <FileTypeIcon :type="fileTypeFromMime(doc.mime_type)" size="md" class="shrink-0" />
              <span class="min-w-0 flex-1">
                <span class="block truncate text-sm font-medium">{{ doc.name }}</span>
                <span class="text-muted-foreground block text-xs">
                  Updated {{ formatDateTime(doc.updated_at) }}
                </span>
              </span>
              <SparklesIcon class="text-primary size-4 shrink-0 opacity-60" />
            </button>
          </li>
          <li
            v-if="!picker.loading.value && query.trim() && !candidates.length"
            class="text-muted-foreground py-6 text-center text-sm"
          >
            No ready documents match “{{ query.trim() }}”.
          </li>
        </ul>
      </section>

      <section v-else class="bg-card rounded-2xl border shadow-sm">
        <header class="flex flex-wrap items-center justify-between gap-3 border-b p-5">
          <div class="flex min-w-0 items-center gap-3">
            <div
              class="bg-primary/10 text-primary grid size-9 shrink-0 place-items-center rounded-xl"
            >
              <SparklesIcon class="size-4" />
            </div>
            <div class="min-w-0">
              <h2 class="truncate text-base font-semibold">{{ selected.name }}</h2>
              <NuxtLink
                :to="`/documents/${selected.id}`"
                class="text-primary inline-flex items-center gap-1 text-xs hover:underline"
              >
                Open document <ExternalLinkIcon class="size-3" />
              </NuxtLink>
            </div>
          </div>
          <div class="flex gap-2">
            <Button
              v-if="summary && !summarizing"
              variant="outline"
              size="sm"
              class="gap-1.5"
              @click="generate"
            >
              <RefreshCwIcon class="size-3.5" /> Regenerate
            </Button>
            <Button variant="ghost" size="sm" class="gap-1.5" @click="clearSelection">
              <XIcon class="size-3.5" /> Another document
            </Button>
          </div>
        </header>
        <div class="p-5">
          <div v-if="loadingSummary" class="space-y-2">
            <Skeleton class="h-3.5 w-full rounded" />
            <Skeleton class="h-3.5 w-2/3 rounded" />
          </div>
          <DocumentInsightSkeleton v-else-if="summarizing" />
          <DocumentInsightCard v-else-if="summary" :summary="summary" />
          <div
            v-else-if="summaryError"
            class="bg-destructive/5 text-destructive flex flex-wrap items-center justify-between gap-2 rounded-xl p-3 text-sm"
          >
            <span>{{ summaryError }}</span>
            <Button
              variant="ghost"
              size="sm"
              class="text-destructive hover:text-destructive gap-1.5"
              @click="generate"
            >
              <RefreshCwIcon class="size-3.5" /> Try again
            </Button>
          </div>
        </div>
      </section>
    </div>
  </div>
</template>
