<script setup lang="ts">
  import {
    BotIcon,
    CheckCircle2Icon,
    CircleAlertIcon,
    EyeIcon,
    EyeOffIcon,
    KeyRoundIcon,
    Loader2Icon,
    PlugZapIcon,
    SaveIcon,
    Trash2Icon,
  } from "@lucide/vue";
  import { computed, onMounted, reactive, shallowRef } from "vue";
  import { toast } from "vue-sonner";

  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import { Input } from "@/components/ui/input";
  import { Label } from "@/components/ui/label";
  import { Skeleton } from "@/components/ui/skeleton";
  import type { AISettings, AISettingsInput, AITestResult } from "@/types/api";
  import { formatDateTime } from "@/utils/format";

  definePageMeta({
    title: "AI",
    description: "Connect your organization's own AI provider for summaries and answers.",
    breadcrumbs: [{ label: "Administration", to: "/" }, { label: "AI" }],
  });
  useHead({ title: "AI" });

  interface Preset {
    id: string;
    name: string;
    baseURL: string;
    model: string;
    keyRequired: boolean;
    hint: string;
  }

  const presets: Preset[] = [
    {
      id: "openai",
      name: "OpenAI",
      baseURL: "https://api.openai.com/v1",
      model: "gpt-4o-mini",
      keyRequired: true,
      hint: "Keys start with sk-. Create one at platform.openai.com.",
    },
    {
      id: "anthropic",
      name: "Anthropic",
      baseURL: "https://api.anthropic.com/v1",
      model: "claude-sonnet-5-5",
      keyRequired: true,
      hint: "Uses Anthropic's OpenAI-compatible endpoint. Create a key at console.anthropic.com.",
    },
    {
      id: "gemini",
      name: "Google Gemini",
      baseURL: "https://generativelanguage.googleapis.com/v1beta/openai",
      model: "gemini-2.5-flash",
      keyRequired: true,
      hint: "Create a key in Google AI Studio.",
    },
    {
      id: "openrouter",
      name: "OpenRouter",
      baseURL: "https://openrouter.ai/api/v1",
      model: "openai/gpt-4o-mini",
      keyRequired: true,
      hint: "One key for many models. Model names include the vendor, e.g. anthropic/….",
    },
    {
      id: "groq",
      name: "Groq",
      baseURL: "https://api.groq.com/openai/v1",
      model: "llama-3.3-70b-versatile",
      keyRequired: true,
      hint: "Fast hosted open models. Create a key at console.groq.com.",
    },
    {
      id: "mistral",
      name: "Mistral",
      baseURL: "https://api.mistral.ai/v1",
      model: "mistral-small-latest",
      keyRequired: true,
      hint: "Create a key at console.mistral.ai.",
    },
    {
      id: "ollama",
      name: "Ollama",
      baseURL: "http://localhost:11434/v1",
      model: "llama3.2",
      keyRequired: false,
      hint: "Runs models on your own server. Use the address this server can reach.",
    },
    {
      id: "custom",
      name: "Custom",
      baseURL: "",
      model: "",
      keyRequired: false,
      hint: "Any service with an OpenAI-compatible /chat/completions endpoint: vLLM, LM Studio, LiteLLM, Azure gateways and more.",
    },
  ];

  const ai = aiService();
  const current = shallowRef<AISettings | null>(null);
  const loaded = shallowRef(false);
  const saving = shallowRef(false);
  const removing = shallowRef(false);
  const testing = shallowRef(false);
  const showKey = shallowRef(false);
  const test = shallowRef<AITestResult | null>(null);
  const form = reactive({ preset: "openai", base_url: "", api_key: "", chat_model: "" });

  const preset = computed(() => presets.find((item) => item.id === form.preset) ?? presets.at(-1)!);
  const hasStoredKey = computed(
    () => current.value?.source === "organization" && current.value.has_api_key,
  );
  const canSubmit = computed(
    () =>
      form.base_url.trim() !== "" &&
      form.chat_model.trim() !== "" &&
      (!preset.value.keyRequired || form.api_key.trim() !== "" || hasStoredKey.value),
  );

  const choose = (item: Preset) => {
    form.preset = item.id;
    test.value = null;
    if (item.id === "custom") return;
    form.base_url = item.baseURL;
    form.chat_model = item.model;
  };

  const fill = (settings: AISettings | null) => {
    current.value = settings;
    form.api_key = "";
    if (settings?.source === "organization") {
      form.preset = settings.preset || "custom";
      form.base_url = settings.base_url ?? "";
      form.chat_model = settings.chat_model ?? "";
    } else {
      choose(presets[0]!);
    }
  };

  onMounted(async () => {
    fill(await ai.settings());
    loaded.value = true;
  });

  const input = (): AISettingsInput => ({
    preset: form.preset,
    base_url: form.base_url.trim(),
    api_key: form.api_key.trim() || undefined,
    chat_model: form.chat_model.trim(),
  });

  const runTest = async () => {
    testing.value = true;
    test.value = await ai.testSettings(input());
    testing.value = false;
    if (test.value.ok) toast.success("Connection works", { description: "The model replied." });
    else toast.error("Connection failed", { description: test.value.error });
  };

  const save = async () => {
    saving.value = true;
    const saved = await ai.saveSettings(input());
    saving.value = false;
    if (!saved) {
      toast.error("Couldn’t save AI settings", { description: ai.error.value });
      return;
    }
    fill(saved);
    toast.success("AI provider saved", {
      description: "Summaries and answers now use it for everyone in this organization.",
    });
  };

  const remove = async () => {
    removing.value = true;
    const result = await ai.removeSettings();
    removing.value = false;
    if (!result) {
      toast.error("Couldn’t remove AI settings", { description: ai.error.value });
      return;
    }
    fill(result);
    test.value = null;
    toast.success("AI provider removed");
  };

  const sourceLabel = computed(() => {
    switch (current.value?.source) {
      case "organization":
        return { text: "Your provider is active", tone: "success" as const };
      case "installation":
        return { text: "Using this installation’s default", tone: "muted" as const };
      default:
        return { text: "Not configured", tone: "warning" as const };
    }
  });
