import type { ConversionTrail } from "@/types/api";

/** Shares each document's conversion trail between the toolbar and the sidebar. */
export const useConversionTrail = (documentId: MaybeRefOrGetter<string>) => {
  const trails = useState<Record<string, ConversionTrail | null>>("conversion-trails", () => ({}));
  const pending = useState<Record<string, boolean>>("conversion-trails-loading", () => ({}));

  const trail = computed(() => trails.value[toValue(documentId)] ?? null);
  const loading = computed(() => Boolean(pending.value[toValue(documentId)]));

  const refresh = async () => {
    const id = toValue(documentId);
    if (!id) return;
    pending.value = { ...pending.value, [id]: true };
    const result = await pdfToolsService().conversions(id);
    trails.value = { ...trails.value, [id]: result };
    pending.value = { ...pending.value, [id]: false };
  };

  return { trail, loading, refresh };
};
