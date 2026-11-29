export type Sections = {
  image: ImageSection;
  audio: AudioSection;
  video: VideoSection;
};

export type ImageSection = {
  enabled: boolean;
  format: string;
  width: number;
  height: number;
  fit_mode: string;
  preserve_aspect: boolean;
  quality: number;
};

export type AudioSection = {
  enabled: boolean;
  codec: string;
  bitrate: string;
  container: string;
  keep_original_if_larger: boolean;
  custom_flags: string;
};

export type VideoSection = {
  enabled: boolean;
  video_codec: string;
  audio_codec: string;
  resolution: string;
  crf: string;
  preset: string;
  tune: string;
  profile: string;
  container: string;
  keep_extra_streams: boolean;
  keep_original_if_larger: boolean;
  custom_flags: string;
};

export type Job = {
  id: number;
  kind: string;
  source_path: string;
  output_path: string;
  output_mode: string;
  status: string;
  progress: number;
  original_size: number;
  output_size: number;
  error?: string;
  detail?: string;
  watch_folder_id?: number;
};

export type WatchFolder = {
  id: number;
  path: string;
  enabled: boolean;
  output_mode: string;
  output_dir: string;
  image: ImageSection;
  audio: AudioSection;
  video: VideoSection;
};

export function blankSections(): Sections {
  return {
    image: { enabled: false, format: "jpeg", width: 1920, height: 1080, fit_mode: "fit", preserve_aspect: true, quality: 90 },
    audio: { enabled: false, codec: "libmp3lame", bitrate: "320k", container: "mp3", keep_original_if_larger: false, custom_flags: "" },
    video: {
      enabled: false, video_codec: "libx265", audio_codec: "copy", resolution: "", crf: "22", preset: "medium",
      tune: "", profile: "", container: "mkv", keep_extra_streams: true, keep_original_if_larger: false, custom_flags: "",
    },
  };
}

async function request(path: string, init?: RequestInit) {
  const res = await fetch(path, { credentials: "include", ...init, headers: { "Content-Type": "application/json", ...(init?.headers || {}) } });
  if (!res.ok) {
    const text = await res.text();
    throw new Error(text || res.statusText);
  }
  if (res.status === 204) return null;
  return res.json();
}

export const api = {
  capabilities: () => request("/api/capabilities"),
  status: () => request("/api/status"),
  login: (username: string, password: string) => request("/api/login", { method: "POST", body: JSON.stringify({ username, password }) }),
  jobs: (status = "") => request("/api/jobs" + (status ? `?status=${encodeURIComponent(status)}` : "")),
  enqueue: (body: unknown) => request("/api/jobs", { method: "POST", body: JSON.stringify(body) }),
  cancel: (id: number) => request(`/api/jobs/${id}/cancel`, { method: "POST", body: "{}" }),
  requeue: (id: number) => request(`/api/jobs/${id}/requeue`, { method: "POST", body: "{}" }),
  folders: () => request("/api/folders"),
  saveFolder: (body: unknown, id?: number) => request(id ? `/api/folders/${id}` : "/api/folders", { method: id ? "PUT" : "POST", body: JSON.stringify(body) }),
  enableFolder: (id: number, enabled: boolean) => request(`/api/folders/${id}/enabled`, { method: "POST", body: JSON.stringify({ enabled }) }),
  deleteFolder: (id: number) => request(`/api/folders/${id}`, { method: "DELETE" }),
  scan: (id: number) => request(`/api/folders/${id}/scan`, { method: "POST", body: "{}" }),
  clearHistory: (id: number) => request(`/api/folders/${id}/history`, { method: "DELETE" }),
  settings: () => request("/api/settings"),
  saveSettings: (body: unknown) => request("/api/settings", { method: "PUT", body: JSON.stringify(body) }),
  listDir: (path: string) => request("/api/fs/list?path=" + encodeURIComponent(path)) as Promise<{ path: string; entries: Array<string | { name: string; path: string; is_dir: boolean }> }>,
};
