/** The request ID of a failed call, for matching it to the server log. */
export const apiErrorReference = (error: unknown): string => {
  const response = (error as { response?: { headers?: Headers } } | null)?.response;
  return response?.headers?.get?.("X-Request-ID")?.slice(0, 8) ?? "";
};

export const apiErrorMessage = (error: unknown): string => {
  if (error instanceof Error && "response" in error) {
    const response = (error as { response?: { status?: number; _data?: unknown } }).response;
    const status = response?.status ?? 0;
    const reference = status >= 500 ? apiErrorReference(error) : "";
    const suffix = reference ? ` (ref ${reference})` : "";
    const body = response?._data;
    if (body && typeof body === "object" && "error" in body) {
      const message = (body as { error?: unknown }).error;
      if (typeof message === "string" && message) return message + suffix;
    }
    if (status) return `Request failed (${status})${suffix}`;
  }
  return error instanceof Error ? error.message : "Request failed";
};
