import type {
  ApiResponse,
  StorageEngine,
  StorageEngineChoice,
  StorageEngineInput,
  StorageKind,
  StorageSyncResult,
} from "@/types/api";
import { apiErrorMessage } from "@/utils/api";

export const storageService = () => {
  const loading = shallowRef(false);
  const error = shallowRef("");

  const call = async <T>(path: string, options: Record<string, unknown> = {}) => {
    const { $api } = useNuxtApp();
    try {
      const response = await $api<ApiResponse<T>>(path, options);
      error.value = "";
      return { ok: true, data: response?.data ?? null };
    } catch (reason) {
      error.value = apiErrorMessage(reason);
      return { ok: false, data: null };
    }
  };

  /** Lists the organization's engines and the kinds this installation offers. */
  const list = async () => {
    loading.value = true;
    const result = await call<{ engines: StorageEngine[]; kinds: StorageKind[] }>("/org/storage");
    loading.value = false;
    return result.data;
  };

  /** Engines any member can choose when creating a folder. */
  const choices = async () => (await call<StorageEngineChoice[]>("/storage/engines")).data ?? [];

  const create = async (input: StorageEngineInput) =>
    (await call<StorageEngine>("/org/storage", { method: "POST", body: input })).data;

  const update = async (id: string, input: StorageEngineInput) =>
    (
      await call<StorageEngine>(`/org/storage/${encodeURIComponent(id)}`, {
        method: "PATCH",
        body: input,
      })
    ).data;

  const remove = async (id: string) =>
    (await call(`/org/storage/${encodeURIComponent(id)}`, { method: "DELETE" })).ok;

  const test = async (id: string) =>
    (await call<StorageEngine>(`/org/storage/${encodeURIComponent(id)}/test`, { method: "POST" }))
      .data;

  const setDefault = async (id: string) =>
    (await call("/org/storage/default", { method: "POST", body: { id } })).ok;

  /** Returns Google's sign-in URL for connecting (or reconnecting) a Drive engine. */
  const googleAuthorize = async (name: string, engineId?: string) =>
    (
      await call<{ url: string }>("/org/storage/google/authorize", {
        method: "POST",
        body: { name, engine_id: engineId },
      })
    ).data?.url ?? null;

  /** Pulls files already in the storage into the app; a dry run only counts them. */
  const sync = async (id: string, dryRun = false) =>
    (
      await call<StorageSyncResult>(`/org/storage/${encodeURIComponent(id)}/sync`, {
        method: "POST",
        query: { dry_run: dryRun },
      })
    ).data;

  const setAutoSync = async (id: string, enabled: boolean) =>
    (
      await call(`/org/storage/${encodeURIComponent(id)}/auto-sync`, {
        method: "PUT",
        body: { enabled },
      })
    ).ok;

  return {
    loading,
    error,
    list,
    choices,
    create,
    update,
    remove,
    test,
    setDefault,
    googleAuthorize,
    sync,
    setAutoSync,
  };
};
