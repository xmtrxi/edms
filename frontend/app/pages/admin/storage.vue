<script setup lang="ts">
  import {
    ArrowLeftIcon,
    CheckCircle2Icon,
    CircleAlertIcon,
    FolderIcon,
    Loader2Icon,
    LockKeyholeIcon,
    MoreHorizontalIcon,
    PlusIcon,
    RefreshCwIcon,
    RefreshCcwDotIcon,
    ShieldCheckIcon,
    StarIcon,
  } from "@lucide/vue";
  import { computed, onMounted, reactive, ref, shallowRef } from "vue";
  import { toast } from "vue-sonner";

  import StorageKindIcon from "@/components/storage/StorageKindIcon.vue";
  import {
    AlertDialog,
    AlertDialogAction,
    AlertDialogCancel,
    AlertDialogContent,
    AlertDialogDescription,
    AlertDialogFooter,
    AlertDialogHeader,
    AlertDialogTitle,
  } from "@/components/ui/alert-dialog";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
  } from "@/components/ui/dialog";
  import {
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuSeparator,
    DropdownMenuTrigger,
  } from "@/components/ui/dropdown-menu";
  import { Input } from "@/components/ui/input";
  import { Label } from "@/components/ui/label";
  import { Skeleton } from "@/components/ui/skeleton";
  import { Switch } from "@/components/ui/switch";
  import type { StorageEngine, StorageKind, StorageSyncResult } from "@/types/api";
  import { formatDateTime } from "@/utils/format";
  import { storageKinds, storageLocation } from "@/utils/storage";

  definePageMeta({
    title: "Storage",
    description: "Where your organization's files are kept.",
    breadcrumbs: [{ label: "Administration", to: "/" }, { label: "Storage" }],
  });
  useHead({ title: "Storage" });

  const route = useRoute();
  const router = useRouter();
  const service = storageService();
  const engines = ref<StorageEngine[]>([]);
  const kinds = ref<StorageKind[]>([]);
  const loaded = shallowRef(false);
  const busy = shallowRef("");
  const syncing = shallowRef("");
  const auth = useAuthStore();
  const documents = documentsService();
  const selfHosted = computed(() => auth.meta?.mode !== "saas");

  const setup = computed(() => route.query.setup === "1");
  const builtinDefault = computed(() => !engines.value.some((engine) => engine.is_default));

  const load = async () => {
    const result = await service.list();
    if (result) {
      engines.value = result.engines;
      kinds.value = result.kinds;
    } else {
      toast.error(service.error.value || "Could not load storage");
    }
    loaded.value = true;
  };

  onMounted(async () => {
    const { connected, error } = route.query;
    if (connected === "gdrive") toast.success("Google Drive connected");
    if (typeof error === "string" && error) toast.error(error);
    if (connected || error) void router.replace({ query: setup.value ? { setup: "1" } : {} });
    await load();
  });

  const editorOpen = shallowRef(false);
  const editing = ref<StorageEngine | null>(null);
  const step = shallowRef<"kind" | "details">("kind");
  const form = reactive({
    kind: "s3" as StorageKind,
    name: "",
    settings: {} as Record<string, string>,
    secrets: {} as Record<string, string>,
    makeDefault: false,
  });
  const saving = shallowRef(false);

  const fields = computed(() => storageKinds[form.kind].fields);
  const canSave = computed(
    () =>
      form.name.trim() &&
      fields.value.every((field) => {
        if (field.optional) return true;
        if (field.secret) return editing.value || form.secrets[field.key]?.trim();
        return form.settings[field.key]?.trim();
      }),
  );

  const openCreate = () => {
    editing.value = null;
    step.value = "kind";
    Object.assign(form, { name: "", settings: {}, secrets: {}, makeDefault: false });
    editorOpen.value = true;
  };

  const chooseKind = (kind: StorageKind) => {
    form.kind = kind;
    form.name = storageKinds[kind].label;
    step.value = "details";
  };

  const openEdit = (engine: StorageEngine) => {
    if (engine.kind === "gdrive") return reconnectGoogle(engine);
    editing.value = engine;
    step.value = "details";
    Object.assign(form, {
      kind: engine.kind,
      name: engine.name,
      settings: { ...engine.settings },
      secrets: {},
      makeDefault: engine.is_default,
    });
    editorOpen.value = true;
  };

  const save = async () => {
    if (!canSave.value || saving.value) return;
    saving.value = true;
    const input = {
      name: form.name.trim(),
      kind: form.kind,
      settings: form.settings,
      secrets: form.secrets,
      is_default: form.makeDefault,
    };
    const saved = editing.value
      ? await service.update(editing.value.id, input)
      : await service.create(input);
    saving.value = false;
    if (!saved) {
      toast.error(service.error.value || "Could not connect to this storage", {
        description: "Check the details and that the server can reach it.",
      });
      return;
    }
    toast.success(editing.value ? "Storage updated" : `${saved.name} connected`);
    editorOpen.value = false;
    await load();
  };

  const connectGoogle = async () => {
    saving.value = true;
    const url = await service.googleAuthorize(form.name.trim() || "Google Drive");
    if (!url) {
      saving.value = false;
      toast.error(service.error.value || "Could not start Google sign-in");
      return;
    }
    window.location.href = url;
  };

  const reconnectGoogle = async (engine: StorageEngine) => {
    busy.value = engine.id;
    const url = await service.googleAuthorize(engine.name, engine.id);
    if (!url) {
      busy.value = "";
      toast.error(service.error.value || "Could not start Google sign-in");
      return;
    }
    window.location.href = url;
  };

  const test = async (engine: StorageEngine) => {
    busy.value = engine.id;
    const result = await service.test(engine.id);
    busy.value = "";
    if (!result) {
      toast.error(service.error.value || "Could not check this storage");
      return;
    }
    if (result.status === "connected") toast.success(`${engine.name} is reachable`);
    else toast.error(`${engine.name} is not reachable`, { description: result.last_error });
    await load();
  };

  const makeDefault = async (id: string) => {
    busy.value = id || "builtin";
    const ok = await service.setDefault(id);
    busy.value = "";
    if (!ok) {
      toast.error(service.error.value || "Could not change the default");
      return;
    }
    toast.success("Default storage changed", {
      description: "New folders without their own storage now use it.",
    });
    await load();
  };

  const removing = ref<StorageEngine | null>(null);
  const confirmRemove = async () => {
    const engine = removing.value;
    if (!engine) return;
    removing.value = null;
    busy.value = engine.id;
    const ok = await service.remove(engine.id);
    busy.value = "";
    if (!ok) {
      toast.error(service.error.value || "Could not remove this storage");
      return;
    }
    toast.success(`${engine.name} removed`);
    await load();
  };

  const syncSummary = (result: StorageSyncResult) =>
    result.dry_run
      ? `${result.would_import ?? 0} new files found, ${result.skipped} already in the app. Nothing was imported.`
      : `${result.imported} imported, ${result.skipped} already in the app${result.failed ? `, ${result.failed} failed` : ""}.`;

  const showSync = (name: string, result: StorageSyncResult | null, error: string) => {
    if (!result) {
      toast.error(error || `Could not sync ${name}`);
      return;
    }
    const description = result.errors?.length ? result.errors.slice(0, 3).join("\n") : undefined;
    if (result.failed) toast.warning(`${name}: ${syncSummary(result)}`, { description });
    else toast.success(`${name}: ${syncSummary(result)}`);
  };

  const syncEngine = async (engine: StorageEngine, dryRun = false) => {
    syncing.value = engine.id;
    const result = await service.sync(engine.id, dryRun);
    syncing.value = "";
    showSync(engine.name, result, service.error.value);
    if (result && !dryRun) await load();
  };

  const syncBuiltin = async (dryRun = false) => {
    syncing.value = "builtin";
    const result = await documents.syncStorage({ dryRun });
    syncing.value = "";
    showSync("Built-in storage", result, documents.error.value);
  };

  const toggleAutoSync = async (engine: StorageEngine, enabled: boolean) => {
    const previous = engine.auto_sync;
    engine.auto_sync = enabled;
    if (!(await service.setAutoSync(engine.id, enabled))) {
      engine.auto_sync = previous;
      toast.error(service.error.value || "Could not change automatic sync");
      return;
    }
    toast.success(enabled ? `${engine.name} will sync every hour` : "Automatic sync turned off");
  };

  const finishSetup = () => router.push("/documents");
