<script setup lang="ts">
import { onMounted, ref, watch } from "vue";
import { api } from "../api";
import { applyAccent, DEFAULT_ACCENT, normalizeAccent } from "../theme";
import { useApp } from "../stores";

const app = useApp();
const form = ref<any>(null);
const message = ref("");

onMounted(async () => {
  form.value = await api.settings();
  applyAccent(form.value.accent);
});

watch(() => form.value?.accent, (value) => {
  if (value) applyAccent(value);
});

async function save() {
  message.value = "";
  form.value.accent = normalizeAccent(form.value.accent);
  form.value = await api.saveSettings(form.value);
  app.accent = form.value.accent;
  message.value = "Saved";
}
</script>

<template>
  <form v-if="form" class="cards" @submit.prevent="save">
    <div class="page-head">
      <div>
        <h1>Settings</h1>
        <p>{{ form.read_only_engine ? "Engine values come from the server config." : "Stored with this install." }}</p>
      </div>
      <div class="row">
        <span v-if="message" class="pill success">{{ message }}</span>
        <button class="primary" type="submit">Save</button>
      </div>
    </div>

    <section class="card">
      <div class="card-head"><h2>Queue</h2></div>
      <div class="stack">
        <label class="check"><input v-model="form.paused" type="checkbox" /> Pause new work</label>
        <div class="grid-2">
          <label class="field"><span>Window start</span><input v-model="form.window_start" placeholder="HH:MM" /></label>
          <label class="field"><span>Window end</span><input v-model="form.window_end" placeholder="HH:MM" /></label>
        </div>
      </div>
    </section>

    <section class="card">
      <div class="card-head"><h2>Engine</h2></div>
      <div class="grid-2">
        <label class="field"><span>ffmpeg</span><input v-model="form.engine.ffmpeg_path" :disabled="form.read_only_engine" placeholder="ffmpeg" /></label>
        <label class="field"><span>Temp</span><input v-model="form.engine.temp_dir" :disabled="form.read_only_engine" /></label>
        <label class="field"><span>Workers</span><input v-model.number="form.engine.workers" :disabled="form.read_only_engine" type="number" min="1" max="16" /></label>
        <label class="field"><span>Threads</span><input v-model.number="form.engine.threads" :disabled="form.read_only_engine" type="number" min="0" max="256" /></label>
        <label class="field"><span>Min free GB</span><input v-model.number="form.engine.min_free_gb" :disabled="form.read_only_engine" type="number" min="1" /></label>
      </div>
    </section>

    <section class="card">
      <div class="card-head"><h2>Notifications</h2></div>
      <div class="grid-2">
        <label class="field"><span>Webhook</span><input v-model="form.notifications.webhook_url" :disabled="form.read_only_engine" /></label>
        <label class="field"><span>ntfy</span><input v-model="form.notifications.ntfy_url" :disabled="form.read_only_engine" /></label>
        <label class="field"><span>ntfy token</span><input v-model="form.notifications.ntfy_token" :disabled="form.read_only_engine" /></label>
        <label class="field"><span>Discord</span><input v-model="form.notifications.discord_webhook_url" :disabled="form.read_only_engine" /></label>
        <label class="field"><span>Gotify</span><input v-model="form.notifications.gotify_url" :disabled="form.read_only_engine" /></label>
        <label class="field"><span>Gotify token</span><input v-model="form.notifications.gotify_token" :disabled="form.read_only_engine" /></label>
      </div>
    </section>

    <section class="card">
      <div class="card-head"><h2>Accent</h2></div>
      <div class="row">
        <input v-model="form.accent" type="color" style="width: 3rem; height: 2.4rem; padding: 0.2rem" />
        <input v-model="form.accent" style="max-width: 10rem" />
        <button class="ghost" type="button" @click="form.accent = DEFAULT_ACCENT">Default</button>
      </div>
    </section>
  </form>
</template>
