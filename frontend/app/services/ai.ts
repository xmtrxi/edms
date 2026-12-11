import type {
  AIAnswer,
  AIJob,
  AISettings,
  AISettingsInput,
  AIStatus,
  AITestResult,
  ApiResponse,
  DocumentSummary,
} from "@/types/api";
import { apiErrorMessage } from "@/utils/api";

export const aiService = () => {
  const loading = shallowRef(false);
  const error = shallowRef("");
  const run = async (
    kind: "classify" | "ask" | "summarize" | "extract",
    input: { question?: string; text?: string; document_ids?: string[] },
  ): Promise<AIJob | null> => {
    const { $api } = useNuxtApp();
    loading.value = true;
    try {
      const response = await $api<ApiResponse<AIJob>>(`/ai/${kind}`, {
        method: "POST",
        body: input,
      });
      error.value = "";
      return response.data;
    } catch (reason) {
      error.value = apiErrorMessage(reason);
      return null;
    } finally {
      loading.value = false;
    }
  };
  const job = async (id: string): Promise<AIJob | null> => {
    const { $api } = useNuxtApp();
    try {
      const response = await $api<ApiResponse<AIJob>>(`/ai/jobs/${id}`);
      return response.data;
    } catch (reason) {
      error.value = apiErrorMessage(reason);
      return null;
    }
  };
  /** Answers from documents the user can open, with citations. */
  const answer = async (input: {
    question: string;
    folder_id?: string;
    document_ids?: string[];
  }): Promise<{ data: AIAnswer | null; status: number }> => {
    const { $api } = useNuxtApp();
    loading.value = true;
    try {
      const response = await $api<ApiResponse<AIAnswer>>("/ai/answer", {
        method: "POST",
        body: input,
      });
      error.value = "";
      return { data: response.data, status: 200 };
    } catch (reason) {
      error.value = apiErrorMessage(reason);
      const status = (reason as { response?: { status?: number } }).response?.status ?? 0;
      return { data: null, status };
    } finally {
      loading.value = false;
    }
  };
  const label = async (documentId: string) => {
    const { $api } = useNuxtApp();
    try {
      await $api(`/ai/documents/${documentId}/label`, { method: "POST" });
      error.value = "";
      return true;
    } catch (reason) {
      error.value = apiErrorMessage(reason);
      return false;
    }
  };
  const statusOf = (reason: unknown) =>
    (reason as { response?: { status?: number } }).response?.status ?? 0;

  /** Whether AI features work in the current organization. */
  const status = async (): Promise<AIStatus | null> => {
    const { $api } = useNuxtApp();
    try {
      return (await $api<ApiResponse<AIStatus>>("/ai/status")).data;
    } catch {
      return null;
    }
  };

  /** The stored summary of a document's current version, or null. */
  const documentSummary = async (documentId: string): Promise<DocumentSummary | null> => {
    const { $api } = useNuxtApp();
    try {
      return (
        await $api<ApiResponse<DocumentSummary | null>>(`/ai/documents/${documentId}/summary`)
      ).data;
    } catch (reason) {
      error.value = apiErrorMessage(reason);
      return null;
    }
  };

  /** Generates a structured summary of a document. */
  const summarizeDocument = async (
    documentId: string,
  ): Promise<{ data: DocumentSummary | null; status: number }> => {
    const { $api } = useNuxtApp();
    loading.value = true;
    try {
      const response = await $api<ApiResponse<DocumentSummary>>(
        `/ai/documents/${documentId}/summary`,
        { method: "POST", timeout: 300_000 },
      );
      error.value = "";
      return { data: response.data, status: 200 };
    } catch (reason) {
      error.value = apiErrorMessage(reason);
      return { data: null, status: statusOf(reason) };
    } finally {
      loading.value = false;
    }
  };

  /** The organization's own AI provider settings. Admins only. */
  const settings = async (): Promise<AISettings | null> => {
    const { $api } = useNuxtApp();
    try {
      return (await $api<ApiResponse<AISettings>>("/org/ai")).data;
    } catch (reason) {
      error.value = apiErrorMessage(reason);
      return null;
    }
  };

  /** Saves the organization's AI provider. */
  const saveSettings = async (input: AISettingsInput): Promise<AISettings | null> => {
    const { $api } = useNuxtApp();
    try {
      const response = await $api<ApiResponse<AISettings>>("/org/ai", {
        method: "PUT",
        body: input,
      });
      error.value = "";
      return response.data;
    } catch (reason) {
      error.value = apiErrorMessage(reason);
      return null;
    }
  };

  /** Removes the organization's provider so the installation default applies. */
  const removeSettings = async (): Promise<AISettings | null> => {
    const { $api } = useNuxtApp();
    try {
      const response = await $api<ApiResponse<AISettings>>("/org/ai", { method: "DELETE" });
      error.value = "";
      return response.data;
    } catch (reason) {
      error.value = apiErrorMessage(reason);
      return null;
    }
  };

  /** Sends the model a tiny prompt with the given settings. */
  const testSettings = async (input: AISettingsInput): Promise<AITestResult> => {
    const { $api } = useNuxtApp();
    try {
      return (
        await $api<ApiResponse<AITestResult>>("/org/ai/test", { method: "POST", body: input })
      ).data;
    } catch (reason) {
      return { ok: false, error: apiErrorMessage(reason) };
    }
  };

  return {
    loading,
    error,
    run,
    job,
    answer,
    label,
    status,
    documentSummary,
    summarizeDocument,
    settings,
    saveSettings,
    removeSettings,
    testSettings,
  };
};
