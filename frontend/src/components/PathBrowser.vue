<script setup lang="ts">
import { ref } from "vue";
import { Folder, File } from "@lucide/vue";
import { api } from "../api";

const props = defineProps<{ modelValue: string; allowFiles: boolean }>();
const emit = defineEmits<{ "update:modelValue": [value: string] }>();

type Entry = { name: string; path: string; is_dir: boolean };

const open = ref(false);
const current = ref("");
const entries = ref<Entry[]>([]);
const error = ref("");

async function load(path: string) {
  error.value = "";
  try {
    const data = await api.listDir(path);
    current.value = data.path || "";
    entries.value = (data.entries || []).map((entry) => {
      if (typeof entry === "string") return { name: entry, path: entry, is_dir: true };
      return entry;
    });
  } catch (err) {
    error.value = err instanceof Error ? err.message : "Could not list that path";
  }
}

async function show() {
  open.value = true;
  await load(props.modelValue && props.modelValue.includes("/") ? props.modelValue.replace(/\/[^/]*$/, "") || props.modelValue : "");
}

function choose(entry: Entry) {
  if (entry.is_dir) {
    void load(entry.path);
    return;
  }
  if (props.allowFiles) {
    emit("update:modelValue", entry.path);
    open.value = false;
  }
}

function useFolder() {
  if (!current.value) return;
  emit("update:modelValue", current.value);
  open.value = false;
}

function up() {
  if (!current.value) return;
  const parent = current.value.replace(/\/[^/]+$/, "");
  void load(parent && parent !== current.value ? parent : "");
}
</script>

<template>
  <button class="ghost" type="button" @click="show">Browse</button>
  <div v-if="open" class="sheet" style="z-index: 30">
    <div class="sheet-card">
      <div class="sheet-head">
        <div style="min-width: 0">
          <h2>Browse</h2>
          <div class="job-path">{{ current || "Roots" }}</div>
        </div>
        <button class="ghost" type="button" @click="up">Up</button>
      </div>
      <div class="sheet-body" style="padding: 0.4rem">
        <button v-for="entry in entries" :key="entry.path" class="list-btn" type="button" @click="choose(entry)">
          <span class="row">
            <Folder v-if="entry.is_dir" :size="15" />
            <File v-else :size="15" />
            <span class="job-title">{{ entry.name }}</span>
          </span>
        </button>
        <p v-if="entries.length === 0" class="empty">Nothing to show.</p>
        <p v-if="error" class="err" style="padding: 0.6rem">{{ error }}</p>
      </div>
      <div class="sheet-foot">
        <button class="ghost" type="button" @click="open = false">Close</button>
        <button class="primary" type="button" :disabled="!current" @click="useFolder">Use this folder</button>
      </div>
    </div>
  </div>
</template>
