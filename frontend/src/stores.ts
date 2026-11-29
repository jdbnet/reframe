import { defineStore } from "pinia";
import { api } from "./api";
import { applyAccent } from "./theme";

export const useApp = defineStore("app", {
  state: () => ({
    mode: "server",
    nativeDialogs: false,
    authRequired: false,
    accent: "#1ebe8a",
  }),
  actions: {
    async load() {
      const caps = await api.capabilities();
      this.mode = caps.mode;
      this.nativeDialogs = !!caps.native_dialogs;
      this.authRequired = !!caps.auth_required;
      try {
        const settings = await api.settings();
        this.accent = settings.accent || "#1ebe8a";
        applyAccent(this.accent);
      } catch {
        applyAccent(this.accent);
      }
    },
  },
});
