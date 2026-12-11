<script setup lang="ts">
  import {
    ChevronDownIcon,
    FileOutputIcon,
    FileTextIcon,
    FileTypeIcon,
    Loader2Icon,
    PresentationIcon,
  } from "@lucide/vue";
  import { toast } from "vue-sonner";

  import { Button } from "@/components/ui/button";
  import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuLabel,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
  } from "@/components/ui/dropdown-menu";
  import type { ConvertTarget, PdfJob } from "@/types/api";
  import { convertTargets } from "@/utils/conversions";

  const props = defineProps<{ documentId: string; documentName: string }>();

  const pdf = pdfToolsService();
  const { trail, refresh } = useConversionTrail(() => props.documentId);
  const running = shallowRef<ConvertTarget | null>(null);
  let timer: ReturnType<typeof setTimeout> | undefined;

  onMounted(() => {
    if (!trail.value) void refresh();
  });
  onBeforeUnmount(() => clearTimeout(timer));

  const iconFor = (target: ConvertTarget) =>
    target === "pptx" ? PresentationIcon : target === "pdf" ? FileTypeIcon : FileTextIcon;

  const finish = async (job: PdfJob, toastId: string | number, target: ConvertTarget) => {
    running.value = null;
    const label = convertTargets[target].label;
    if (job.status === "succeeded" && job.result_document_id) {
      toast.success(`Converted to ${label}`, {
        id: toastId,
        description: "Saved as a new document in the same folder.",
        action: {
          label: "Open",
          onClick: () => navigateTo(`/documents/${job.result_document_id}`),
        },
      });
      await refresh();
      return;
    }
    toast.error(`Couldn't convert to ${label}`, {
      id: toastId,
      description: job.error || "The conversion failed. Try again in a moment.",
    });
  };

  const watchJob = (id: string, toastId: string | number, target: ConvertTarget, delay = 1200) => {
    timer = setTimeout(async () => {
      const job = await pdf.job(id);
      if (job && (job.status === "succeeded" || job.status === "failed")) {
        await finish(job, toastId, target);
        return;
      }
      watchJob(id, toastId, target, Math.min(delay * 1.4, 5000));
    }, delay);
  };

  const convert = async (target: ConvertTarget) => {
    if (running.value) return;
    running.value = target;
    const label = convertTargets[target].label;
    const toastId = toast.loading(`Converting ${props.documentName} to ${label}…`);
    const job = await pdf.run("convert", [props.documentId], { target });
    if (!job) {
      running.value = null;
      toast.error(`Couldn't convert to ${label}`, {
        id: toastId,
        description: pdf.error.value || "The conversion could not start.",
      });
      return;
    }
    watchJob(job.id, toastId, target);
  };
</script>

<template>
  <DropdownMenu v-if="trail?.targets.length">
    <DropdownMenuTrigger as-child>
      <Button size="sm" variant="outline" class="gap-1.5" :disabled="Boolean(running)">
        <Loader2Icon v-if="running" class="h-3.5 w-3.5 animate-spin" />
        <FileOutputIcon v-else class="h-3.5 w-3.5" />
        {{ running ? `Converting to ${convertTargets[running].label}…` : "Convert to" }}
        <ChevronDownIcon v-if="!running" class="h-3 w-3 opacity-60" />
      </Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent align="end" class="w-64">
      <DropdownMenuLabel class="text-muted-foreground text-xs font-normal">
        Saves a new document and keeps this one as is.
      </DropdownMenuLabel>
      <DropdownMenuSeparator />
      <DropdownMenuItem
        v-for="target in trail.targets"
        :key="target"
        class="items-start gap-3 py-2"
        @click="convert(target)"
      >
        <component :is="iconFor(target)" class="text-muted-foreground mt-0.5 h-4 w-4 shrink-0" />
        <span class="min-w-0">
          <span class="block text-sm">{{ convertTargets[target].label }}</span>
          <span class="text-muted-foreground block text-xs">{{
            convertTargets[target].detail
          }}</span>
        </span>
      </DropdownMenuItem>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
