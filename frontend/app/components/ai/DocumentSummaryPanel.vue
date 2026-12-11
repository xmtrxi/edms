<script setup lang="ts">
  import { RefreshCwIcon, SettingsIcon, SparklesIcon } from "@lucide/vue";
  import { onMounted, shallowRef, watch } from "vue";
  import { toast } from "vue-sonner";

  import DocumentInsightCard from "@/components/ai/DocumentInsightCard.vue";
  import DocumentInsightSkeleton from "@/components/ai/DocumentInsightSkeleton.vue";
  import { Button } from "@/components/ui/button";
  import { Skeleton } from "@/components/ui/skeleton";
  import type { AIStatus, DocumentSummary } from "@/types/api";

  const props = defineProps<{
    documentId: string;
    versionId?: string;
    ready: boolean;
    preview?: string;
  }>();

  const ai = aiService();
  const auth = useAuthStore();
  const summary = shallowRef<DocumentSummary | null>(null);
  const status = shallowRef<AIStatus | null>(null);
  const loaded = shallowRef(false);
  const generating = shallowRef(false);
  const failure = shallowRef("");

  const load = async () => {
    loaded.value = false;
    const [stored, current] = await Promise.all([
      ai.documentSummary(props.documentId),
      ai.status(),
    ]);
    summary.value = stored;
    status.value = current;
    loaded.value = true;
  };
  onMounted(load);
  watch(() => [props.documentId, props.versionId], load);

  const generate = async () => {
    generating.value = true;
    failure.value = "";
    const { data, status: code } = await ai.summarizeDocument(props.documentId);
    generating.value = false;
    if (data) {
      summary.value = data;
      toast.success("Summary ready");
      return;
    }
    failure.value =
      code === 503
        ? "AI isn’t set up for this organization yet."
        : ai.error.value || "The summary could not be generated";
    toast.error("Couldn’t summarize this document", { description: failure.value });
  };
</script>

<template>
  <section class="border-border bg-card rounded-xl border p-5" aria-label="AI summary">
    <div class="mb-4 flex items-center justify-between gap-3">
      <h3 class="flex items-center gap-2 text-sm font-semibold">
        <span class="bg-primary/10 text-primary grid size-7 place-items-center rounded-lg">
          <SparklesIcon class="size-4" />
        </span>
        Summary &amp; key points
      </h3>
      <Button
        v-if="summary && !generating"
        variant="ghost"
        size="sm"
        class="gap-1.5"
        @click="generate"
      >
        <RefreshCwIcon class="size-3.5" /> Regenerate
      </Button>
    </div>

    <div v-if="!loaded" class="space-y-2">
      <Skeleton class="h-3.5 w-full rounded" />
      <Skeleton class="h-3.5 w-2/3 rounded" />
    </div>

    <DocumentInsightSkeleton v-else-if="generating" />

    <DocumentInsightCard v-else-if="summary" :summary="summary" />

    <div
      v-else-if="status && !status.enabled"
      class="bg-muted/40 flex flex-wrap items-center justify-between gap-3 rounded-xl p-4"
    >
      <p class="text-muted-foreground text-sm">
        Summaries need an AI provider.
        {{
          auth.isOrgAdmin ? "Connect one to get started." : "Ask an administrator to connect one."
        }}
      </p>
      <Button v-if="auth.isOrgAdmin" as-child size="sm" variant="outline" class="gap-1.5">
        <NuxtLink to="/admin/ai"><SettingsIcon class="size-3.5" /> Set up AI</NuxtLink>
      </Button>
    </div>

    <div v-else class="space-y-3">
      <p v-if="preview" class="text-sm leading-relaxed">{{ preview }}</p>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <p class="text-muted-foreground text-sm">
          {{
            ready
              ? "Get the key points, dates, parties and action items."
              : "Available once the document’s text has been read."
          }}
        </p>
        <Button size="sm" class="gap-1.5" :disabled="!ready" @click="generate">
          <SparklesIcon class="size-3.5" /> {{ preview ? "Full summary" : "Summarize" }}
        </Button>
      </div>
    </div>

    <p v-if="failure && !generating && !summary" class="text-destructive mt-3 text-xs">
      {{ failure }}
    </p>
  </section>
</template>
