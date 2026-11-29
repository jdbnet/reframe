<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { File, Folder, Image as ImageIcon, Music, Film } from "@lucide/vue";
import { api, blankSections, type Job, type Sections } from "../api";
import { nativePick } from "../dialogs";
import { useApp } from "../stores";
import PathBrowser from "../components/PathBrowser.vue";
import SettingsForm from "../components/SettingsForm.vue";

const app = useApp();
const jobs = ref<Job[]>([]);
const filter = ref("");
const open = ref(false);
const paths = ref("");
const outputMode = ref("directory");
const outputDir = ref("");
const sections = ref<Sections>(blankSections());
const confirmOpen = ref(false);
const error = ref("");
const step = ref<"pick" | "details">("pick");
const kind = ref<"image" | "audio" | "video">("image");
let timer = 0;
let stream: EventSource | null = null;

const running = computed(() => jobs.value.filter((job) => job.status === "processing").length);

async function refresh() {
  jobs.value = await api.jobs(filter.value);
}

onMounted(() => {
  refresh();
  timer = window.setInterval(refresh, 1500);
  stream = new EventSource("/api/events");
  stream.addEventListener("job", () => { void refresh(); });
  stream.addEventListener("progress", () => { void refresh(); });
});
onUnmounted(() => {
  window.clearInterval(timer);
  stream?.close();
});

function baseName(path: string) {
  const parts = path.split(/[/\\]/);
  return parts[parts.length - 1] || path;
}

function formatBytes(size: number) {
  if (size < 1024) return `${size} B`;
  const units = ["KB", "MB", "GB", "TB"];
  let value = size / 1024;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  return `${value.toFixed(value >= 10 ? 0 : 1)} ${units[unit]}`;
}

function sizeSaved(job: Job) {
  if (job.status !== "success" || !job.original_size) return "";
  const saved = job.original_size - job.output_size;
  if (saved < 0) return `${formatBytes(-saved)} larger`;
  return `${formatBytes(saved)} saved`;
}

async function pick(kind: "file" | "folder" | "out") {
  if (!app.nativeDialogs) return;
  const path = await nativePick(kind === "file" ? "OpenFile" : kind === "folder" ? "OpenFolder" : "PickDirectory");
  if (!path) return;
  if (kind === "out") outputDir.value = path;
  else paths.value = paths.value ? `${paths.value}\n${path}` : path;
}

function addPath(path: string) {
  paths.value = paths.value ? `${paths.value}\n${path}` : path;
}

function newJob() {
  step.value = "pick";
  open.value = true;
  error.value = "";
}

function chooseKind(next: "image" | "audio" | "video") {
  kind.value = next;
  sections.value = blankSections();
  sections.value.image.enabled = next === "image";
  sections.value.audio.enabled = next === "audio";
  sections.value.video.enabled = next === "video";
  if (next === "image") {
    sections.value.image.width = 0;
    sections.value.image.height = 0;
  }
  paths.value = "";
  outputDir.value = "";
  outputMode.value = "directory";
  error.value = "";
  step.value = "details";
  open.value = true;
}

async function run(confirmed = false) {
  error.value = "";
  if (outputMode.value === "overwrite" && !confirmed) {
    confirmOpen.value = true;
    return;
  }
  try {
    const list = paths.value.split("\n").map((p) => p.trim()).filter(Boolean);
    await api.enqueue({
      paths: list,
      output_mode: outputMode.value,
      output_dir: outputDir.value,
      confirm_overwrite: confirmed,
      ...sections.value,
    });
    open.value = false;
    confirmOpen.value = false;
    await refresh();
  } catch (err) {
    error.value = err instanceof Error ? err.message : "Could not queue";
  }
}
</script>