</script>

<template>
  <div class="mx-auto max-w-3xl space-y-5">
    <section class="bg-card rounded-2xl border shadow-sm">
      <div class="flex flex-wrap items-start justify-between gap-4 border-b p-6">
        <div class="flex gap-4">
          <div
            class="bg-primary/10 text-primary grid size-11 shrink-0 place-items-center rounded-xl"
          >
            <BotIcon class="size-5" />
          </div>
          <div>
            <h1 class="text-lg font-semibold">AI provider</h1>
            <p class="text-muted-foreground mt-1 max-w-lg text-sm">
              Bring your own model for document summaries, key points and answers. Keys are stored
              encrypted and are never shown again.
            </p>
          </div>
        </div>
        <Skeleton v-if="!loaded" class="h-6 w-40 rounded-full" />
        <Badge
          v-else
          variant="outline"
          class="gap-1.5"
          :class="{
            'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400':
              sourceLabel.tone === 'success',
            'border-amber-500/30 bg-amber-500/10 text-amber-700 dark:text-amber-400':
              sourceLabel.tone === 'warning',
          }"
        >
          <CheckCircle2Icon v-if="sourceLabel.tone === 'success'" class="size-3.5" />
          <CircleAlertIcon v-else-if="sourceLabel.tone === 'warning'" class="size-3.5" />
          {{ sourceLabel.text }}
        </Badge>
      </div>

      <div v-if="!loaded" class="space-y-4 p-6">
        <div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
          <Skeleton v-for="n in 8" :key="n" class="h-16 rounded-xl" />
        </div>
        <Skeleton class="h-9 w-full rounded-lg" />
        <Skeleton class="h-9 w-full rounded-lg" />
      </div>

      <form v-else class="space-y-6 p-6" @submit.prevent="save">
        <fieldset class="space-y-2">
          <legend class="mb-2 text-sm font-medium">Provider</legend>
          <div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
            <button
              v-for="item in presets"
              :key="item.id"
              type="button"
              class="hover:border-primary/40 focus-visible:ring-ring rounded-xl border p-3 text-left text-sm transition focus-visible:ring-2 focus-visible:outline-none"
              :class="
                form.preset === item.id
                  ? 'border-primary bg-primary/5 ring-primary/20 ring-2'
                  : 'bg-background'
              "
              :aria-pressed="form.preset === item.id"
              @click="choose(item)"
            >
              <span class="block font-medium">{{ item.name }}</span>
              <span class="text-muted-foreground mt-0.5 block text-xs">
                {{ item.keyRequired ? "API key" : "No key needed" }}
              </span>
            </button>
          </div>
          <p class="text-muted-foreground text-xs">{{ preset.hint }}</p>
        </fieldset>

        <div class="grid gap-4 sm:grid-cols-2">
          <div class="space-y-1.5 sm:col-span-2">
            <Label for="ai-base-url">Base URL</Label>
            <Input
              id="ai-base-url"
              v-model="form.base_url"
              placeholder="https://api.example.com/v1"
              autocomplete="off"
              spellcheck="false"
              class="font-mono text-xs"
            />
          </div>

          <div class="space-y-1.5 sm:col-span-2">
            <Label for="ai-key" class="flex items-center gap-1.5">
              <KeyRoundIcon class="size-3.5" /> API key
              <span v-if="!preset.keyRequired" class="text-muted-foreground font-normal"
                >(optional)</span
              >
            </Label>
            <div class="relative">
              <Input
                id="ai-key"
                v-model="form.api_key"
                :type="showKey ? 'text' : 'password'"
                autocomplete="new-password"
                spellcheck="false"
                class="pr-10 font-mono text-xs"
                :placeholder="
                  hasStoredKey
                    ? `Saved key ${current?.api_key_hint ?? ''}. Leave empty to keep it.`
                    : 'Paste the key'
                "
              />
              <button
                type="button"
                class="text-muted-foreground hover:text-foreground absolute inset-y-0 right-0 grid w-10 place-items-center"
                :aria-label="showKey ? 'Hide key' : 'Show key'"
                @click="showKey = !showKey"
              >
                <EyeOffIcon v-if="showKey" class="size-4" />
                <EyeIcon v-else class="size-4" />
              </button>
            </div>
          </div>

          <div class="space-y-1.5 sm:col-span-2">
            <Label for="ai-model">Model</Label>
            <Input
              id="ai-model"
              v-model="form.chat_model"
              placeholder="e.g. gpt-4o-mini"
              autocomplete="off"
              spellcheck="false"
              class="font-mono text-xs"
            />
            <p class="text-muted-foreground text-xs">
              Used for summaries, key points, labels and answers. Search indexing keeps using this
              installation’s embedding model.
            </p>
          </div>
        </div>

        <Transition
          enter-from-class="opacity-0 -translate-y-1"
          enter-active-class="transition duration-200"
        >
          <div
            v-if="test"
            class="flex items-start gap-2 rounded-xl border p-3 text-sm"
            :class="
              test.ok
                ? 'border-emerald-500/30 bg-emerald-500/5 text-emerald-700 dark:text-emerald-400'
                : 'border-destructive/30 bg-destructive/5 text-destructive'
            "
            role="status"
          >
            <CheckCircle2Icon v-if="test.ok" class="mt-0.5 size-4 shrink-0" />
            <CircleAlertIcon v-else class="mt-0.5 size-4 shrink-0" />
            <span class="min-w-0 break-words">
              {{ test.ok ? `Connected. The model replied “${test.reply}”.` : test.error }}
            </span>
          </div>
        </Transition>

        <div class="flex flex-wrap items-center justify-between gap-3 border-t pt-5">
          <p v-if="current?.updated_at" class="text-muted-foreground text-xs">
            Last changed {{ formatDateTime(current.updated_at) }}
          </p>
          <span v-else />
          <div class="flex flex-wrap gap-2">
            <Button
              v-if="current?.source === 'organization'"
              type="button"
              variant="ghost"
              class="text-destructive hover:text-destructive gap-1.5"
              :disabled="removing || saving"
              @click="remove"
            >
              <Loader2Icon v-if="removing" class="size-4 animate-spin" />
              <Trash2Icon v-else class="size-4" /> Remove
            </Button>
            <Button
              type="button"
              variant="outline"
              class="gap-1.5"
              :disabled="!canSubmit || testing || saving"
              @click="runTest"
            >
              <Loader2Icon v-if="testing" class="size-4 animate-spin" />
              <PlugZapIcon v-else class="size-4" />
              {{ testing ? "Testing…" : "Test connection" }}
            </Button>
            <Button type="submit" class="gap-1.5" :disabled="!canSubmit || saving || testing">
              <Loader2Icon v-if="saving" class="size-4 animate-spin" />
              <SaveIcon v-else class="size-4" />
              {{ saving ? "Saving…" : "Save" }}
            </Button>
          </div>
        </div>
      </form>
    </section>
  </div>
</template>