</script>

<template>
  <div class="mx-auto max-w-5xl space-y-6">
    <section
      v-if="setup"
      class="from-primary/10 via-primary/5 rounded-2xl border bg-gradient-to-br to-transparent p-6"
    >
      <p class="text-primary text-xs font-semibold tracking-wide uppercase">Step 2 of 2</p>
      <h1 class="mt-1 text-xl font-semibold">Choose where your files live</h1>
      <p class="text-muted-foreground mt-1 max-w-2xl text-sm">
        Connect as many storage engines as you need: a bucket for archives, SharePoint for a
        department, Google Drive for a team. Each folder picks one when it's created. You can skip
        this and keep using the built-in storage.
      </p>
      <Button class="mt-4" variant="outline" @click="finishSetup">
        {{ engines.length ? "Done, go to my files" : "Skip for now" }}
      </Button>
    </section>

    <div class="flex flex-wrap items-end justify-between gap-3">
      <div>
        <h2 class="text-lg font-semibold">Storage engines</h2>
        <p class="text-muted-foreground text-sm">
          New folders use the default unless someone picks another when creating them. Files stay
          where they were first stored.
        </p>
      </div>
      <Button class="gap-2" @click="openCreate"><PlusIcon class="size-4" /> Add storage</Button>
    </div>

    <div v-if="!loaded" class="grid gap-4 sm:grid-cols-2">
      <div v-for="n in 3" :key="n" class="bg-card space-y-3 rounded-2xl border p-5">
        <div class="flex items-center gap-3">
          <Skeleton class="size-10 rounded-xl" />
          <div class="flex-1 space-y-2">
            <Skeleton class="h-4 w-1/2" />
            <Skeleton class="h-3 w-1/3" />
          </div>
        </div>
        <Skeleton class="h-3 w-3/4" />
      </div>
    </div>

    <div v-else class="grid gap-4 sm:grid-cols-2">
      <article
        class="bg-card relative rounded-2xl border p-5 shadow-sm transition"
        :class="builtinDefault && 'ring-primary/40 ring-2'"
      >
        <div class="flex items-start gap-3">
          <div
            class="bg-primary/10 text-primary grid size-10 shrink-0 place-items-center rounded-xl"
          >
            <StorageKindIcon kind="builtin" class="size-5" />
          </div>
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2">
              <h3 class="truncate font-medium">Built-in storage</h3>
              <Badge v-if="builtinDefault" class="gap-1"
                ><StarIcon class="size-3 fill-current" /> Default</Badge
              >
            </div>
            <p class="text-muted-foreground mt-0.5 text-xs">Managed by this installation</p>
          </div>
        </div>
        <div class="mt-4 flex items-center justify-between">
          <span class="text-muted-foreground flex items-center gap-1.5 text-xs">
            <CheckCircle2Icon class="size-3.5 text-emerald-500" /> Always available
          </span>
          <Button
            v-if="!builtinDefault"
            variant="ghost"
            size="sm"
            :disabled="busy === 'builtin'"
            @click="makeDefault('')"
          >
            <Loader2Icon v-if="busy === 'builtin'" class="size-3.5 animate-spin" />
            Make default
          </Button>
        </div>
        <div v-if="selfHosted" class="mt-4 flex gap-2 border-t pt-4">
          <Button
            variant="outline"
            size="sm"
            class="flex-1 gap-2"
            :disabled="Boolean(syncing)"
            @click="syncBuiltin(false)"
          >
            <RefreshCcwDotIcon class="size-3.5" :class="syncing === 'builtin' && 'animate-spin'" />
            {{ syncing === "builtin" ? "Syncing…" : "Sync files" }}
          </Button>
          <Button variant="ghost" size="sm" :disabled="Boolean(syncing)" @click="syncBuiltin(true)"
            >Check first</Button
          >
        </div>
      </article>

      <article
        v-for="engine in engines"
        :key="engine.id"
        class="bg-card relative rounded-2xl border p-5 shadow-sm transition"
        :class="[engine.is_default && 'ring-primary/40 ring-2', busy === engine.id && 'opacity-70']"
      >
        <div class="flex items-start gap-3">
          <div
            class="grid size-10 shrink-0 place-items-center rounded-xl"
            :class="storageKinds[engine.kind].tone"
          >
            <StorageKindIcon :kind="engine.kind" class="size-5" />
          </div>
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2">
              <h3 class="truncate font-medium">{{ engine.name }}</h3>
              <Badge v-if="engine.is_default" class="gap-1"
                ><StarIcon class="size-3 fill-current" /> Default</Badge
              >
            </div>
            <p class="text-muted-foreground mt-0.5 truncate text-xs">
              {{ storageKinds[engine.kind].label }}
              <template v-if="storageLocation(engine.kind, engine.settings)">
                · {{ storageLocation(engine.kind, engine.settings) }}</template
              >
            </p>
          </div>
          <DropdownMenu>
            <DropdownMenuTrigger as-child>
              <Button
                variant="ghost"
                size="icon"
                class="size-8"
                :aria-label="`${engine.name} actions`"
              >
                <Loader2Icon v-if="busy === engine.id" class="size-4 animate-spin" />
                <MoreHorizontalIcon v-else class="size-4" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem v-if="!engine.is_default" @click="makeDefault(engine.id)"
                >Make default</DropdownMenuItem
              >
              <DropdownMenuItem @click="test(engine)">Check connection</DropdownMenuItem>
              <DropdownMenuItem @click="openEdit(engine)">{{
                engine.kind === "gdrive" ? "Reconnect Google account" : "Edit"
              }}</DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem class="text-destructive" @click="removing = engine"
                >Remove</DropdownMenuItem
              >
            </DropdownMenuContent>
          </DropdownMenu>
        </div>

        <p
          v-if="engine.status === 'error'"
          class="bg-destructive/5 text-destructive mt-3 line-clamp-2 rounded-lg px-3 py-2 text-xs"
        >
          {{ engine.last_error || "This storage could not be reached." }}
        </p>

        <div class="mt-4 flex items-center justify-between text-xs">
          <span
            v-if="engine.status === 'connected'"
            class="text-muted-foreground flex items-center gap-1.5"
          >
            <CheckCircle2Icon class="size-3.5 text-emerald-500" /> Connected
          </span>
          <span v-else class="text-destructive flex items-center gap-1.5">
            <CircleAlertIcon class="size-3.5" /> Needs attention
          </span>
          <span class="text-muted-foreground flex items-center gap-1.5">
            <FolderIcon class="size-3.5" />
            {{ engine.folders }} {{ engine.folders === 1 ? "folder" : "folders" }}
          </span>
        </div>
        <Button
          v-if="engine.status === 'error'"
          variant="outline"
          size="sm"
          class="mt-3 w-full gap-2"
          :disabled="busy === engine.id"
          @click="engine.kind === 'gdrive' ? reconnectGoogle(engine) : test(engine)"
        >
          <RefreshCwIcon class="size-3.5" :class="busy === engine.id && 'animate-spin'" />
          {{ engine.kind === "gdrive" ? "Reconnect" : "Check again" }}
        </Button>
        <div v-else-if="engine.kind !== 'gdrive'" class="mt-4 space-y-3 border-t pt-4">
          <div class="flex gap-2">
            <Button
              variant="outline"
              size="sm"
              class="flex-1 gap-2"
              :disabled="Boolean(syncing)"
              @click="syncEngine(engine)"
            >
              <RefreshCcwDotIcon
                class="size-3.5"
                :class="syncing === engine.id && 'animate-spin'"
              />
              {{ syncing === engine.id ? "Syncing…" : "Sync files" }}
            </Button>
            <Button
              variant="ghost"
              size="sm"
              :disabled="Boolean(syncing)"
              @click="syncEngine(engine, true)"
              >Check first</Button
            >
          </div>
          <label class="flex cursor-pointer items-center justify-between gap-3 text-xs">
            <span>
              <span class="font-medium">Keep in sync</span>
              <span class="text-muted-foreground block">
                {{
                  engine.last_sync_at
                    ? `Last synced ${formatDateTime(engine.last_sync_at)} · ${engine.last_sync}`
                    : "Pull new files every hour"
                }}
              </span>
            </span>
            <Switch
              :model-value="engine.auto_sync"
              @update:model-value="(value: boolean) => toggleAutoSync(engine, value)"
            />
          </label>
        </div>
      </article>

      <button
        type="button"
        class="text-muted-foreground hover:border-primary/50 hover:text-foreground hover:bg-muted/30 grid min-h-36 place-items-center rounded-2xl border-2 border-dashed p-5 text-sm transition"
        @click="openCreate"
      >
        <span class="flex flex-col items-center gap-2">
          <PlusIcon class="size-5" /> Connect another storage
        </span>
      </button>
    </div>
  </div>

  <Dialog v-model:open="editorOpen">
    <DialogContent class="sm:max-w-xl">
      <DialogHeader>
        <DialogTitle>
          {{
            editing
              ? `Edit ${editing.name}`
              : step === "kind"
                ? "Add storage"
                : `Connect ${storageKinds[form.kind].label}`
          }}
        </DialogTitle>
        <DialogDescription>
          {{
            step === "kind"
              ? "Pick where these files should be kept."
              : storageKinds[form.kind].description
          }}
        </DialogDescription>
      </DialogHeader>

      <div v-if="step === 'kind'" class="grid gap-3 sm:grid-cols-2">
        <button
          v-for="kind in kinds"
          :key="kind"
          type="button"
          class="hover:border-primary/50 hover:bg-muted/30 focus-visible:ring-ring flex items-start gap-3 rounded-xl border p-4 text-left transition focus-visible:ring-2 focus-visible:outline-none"
          @click="chooseKind(kind)"
        >
          <div
            class="grid size-9 shrink-0 place-items-center rounded-lg"
            :class="storageKinds[kind].tone"
          >
            <StorageKindIcon :kind="kind" class="size-4.5" />
          </div>
          <div class="min-w-0">
            <p class="text-sm font-medium">{{ storageKinds[kind].label }}</p>
            <p class="text-muted-foreground mt-0.5 text-xs">{{ storageKinds[kind].description }}</p>
          </div>
        </button>
      </div>

      <form
        v-else
        class="min-w-0 space-y-4"
        @submit.prevent="form.kind === 'gdrive' ? connectGoogle() : save()"
      >
        <div class="space-y-1.5">
          <Label for="storage-name">Name</Label>
          <Input id="storage-name" v-model="form.name" placeholder="Finance archive" />
        </div>

        <template v-if="form.kind === 'gdrive'">
          <div class="bg-muted/40 space-y-3 rounded-xl border p-4">
            <p class="flex items-center gap-2 text-sm font-medium">
              <ShieldCheckIcon class="size-4 text-emerald-500" /> What Google will ask you to allow
            </p>
            <label class="bg-card flex items-start gap-3 rounded-lg border p-3">
              <input type="checkbox" checked disabled class="accent-primary mt-0.5 size-4" />
              <span class="text-sm">
                <span class="font-medium"
                  >See, edit, create and delete only the files this app creates</span
                >
                <span class="text-muted-foreground block text-xs"
                  >We create one folder in your Drive and keep this storage's files there.</span
                >
              </span>
            </label>
            <p class="text-muted-foreground flex items-start gap-2 text-xs">
              <LockKeyholeIcon class="mt-0.5 size-3.5 shrink-0" />
              Your other Drive files stay private. The app never asks to read your whole Drive.
            </p>
          </div>
        </template>

        <div v-else class="grid gap-4 sm:grid-cols-2">
          <div
            v-for="field in fields"
            :key="field.key"
            class="space-y-1.5"
            :class="fields.length === 1 || field.hint ? 'sm:col-span-2' : ''"
          >
            <Label :for="`storage-${field.key}`">
              {{ field.label }}
              <span v-if="field.optional" class="text-muted-foreground font-normal"
                >(optional)</span
              >
            </Label>
            <Input
              v-if="field.secret"
              :id="`storage-${field.key}`"
              v-model="form.secrets[field.key]"
              type="password"
              autocomplete="off"
              :placeholder="editing ? 'Saved. Leave empty to keep it' : field.placeholder"
            />
            <Input
              v-else
              :id="`storage-${field.key}`"
              v-model="form.settings[field.key]"
              :placeholder="field.placeholder"
            />
            <p v-if="field.hint" class="text-muted-foreground text-xs">{{ field.hint }}</p>
          </div>
        </div>

        <label v-if="form.kind !== 'gdrive'" class="flex items-center gap-2 text-sm">
          <input v-model="form.makeDefault" type="checkbox" class="accent-primary size-4" />
          Use for new folders by default
        </label>
        <button type="submit" class="hidden" />
      </form>

      <DialogFooter v-if="step === 'details'" class="gap-2 sm:justify-between">
        <Button v-if="!editing" variant="ghost" class="gap-1.5" @click="step = 'kind'">
          <ArrowLeftIcon class="size-4" /> Back
        </Button>
        <span v-else />
        <Button
          v-if="form.kind === 'gdrive'"
          class="gap-2"
          :disabled="saving"
          @click="connectGoogle"
        >
          <Loader2Icon v-if="saving" class="size-4 animate-spin" />
          <StorageKindIcon v-else kind="gdrive" class="size-4" />
          Continue with Google
        </Button>
        <Button v-else class="gap-2" :disabled="!canSave || saving" @click="save">
          <Loader2Icon v-if="saving" class="size-4 animate-spin" />
          {{ saving ? "Checking connection…" : editing ? "Save changes" : "Connect" }}
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>

  <AlertDialog :open="Boolean(removing)" @update:open="(open) => !open && (removing = null)">
    <AlertDialogContent>
      <AlertDialogHeader>
        <AlertDialogTitle>Remove {{ removing?.name }}?</AlertDialogTitle>
        <AlertDialogDescription>
          This only disconnects it; nothing is deleted from the storage itself. Storage that still
          holds files or is used by folders can't be removed.
        </AlertDialogDescription>
      </AlertDialogHeader>
      <AlertDialogFooter>
        <AlertDialogCancel>Cancel</AlertDialogCancel>
        <AlertDialogAction
          class="bg-destructive text-destructive-foreground hover:bg-destructive/90"
          @click="confirmRemove"
          >Remove</AlertDialogAction
        >
      </AlertDialogFooter>
    </AlertDialogContent>
  </AlertDialog>
</template>
