<script setup lang="ts">
import { onMounted, ref } from "vue";
import { RouterLink, RouterView } from "vue-router";
import { Clapperboard, FolderOpen, Settings } from "@lucide/vue";
import { api } from "./api";
import { useApp } from "./stores";

const app = useApp();
const loginNeeded = ref(false);
const username = ref("");
const password = ref("");
const error = ref("");

onMounted(async () => {
  try {
    await app.load();
    if (app.authRequired) {
      try {
        await api.settings();
        loginNeeded.value = false;
      } catch {
        loginNeeded.value = true;
      }
    }
  } catch {
    loginNeeded.value = true;
  }
});

async function login() {
  error.value = "";
  try {
    await api.login(username.value, password.value);
    loginNeeded.value = false;
    await app.load();
  } catch (err) {
    error.value = err instanceof Error ? err.message : "Login failed";
  }
}
</script>

<template>
  <div v-if="loginNeeded" class="login">
    <form class="sheet-card narrow" @submit.prevent="login">
      <div class="sheet-head">
        <div class="mark"><i /> Reframe</div>
      </div>
      <div class="sheet-body stack">
        <label class="field"><span>Username</span><input v-model="username" autocomplete="username" /></label>
        <label class="field"><span>Password</span><input v-model="password" type="password" autocomplete="current-password" /></label>
        <p v-if="error" class="err">{{ error }}</p>
      </div>
      <div class="sheet-foot">
        <button class="primary" type="submit">Sign in</button>
      </div>
    </form>
  </div>
  <div v-else class="app">
    <header class="topbar">
      <div class="mark"><i /> Reframe</div>
      <div class="top-meta">{{ app.mode }}</div>
    </header>
    <div class="workspace">
      <nav class="rail">
        <RouterLink class="nav" to="/"><Clapperboard :size="16" /> Queue</RouterLink>
        <RouterLink class="nav" to="/watch"><FolderOpen :size="16" /> Watch</RouterLink>
        <RouterLink class="nav" to="/settings"><Settings :size="16" /> Settings</RouterLink>
      </nav>
      <main class="stage">
        <RouterView />
      </main>
    </div>
    <nav class="tabbar">
      <RouterLink class="nav" to="/"><Clapperboard :size="16" /> Queue</RouterLink>
      <RouterLink class="nav" to="/watch"><FolderOpen :size="16" /> Watch</RouterLink>
      <RouterLink class="nav" to="/settings"><Settings :size="16" /> Settings</RouterLink>
    </nav>
  </div>
</template>
