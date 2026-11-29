<script setup lang="ts">
import { onMounted, ref } from "vue";
import { api, blankSections, type WatchFolder } from "../api";
import { nativePick } from "../dialogs";
import { useApp } from "../stores";
import PathBrowser from "../components/PathBrowser.vue";
import SettingsForm from "../components/SettingsForm.vue";

const app = useApp();
const folders = ref<WatchFolder[]>([]);
const selected = ref<WatchFolder | null>(null);
const section = ref<"image" | "audio" | "video">("image");
const confirmOpen = ref(false);
const error = ref("");

async function refresh() {
  folders.value = await api.folders();
}

onMounted(refresh);

function blank(): WatchFolder {
  const s = blankSections();
  return { id: 0, path: "", enabled: true, output_mode: "directory", output_dir: "", ...s };
}

function edit(folder: WatchFolder) {
  selected.value = JSON.parse(JSON.stringify(folder));
  error.value = "";
}

function baseName(path: string) {
  const parts = path.split(/[/\\]/).filter(Boolean);
  return parts[parts.length - 1] || path || "New folder";
}

async function pick(field: "path" | "output_dir") {
  if (!app.nativeDialogs || !selected.value) return;
  const path = await nativePick("PickDirectory");
  if (path) selected.value[field] = path;
}

async function save(confirmed = false) {
  if (!selected.value) return;
  error.value = "";
  const current = folders.value.find((f) => f.id === selected.value?.id);
  const switching = selected.value.output_mode === "overwrite" && (!current || current.output_mode !== "overwrite");
  if (switching && !confirmed) {
    confirmOpen.value = true;
    return;
  }
  try {
    const body = { ...selected.value, confirm_overwrite: confirmed };
    const saved = await api.saveFolder(body, selected.value.id || undefined);
    selected.value = saved;
    confirmOpen.value = false;
    await refresh();
  } catch (err) {
    error.value = err instanceof Error ? err.message : "Could not save";
  }
}
</script>

<template>
  <div>
    <div class="page-head">
      <div>
        <h1>Watch</h1>
        <p>{{ folders.length }} folder{{ folders.length === 1 ? "" : "s" }}</p>
      </div>
      <button class="primary" @click="edit(blank())">Add folder</button>
    </div>

    <div class="split">
      <div>
        <div v-if="folders.length === 0" class="panel empty">No watch folders yet.</div>
        <button
          v-for="folder in folders"
          :key="folder.id"
          class="list-btn"
          :class="{ active: selected?.id === folder.id }"
          @click="edit(folder)"
        >
          <div class="job-title">{{ baseName(folder.path) }}</div>
          <div class="job-path">{{ folder.path }}</div>
          <div class="job-meta">
            <span class="pill" :class="folder.enabled ? 'success' : 'skipped'">{{ folder.enabled ? "On" : "Off" }}</span>
          </div>
        </button>
      </div>

      <form v-if="selected" class="panel" style="padding: 1rem" @submit.prevent="save(false)">
        <div class="stack">
          <div class="row" style="justify-content: space-between">
            <h2>{{ selected.id ? baseName(selected.path) : "New folder" }}</h2>
            <button class="ghost" type="button" @click="selected = null">Close</button>
          </div>
          <label class="field">
            <span>Folder</span>
            <input v-model="selected.path" placeholder="/path/to/watch" />
          </label>
          <div class="row">
            <button v-if="app.nativeDialogs" type="button" class="ghost" @click="pick('path')">Browse</button>
            <PathBrowser v-else v-model="selected.path" :allow-files="false" />
            <label class="check"><input v-model="selected.enabled" type="checkbox" /> Enable</label>
          </div>
          <div class="grid-2">
            <label class="field">
              <span>Output</span>
              <select v-model="selected.output_mode">
                <option value="directory">Save to folder</option>
                <option value="overwrite">Overwrite original</option>
              </select>
            </label>
            <label class="field">
              <span>Destination</span>
              <input v-model="selected.output_dir" placeholder="Output folder" />
            </label>
          </div>
          <div class="row">
            <button v-if="app.nativeDialogs" type="button" class="ghost" @click="pick('output_dir')">Browse</button>
            <PathBrowser v-else v-model="selected.output_dir" :allow-files="false" />
          </div>
          <div class="type-pick compact">
            <button type="button" :class="{ on: section === 'image' }" @click="section = 'image'">Image</button>
            <button type="button" :class="{ on: section === 'audio' }" @click="section = 'audio'">Audio</button>
            <button type="button" :class="{ on: section === 'video' }" @click="section = 'video'">Video</button>
          </div>
          <p class="job-path">Turn a type on to pick up those files. Anything else in the folder is ignored.</p>
          <SettingsForm v-model="selected" :kind="section" :show-enable="true" />
          <p v-if="error" class="err">{{ error }}</p>
          <div class="row">
            <button class="primary" type="submit">Save</button>
            <button v-if="selected.id" type="button" class="ghost" @click="api.enableFolder(selected.id, !selected.enabled).then(refresh)">{{ selected.enabled ? "Disable" : "Enable" }}</button>
            <button v-if="selected.id" type="button" class="ghost" @click="api.scan(selected.id).then(refresh)">Scan</button>
            <button v-if="selected.id" type="button" class="ghost" @click="api.clearHistory(selected.id)">Clear history</button>
            <button v-if="selected.id" type="button" class="ghost danger" @click="api.deleteFolder(selected.id).then(() => { selected = null; refresh(); })">Delete</button>
          </div>
        </div>
      </form>
      <div v-else class="panel empty">Select a folder, or add one.</div>
    </div>

    <div v-if="confirmOpen" class="sheet">
      <div class="sheet-card narrow">
        <div class="sheet-head"><h2>Overwrite files in this folder?</h2></div>
        <div class="sheet-body">
          <p>New files will replace the originals. You will not be asked again unless overwrite is turned off and on.</p>
        </div>
        <div class="sheet-foot">
          <button class="ghost" type="button" @click="confirmOpen = false">Cancel</button>
          <button class="primary" type="button" @click="save(true)">Overwrite</button>
        </div>
      </div>
    </div>
  </div>
</template>
