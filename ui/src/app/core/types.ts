export interface AuthStatus {
  authRequired: boolean;
  authenticated: boolean;
  username: string;
  desktop: boolean;
  version?: string;
}

export interface AppearanceSettings {
  /** #rrggbb, or empty for the built-in colour. */
  accent: string;
}

export type Kind = 'image' | 'audio' | 'video';
export type OutputMode = 'directory' | 'overwrite';
export type Status = 'pending' | 'processing' | 'success' | 'skipped' | 'failed' | 'cancelled';

export interface ImageSettings {
  enabled: boolean;
  format: string;
  width: number;
  height: number;
  fitMode: string;
  preserveAspect: boolean;
  quality: number;
  skipMatching: boolean;
  removeLocation: boolean;
}

export interface AudioSettings {
  enabled: boolean;
  codec: string;
  bitrate: string;
  container: string;
  skipMatching: boolean;
  keepOriginalIfLarger: boolean;
  loudness: boolean;
  channels: number;
  trimStart: string;
  trimEnd: string;
}

export interface VideoSettings {
  enabled: boolean;
  videoCodec: string;
  audioCodec: string;
  resolution: string;
  crf: string;
  preset: string;
  tune: string;
  profile: string;
  container: string;
  keepExtraStreams: boolean;
  skipMatching: boolean;
  keepOriginalIfLarger: boolean;
  hardware: string;
  targetQuality: number;
  audioLanguages: string;
  subtitleLanguages: string;
  hdr: string;
  deinterlace: boolean;
  cropBars: boolean;
  fps: number;
  loudness: boolean;
  trimStart: string;
  trimEnd: string;
}

export interface Profile {
  image: ImageSettings;
  audio: AudioSettings;
  video: VideoSettings;
}

export interface Hardware {
  backend: string;
  name: string;
  codecs: string[];
}

export interface TestConversion {
  id: string;
  kind: Kind;
  status: 'running' | 'done' | 'failed';
  progress: number;
  error: string;
  originalSize: number;
  estimate: number;
  seconds: number;
  note: string;
  hasBefore: boolean;
  hasAfter: boolean;
}

export interface ScanReport {
  files: number;
  convert: number;
  skip: number;
  unreadable: number;
  convertSize: number;
  estimate: number;
  truncated: boolean;
  groups: { kind: Kind; label: string; files: number; size: number }[];
  /** The largest file of each type that would be converted. */
  samples: Partial<Record<Kind, string>>;
}

export interface ApiKey {
  id: string;
  name: string;
  role: 'client' | 'worker';
  created: number;
  lastUsed: number;
}

export interface Preset {
  id: string;
  name: string;
  description?: string;
  builtIn: boolean;
  profile: Profile;
}

export interface Job {
  id: number;
  kind: Kind;
  status: Status;
  sourcePath: string;
  outputPath: string;
  resultPath: string;
  outputMode: OutputMode;
  folderId?: number;
  originalSize: number;
  outputSize: number;
  progress: number;
  detail: string;
  error: string;
  command: string;
  createdAt: number;
  startedAt: number;
  finishedAt: number;
}

export interface QueueSettings {
  paused: boolean;
  windowStart: string;
  windowEnd: string;
}

export interface QueueState {
  jobs: Job[];
  pending: number;
  processing: number;
  queue: QueueSettings;
  allowed: boolean;
  reason: '' | 'paused' | 'outside_window';
}

export interface EnqueueRequest {
  paths: string[];
  outputMode: OutputMode;
  outputDir: string;
  confirmOverwrite: boolean;
  profile: Profile;
}

export interface HistoryPage {
  jobs: Job[];
  total: number;
  page: number;
  size: number;
}

export interface Totals {
  success: number;
  skipped: number;
  failed: number;
  cancelled: number;
  saved: number;
  original: number;
  seconds: number;
}

export interface Reports {
  totals: Totals;
  kinds: Record<Kind, Totals>;
  days: (Totals & { date: string })[];
}

export interface LogEntry {
  id: number;
  time: number;
  level: string;
  message: string;
}

export interface Folder {
  id: number;
  path: string;
  enabled: boolean;
  outputMode: OutputMode;
  outputDir: string;
  profile: Profile;
}

export interface FolderInput extends Omit<Folder, 'id'> {
  confirmOverwrite: boolean;
  newOnly?: boolean;
}

export interface Root {
  name: string;
  path: string;
}

export interface FileEntry {
  name: string;
  path: string;
  dir: boolean;
  kind: Kind | '';
  size: number;
  modified: number;
  width?: number;
  height?: number;
}

export interface Listing {
  path: string;
  parent?: string;
  roots: Root[] | null;
  places: { uploads: string; output: string };
  entries: FileEntry[];
}

export interface EngineSettings {
  /** Videos at once; audio and images have their own counts. */
  workers: number;
  audioWorkers: number;
  imageWorkers: number;
  /** 0 means all of them. */
  cores: number;
  minFreeGb: number;
}

export interface Settings {
  engine: EngineSettings;
  notifications: {
    events: string[] | null;
    gotifyUrl: string;
    hasWebhookUrl: boolean;
    hasDiscordUrl: boolean;
    hasNtfyUrl: boolean;
    hasNtfyToken: boolean;
    hasGotifyToken: boolean;
  };
  cpuCount: number;
  ffmpegPath: string;
  tempDir: string;
}

export interface NotificationUpdate {
  events: string[];
  gotifyUrl: string;
  /** Left out to keep the saved value, empty to remove it. */
  webhookUrl?: string;
  discordUrl?: string;
  ntfyUrl?: string;
  ntfyToken?: string;
  gotifyToken?: string;
}
