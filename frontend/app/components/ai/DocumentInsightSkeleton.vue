<script setup lang="ts">
  import { SparklesIcon } from "@lucide/vue";
  import { onBeforeUnmount, onMounted, shallowRef } from "vue";

  import { Skeleton } from "@/components/ui/skeleton";

  const steps = [
    "Reading the document…",
    "Finding the key points…",
    "Picking out dates and parties…",
    "Writing the summary…",
  ];
  const step = shallowRef(0);
  let timer: ReturnType<typeof setInterval> | undefined;
  onMounted(() => {
    timer = setInterval(() => (step.value = Math.min(step.value + 1, steps.length - 1)), 4000);
  });
  onBeforeUnmount(() => clearInterval(timer));
</script>

<template>
  <div class="space-y-4" role="status" aria-live="polite">
    <p class="text-primary flex items-center gap-2 text-sm font-medium">
      <SparklesIcon class="size-4 animate-pulse" />
      <Transition
        mode="out-in"
        enter-from-class="opacity-0 translate-y-1"
        leave-to-class="opacity-0 -translate-y-1"
        enter-active-class="transition duration-300"
        leave-active-class="transition duration-200"
      >
        <span :key="step">{{ steps[step] }}</span>
      </Transition>
    </p>
    <div class="space-y-2">
      <Skeleton class="h-3.5 w-full rounded" />
      <Skeleton class="h-3.5 w-11/12 rounded" />
      <Skeleton class="h-3.5 w-4/5 rounded" />
    </div>
    <div class="space-y-2.5 pt-1">
      <div v-for="row in 3" :key="row" class="flex items-center gap-2">
        <Skeleton class="size-4 shrink-0 rounded-full" />
        <Skeleton class="h-3.5 rounded" :class="['w-3/4', 'w-2/3', 'w-1/2'][row - 1]" />
      </div>
    </div>
    <div class="grid gap-3 sm:grid-cols-2">
      <Skeleton class="h-20 rounded-xl" />
      <Skeleton class="h-20 rounded-xl" />
    </div>
  </div>
</template>