<template>
  <div>
    <div class="page-head">
      <div>
        <h1>Queue</h1>
        <p>{{ jobs.length }} shown<span v-if="running"> · {{ running }} running</span></p>
      </div>
      <div class="toolbar">
        <button class="primary" @click="newJob"><File :size="15" /> New</button>
        <select v-model="filter" aria-label="Filter jobs" @change="refresh">
          <option value="">All jobs</option>
          <option value="pending">Queued</option>
          <option value="processing">Running</option>
          <option value="success">Succeeded</option>
          <option value="skipped">Skipped</option>
          <option value="failed">Failed</option>
        </select>
      </div>
    </div>

    <div class="panel">
      <div v-if="jobs.length === 0" class="empty">
        <p>Start with the kind of file you have.</p>
        <div class="type-pick" style="margin-top: 1rem">
          <button type="button" @click="chooseKind('image')"><ImageIcon :size="18" /> Image</button>
          <button type="button" @click="chooseKind('audio')"><Music :size="18" /> Audio</button>
          <button type="button" @click="chooseKind('video')"><Film :size="18" /> Video</button>
        </div>
      </div>
      <article v-for="job in jobs" :key="job.id" class="job">
        <div class="kind">
          <ImageIcon v-if="job.kind === 'image'" :size="16" />
          <Music v-else-if="job.kind === 'audio'" :size="16" />
          <Film v-else :size="16" />
        </div>
        <div>
          <div class="job-title">{{ baseName(job.source_path) }}</div>
          <div class="job-path">{{ job.source_path }}</div>
          <div v-if="job.status === 'processing'" class="meter" style="margin-top: 0.45rem">
            <span :style="{ width: job.progress + '%' }" />
          </div>
          <div class="job-meta">
            <span class="pill" :class="job.status">{{ job.status }}</span>
            <span v-if="job.detail" class="job-path">{{ job.detail }}</span>
            <span v-if="sizeSaved(job)" class="job-path">{{ sizeSaved(job) }}</span>
            <span v-if="job.error" class="err">{{ job.error }}</span>
            <span style="flex: 1" />
            <button v-if="job.status === 'pending' || job.status === 'processing'" class="ghost" @click="api.cancel(job.id).then(refresh)">Cancel</button>
            <button v-if="job.status === 'failed' || job.status === 'skipped' || job.status === 'success'" class="ghost" @click="api.requeue(job.id).then(refresh)">Requeue</button>
          </div>
        </div>
      </article>
    </div>

    <div v-if="open" class="sheet">
      <div class="sheet-card">
        <template v-if="step === 'pick'">
          <div class="sheet-head">
            <h2>What are you encoding?</h2>
            <button class="ghost" @click="open = false">Close</button>
          </div>
          <div class="sheet-body">
            <div class="type-pick">
              <button type="button" @click="chooseKind('image')"><ImageIcon :size="22" /><strong>Image</strong><span>Resize or convert a picture</span></button>
              <button type="button" @click="chooseKind('audio')"><Music :size="22" /><strong>Audio</strong><span>Change codec, bitrate, or container</span></button>
              <button type="button" @click="chooseKind('video')"><Film :size="22" /><strong>Video</strong><span>Re-encode a video file</span></button>
            </div>
          </div>
        </template>
        <template v-else>
          <div class="sheet-head">
            <h2>{{ kind === "image" ? "Image" : kind === "audio" ? "Audio" : "Video" }}</h2>
            <button class="ghost" @click="step = 'pick'">Back</button>
          </div>
          <div class="sheet-body stack">
            <div class="row">
              <button class="ghost" @click="pick('file')"><File :size="15" /> File</button>
              <button class="ghost" @click="pick('folder')"><Folder :size="15" /> Folder</button>
              <PathBrowser v-if="!app.nativeDialogs" allow-files model-value="" @update:model-value="addPath" />
            </div>
            <label class="field">
              <span>Files</span>
              <textarea v-model="paths" rows="3" placeholder="One path per line" />
            </label>
            <div class="grid-2">
              <label class="field">
                <span>Save as</span>
                <select v-model="outputMode">
                  <option value="directory">A new folder</option>
                  <option value="overwrite">Replace the original</option>
                </select>
              </label>
              <label class="field">
                <span>Folder</span>
                <input v-model="outputDir" :disabled="outputMode === 'overwrite'" placeholder="Where the new files go" />
              </label>
            </div>
            <div class="row">
              <button v-if="app.nativeDialogs" class="ghost" :disabled="outputMode === 'overwrite'" @click="pick('out')">Browse</button>
              <PathBrowser v-else v-model="outputDir" :allow-files="false" />
            </div>
            <SettingsForm v-model="sections" :kind="kind" :show-enable="false" />
            <p v-if="error" class="err">{{ error }}</p>
          </div>
          <div class="sheet-foot">
            <button class="primary" @click="run(false)">Queue</button>
          </div>
        </template>
      </div>
    </div>

    <div v-if="confirmOpen" class="sheet">
      <div class="sheet-card narrow">
        <div class="sheet-head"><h2>Overwrite originals?</h2></div>
        <div class="sheet-body">
          <p>This replaces the selected files. A new extension removes the original once the new file is in place.</p>
        </div>
        <div class="sheet-foot">
          <button class="ghost" @click="confirmOpen = false">Cancel</button>
          <button class="primary" @click="run(true)">Overwrite</button>
        </div>
      </div>
    </div>
  </div>
</template>
