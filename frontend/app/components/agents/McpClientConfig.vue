<script setup lang="ts">
  import { CheckIcon, CopyIcon, EyeIcon, EyeOffIcon, KeyRoundIcon } from "@lucide/vue";
  import { computed, shallowRef } from "vue";
  import { toast } from "vue-sonner";

  import { Button } from "@/components/ui/button";
  import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";

  const props = defineProps<{ token: string; url: string }>();

  interface Client {
    id: string;
    label: string;
    file: string;
    hint: string;
    language: "shell" | "json" | "toml";
    snippet: (token: string) => string;
  }

  const json = (value: unknown) => JSON.stringify(value, null, 2);

  const clients = computed<Client[]>(() => [
    {
      id: "claude-code",
      label: "Claude Code",
      file: "Terminal",
      hint: "Run once in your project. Add --scope user to use it in every project.",
      language: "shell",
      snippet: (token) =>
        `claude mcp add --transport http edms ${props.url} \\\n  --header "Authorization: Bearer ${token}"`,
    },
    {
      id: "claude-desktop",
      label: "Claude Desktop",
      file: "claude_desktop_config.json",
      hint: "Settings → Developer → Edit config. Needs Node.js; restart Claude Desktop afterwards.",
      language: "json",
      snippet: (token) =>
        json({
          mcpServers: {
            edms: {
              command: "npx",
              args: ["-y", "mcp-remote", props.url, "--header", "Authorization:${EDMS_AUTH}"],
              env: { EDMS_AUTH: `Bearer ${token}` },
            },
          },
        }),
    },
    {
      id: "opencode",
      label: "OpenCode",
      file: "opencode.json",
      hint: "In your project root, or ~/.config/opencode/opencode.json for every project.",
      language: "json",
      snippet: (token) =>
        json({
          $schema: "https://opencode.ai/config.json",
          mcp: {
            edms: {
              type: "remote",
              url: props.url,
              enabled: true,
              headers: { Authorization: `Bearer ${token}` },
            },
          },
        }),
    },
    {
      id: "cursor",
      label: "Cursor",
      file: "~/.cursor/mcp.json",
      hint: "Or .cursor/mcp.json in a project. Cursor picks it up under Settings → MCP.",
      language: "json",
      snippet: (token) =>
        json({
          mcpServers: { edms: { url: props.url, headers: { Authorization: `Bearer ${token}` } } },
        }),
    },
    {
      id: "vscode",
      label: "VS Code",
      file: ".vscode/mcp.json",
      hint: "Then open Copilot Chat in Agent mode and start the edms server.",
      language: "json",
      snippet: (token) =>
        json({
          servers: {
            edms: { type: "http", url: props.url, headers: { Authorization: `Bearer ${token}` } },
          },
        }),
    },
    {
      id: "codex",
      label: "Codex",
      file: "~/.codex/config.toml",
      hint: "Codex reads the token from EDMS_TOKEN, so export it in your shell profile.",
      language: "toml",
      snippet: (token) =>
        `[mcp_servers.edms]\nurl = "${props.url}"\nbearer_token_env_var = "EDMS_TOKEN"\n\n# In your shell profile:\n# export EDMS_TOKEN="${token}"`,
    },
    {
      id: "generic",
      label: "Other",
      file: "Any MCP client",
      hint: "Streamable HTTP transport with a bearer token header.",
      language: "json",
      snippet: (token) =>
        json({
          mcpServers: {
            edms: { type: "http", url: props.url, headers: { Authorization: `Bearer ${token}` } },
          },
        }),
    },
  ]);

  const active = shallowRef("claude-code");
  const reveal = shallowRef(false);
  const copied = shallowRef("");

  const masked = computed(() =>
    props.token.length > 10 ? `${props.token.slice(0, 6)}${"•".repeat(18)}` : "•".repeat(18),
  );
  const shown = computed(() => (reveal.value ? props.token : masked.value));

  /** Copies text to the clipboard and confirms with a toast. */
  const copy = async (key: string, text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      copied.value = key;
      toast.success("Copied to clipboard");
      setTimeout(() => {
        if (copied.value === key) copied.value = "";
      }, 2000);
    } catch {
      toast.error("Copy failed. Select the text and copy it manually.");
    }
  };
</script>

<template>
  <div class="min-w-0 space-y-5">
    <div class="space-y-2">
      <div class="flex items-center justify-between">
        <span class="flex items-center gap-1.5 text-xs font-semibold tracking-wider uppercase">
          <KeyRoundIcon class="size-3.5" />Token
        </span>
        <span class="text-muted-foreground text-xs">Shown only once</span>
      </div>
      <div class="bg-muted/60 flex min-w-0 items-center gap-1 border p-1 pl-3">
        <code class="min-w-0 flex-1 truncate font-mono text-xs" :title="reveal ? token : undefined">
          {{ shown }}
        </code>
        <Button
          variant="ghost"
          size="icon-sm"
          :aria-label="reveal ? 'Hide token' : 'Show token'"
          @click="reveal = !reveal"
        >
          <EyeOffIcon v-if="reveal" class="size-4" />
          <EyeIcon v-else class="size-4" />
        </Button>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label="Copy token"
          @click="copy('token', token)"
        >
          <CheckIcon v-if="copied === 'token'" class="size-4 text-emerald-500" />
          <CopyIcon v-else class="size-4" />
        </Button>
      </div>
    </div>

    <Tabs v-model="active" class="min-w-0 gap-3">
      <div class="min-w-0 overflow-x-auto">
        <TabsList variant="line" class="w-max justify-start">
          <TabsTrigger
            v-for="client in clients"
            :key="client.id"
            :value="client.id"
            class="flex-none px-3 tracking-normal normal-case"
          >
            {{ client.label }}
          </TabsTrigger>
        </TabsList>
      </div>
      <TabsContent v-for="client in clients" :key="client.id" :value="client.id" class="min-w-0">
        <div class="overflow-hidden border">
          <div class="bg-muted/40 flex items-center justify-between gap-3 border-b px-3 py-1.5">
            <code class="text-muted-foreground truncate font-mono text-xs">{{ client.file }}</code>
            <Button
              variant="ghost"
              size="sm"
              class="h-7 shrink-0 gap-1.5"
              @click="copy(client.id, client.snippet(token))"
            >
              <CheckIcon v-if="copied === client.id" class="size-3.5 text-emerald-500" />
              <CopyIcon v-else class="size-3.5" />
              {{ copied === client.id ? "Copied" : "Copy" }}
            </Button>
          </div>
          <pre
            class="bg-muted/20 max-h-56 overflow-auto p-3 font-mono text-xs leading-relaxed whitespace-pre"
            >{{ client.snippet(shown) }}</pre>
        </div>
        <p class="text-muted-foreground mt-2 text-xs">{{ client.hint }}</p>
      </TabsContent>
    </Tabs>
  </div>
</template>
