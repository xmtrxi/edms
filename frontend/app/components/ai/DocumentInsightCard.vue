<script setup lang="ts">
  import {
    CalendarDaysIcon,
    CheckCircle2Icon,
    ListChecksIcon,
    SparklesIcon,
    UsersIcon,
  } from "@lucide/vue";

  import { Badge } from "@/components/ui/badge";
  import type { DocumentSummary } from "@/types/api";
  import { formatDateTime } from "@/utils/format";

  defineProps<{ summary: DocumentSummary; compact?: boolean }>();
</script>

<template>
  <div class="space-y-5">
    <div class="space-y-2">
      <div class="flex flex-wrap items-center gap-2">
        <Badge v-if="summary.insight.document_type" variant="secondary" class="capitalize">
          {{ summary.insight.document_type }}
        </Badge>
        <span class="text-muted-foreground text-xs">
          Generated {{ formatDateTime(summary.generated_at) }}
        </span>
        <span v-if="summary.partial" class="text-xs text-amber-600 dark:text-amber-400">
          · Long document: summary covers the first part
        </span>
      </div>
      <p class="text-sm leading-relaxed">{{ summary.insight.summary }}</p>
    </div>

    <div v-if="summary.insight.key_points.length" class="space-y-2">
      <h4 class="flex items-center gap-1.5 text-xs font-semibold tracking-wider uppercase">
        <SparklesIcon class="text-primary size-3.5" /> Key points
      </h4>
      <ul class="space-y-1.5">
        <li
          v-for="(point, index) in summary.insight.key_points"
          :key="index"
          class="flex gap-2 text-sm leading-relaxed"
        >
          <CheckCircle2Icon class="text-primary mt-0.5 size-4 shrink-0" />
          <span>{{ point }}</span>
        </li>
      </ul>
    </div>

    <div class="grid gap-4" :class="compact ? '' : 'md:grid-cols-2'">
      <div v-if="summary.insight.dates.length" class="bg-muted/40 space-y-2 rounded-xl p-3">
        <h4 class="flex items-center gap-1.5 text-xs font-semibold tracking-wider uppercase">
          <CalendarDaysIcon class="text-primary size-3.5" /> Dates
        </h4>
        <ul class="space-y-1.5 text-sm">
          <li v-for="(item, index) in summary.insight.dates" :key="index" class="flex gap-3">
            <span class="w-28 shrink-0 font-medium tabular-nums">{{ item.date }}</span>
            <span class="text-muted-foreground">{{ item.description }}</span>
          </li>
        </ul>
      </div>

      <div v-if="summary.insight.parties.length" class="bg-muted/40 space-y-2 rounded-xl p-3">
        <h4 class="flex items-center gap-1.5 text-xs font-semibold tracking-wider uppercase">
          <UsersIcon class="text-primary size-3.5" /> Parties
        </h4>
        <ul class="flex flex-wrap gap-1.5">
          <li
            v-for="(party, index) in summary.insight.parties"
            :key="index"
            class="bg-background rounded-full border px-2.5 py-1 text-xs"
          >
            <span class="font-medium">{{ party.name }}</span>
            <span v-if="party.role" class="text-muted-foreground"> · {{ party.role }}</span>
          </li>
        </ul>
      </div>
    </div>

    <div v-if="summary.insight.action_items.length" class="space-y-2">
      <h4 class="flex items-center gap-1.5 text-xs font-semibold tracking-wider uppercase">
        <ListChecksIcon class="text-primary size-3.5" /> Action items
      </h4>
      <ul class="divide-y rounded-xl border">
        <li
          v-for="(item, index) in summary.insight.action_items"
          :key="index"
          class="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-sm"
        >
          <span>{{ item.task }}</span>
          <span class="text-muted-foreground flex gap-2 text-xs">
            <span v-if="item.owner">{{ item.owner }}</span>
            <span v-if="item.due" class="bg-primary/10 text-primary rounded-full px-2 py-0.5">
              {{ item.due }}
            </span>
          </span>
        </li>
      </ul>
    </div>
  </div>
</template>
