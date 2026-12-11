<script setup lang="ts">
  import { CheckIcon, CornerLeftUpIcon } from "@lucide/vue";
  import { computed, onMounted, ref, shallowRef } from "vue";

  import StorageKindIcon from "@/components/storage/StorageKindIcon.vue";
  import { Skeleton } from "@/components/ui/skeleton";
  import type { StorageEngineChoice } from "@/types/api";
  import { storageKinds } from "@/utils/storage";

  const props = defineProps<{ inside?: string }>();
  const model = defineModel<string>({ default: "" });

  const service = storageService();
  const choices = ref<StorageEngineChoice[]>([]);
  const loaded = shallowRef(false);

  onMounted(async () => {
    choices.value = await service.choices();
    loaded.value = true;
  });

  const fallbackLabel = computed(() => {
    if (props.inside) return `Same as “${props.inside}”`;
    const engine = choices.value.find((choice) => choice.is_default);
    return engine ? `Default · ${engine.name}` : "Default · Built-in storage";
  });
</script>

<template>
  <div v-if="!loaded" class="space-y-2">
    <Skeleton class="h-3 w-24" />
    <Skeleton class="h-11 w-full rounded-xl" />
  </div>
  <fieldset v-else-if="choices.length" class="space-y-2">
    <legend class="mb-2 text-sm font-medium">Store files in</legend>
    <div class="grid max-h-56 gap-2 overflow-y-auto pr-1">
      <button
        type="button"
        class="flex items-center gap-3 rounded-xl border p-2.5 text-left transition"
        :class="model === '' ? 'border-primary bg-primary/5' : 'hover:bg-muted/40'"
        @click="model = ''"
      >
        <span class="bg-muted grid size-8 shrink-0 place-items-center rounded-lg">
          <CornerLeftUpIcon class="size-4" />
        </span>
        <span class="min-w-0 flex-1 truncate text-sm">{{ fallbackLabel }}</span>
        <CheckIcon v-if="model === ''" class="text-primary size-4" />
      </button>
      <button
        v-for="choice in choices"
        :key="choice.id"
        type="button"
        class="flex items-center gap-3 rounded-xl border p-2.5 text-left transition disabled:opacity-50"
        :class="model === choice.id ? 'border-primary bg-primary/5' : 'hover:bg-muted/40'"
        :disabled="choice.status === 'error'"
        @click="model = choice.id"
      >
        <span
          class="grid size-8 shrink-0 place-items-center rounded-lg"
          :class="storageKinds[choice.kind].tone"
        >
          <StorageKindIcon :kind="choice.kind" class="size-4" />
        </span>
        <span class="min-w-0 flex-1">
          <span class="block truncate text-sm font-medium">{{ choice.name }}</span>
          <span class="text-muted-foreground block truncate text-xs">
            {{
              choice.status === "error"
                ? "Not reachable right now"
                : storageKinds[choice.kind].label
            }}
          </span>
        </span>
        <CheckIcon v-if="model === choice.id" class="text-primary size-4" />
      </button>
    </div>
  </fieldset>
</template>
