import { createApp } from "vue";
import { createPinia } from "pinia";
import { createRouter, createWebHashHistory } from "vue-router";
import App from "./App.vue";
import Queue from "./views/Queue.vue";
import Watch from "./views/Watch.vue";
import Settings from "./views/Settings.vue";
import "./style.css";

const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: "/", component: Queue },
    { path: "/watch", component: Watch },
    { path: "/settings", component: Settings },
  ],
});

createApp(App).use(createPinia()).use(router).mount("#app");
