<script setup lang="ts">
  import { ArrowDownRightIcon, ArrowUpLeftIcon, GitBranchIcon, LockIcon } from "@lucide/vue";

  import FileTypeIcon from "@/components/FileTypeIcon.vue";
  import { Skeleton } from "@/components/ui/skeleton";
  import { convertTargets } from "@/utils/conversions";
  import { fileTypeFromMime, formatDate } from "@/utils/format";

  const props = defineProps<{ documentId: string }>();
  const { trail, loading, refresh } = useConversionTrail(() => props.documentId);

  watch(
    () => props.documentId,
    () => void refresh(),
    { immediate: true },
  );

  const hasTrail = computed(() =>
    Boolean(trail.value && (trail.value.derived_from || trail.value.copies.length)),
  );
</script>

<template>
  <section
    v-if="loading && !trail"
    class="border-border bg-card space-y-3 rounded-xl border p-4"
    aria-busy="true"
  >
    <Skeleton class="h-3 w-20" />
    <div class="flex items-center gap-2.5">
      <Skeleton class="size-8 rounded-lg" />
      <div class="flex-1 space-y-1.5">
        <Skeleton class="h-3.5 w-3/4" />
        <Skeleton class="h-3 w-1/2" />
      </div>
    </div>
  </section>

  <section
    v-else-if="hasTrail && trail"
    class="border-border bg-card space-y-4 rounded-xl border p-4"
    aria-label="Provenance"
  >
    <p
      class="text-muted-foreground flex items-center gap-1.5 text-xs font-semibold tracking-wider uppercase"
    >
      <GitBranchIcon class="h-3.5 w-3.5" /> Provenance
    </p>

    <div v-if="trail.derived_from" class="space-y-2">
      <p class="text-muted-foreground flex items-center gap-1.5 text-xs">
        <ArrowUpLeftIcon class="h-3.5 w-3.5" /> Converted from
      </p>
      <NuxtLink
        v-if="trail.derived_from.visible && trail.derived_from.document_id"
        :to="`/documents/${trail.derived_from.document_id}`"
        class="hover:bg-muted/50 -mx-2 flex items-center gap-2.5 rounded-lg px-2 py-1.5 transition-colors"
      >
        <FileTypeIcon :type="fileTypeFromMime(trail.derived_from.mime_type ?? '')" size="sm" />
        <span class="min-w-0 flex-1">
          <span class="block truncate text-sm font-medium">{{ trail.derived_from.name }}</span>
          <span class="text-muted-foreground block text-xs">
            Version {{ trail.derived_from.version || 1 }}
          </span>
        </span>
      </NuxtLink>
      <p
        v-else
        class="bg-muted/40 text-muted-foreground flex items-center gap-2 rounded-lg px-3 py-2 text-xs"
      >
        <LockIcon class="h-3.5 w-3.5 shrink-0" /> A document you can't open
      </p>
      <p class="text-muted-foreground text-xs leading-relaxed">
        To {{ convertTargets[trail.derived_from.target]?.label ?? trail.derived_from.target }}
        <template v-if="trail.derived_from.converted_by_name">
          by
          <span class="text-foreground">{{ trail.derived_from.converted_by_name }}</span></template
        >
        on {{ formatDate(trail.derived_from.converted_at) }}
      </p>
    </div>

    <div v-if="trail.copies.length" class="space-y-2">
      <p class="text-muted-foreground flex items-center gap-1.5 text-xs">
        <ArrowDownRightIcon class="h-3.5 w-3.5" /> Converted copies
      </p>
      <ul class="space-y-0.5">
        <li v-for="item in trail.copies" :key="item.document_id">
          <NuxtLink
            :to="`/documents/${item.document_id}`"
            class="hover:bg-muted/50 -mx-2 flex items-center gap-2.5 rounded-lg px-2 py-1.5 transition-colors"
          >
            <FileTypeIcon :type="fileTypeFromMime(item.mime_type)" size="sm" />
            <span class="min-w-0 flex-1">
              <span class="block truncate text-sm">{{ item.name }}</span>
              <span class="text-muted-foreground block truncate text-xs">
                From version {{ item.version || 1 }}
                <template v-if="item.converted_by_name"> · {{ item.converted_by_name }}</template>
                · {{ formatDate(item.converted_at) }}
              </span>
            </span>
          </NuxtLink>
        </li>
      </ul>
    </div>
  </section>
</template>
