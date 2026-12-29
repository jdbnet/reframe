import { Component, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import { NgIcon, provideIcons } from '@ng-icons/core';
import { lucideCornerLeftUp, lucideDownload, lucideFile, lucideFilm, lucideFolder, lucideImage, lucideMusic, lucideTrash2, lucideUpload } from '@ng-icons/lucide';
import { toast } from '@spartan-ng/brain/sonner';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmCheckboxImports } from '@spartan-ng/helm/checkbox';
import { HlmProgressImports } from '@spartan-ng/helm/progress';
import { HlmSkeletonImports } from '@spartan-ng/helm/skeleton';
import { Api, FileEntry, Kind, Listing, OutputMode, Profile, errorMessage } from '../../core/api';
import { bytes } from '../../core/format';
import { KINDS, defaultProfile, kindOf } from '../../core/profile';
import { Session } from '../../core/session';
import { attempt } from '../../shared/attempt';
import { Confirm } from '../../shared/confirm';
import { EmptyState } from '../../shared/empty-state';
import { OutputFields } from '../../shared/output-fields';
import { RecipePicker } from '../../shared/recipe-picker';
import { ScanDialog } from '../../shared/scan-dialog';
import { TestDialog } from '../../shared/test-dialog';

const PROFILE_KEY = 'reframe-profile';
/** Keeps a huge folder from making the page crawl. */
const STEP = 200;

/** A file's type, 'any' for a folder, or empty when it cannot be told from the name. */
type Holds = Kind | 'any' | '';

@Component({
  selector: 'app-convert',
  imports: [Confirm, EmptyState, NgIcon, OutputFields, RecipePicker, ScanDialog, TestDialog, HlmButtonImports, HlmCheckboxImports, HlmProgressImports, HlmSkeletonImports],
  providers: [provideIcons({ lucideCornerLeftUp, lucideDownload, lucideFile, lucideFilm, lucideFolder, lucideImage, lucideMusic, lucideTrash2, lucideUpload })],
  templateUrl: './convert.html',
})
export class Convert {
  private readonly api = inject(Api);
  private readonly router = inject(Router);
  readonly session = inject(Session);

  readonly listing = signal<Listing | null>(null);
  readonly error = signal('');
  readonly loading = signal(false);
  readonly limit = signal(STEP);
  /** Chosen paths and what each holds, kept while moving between folders. */
  readonly chosen = signal(new Map<string, Holds>());
  /** The types worth offering settings for: those chosen, or all of them before that is known. */
  readonly offered = computed<Kind[]>(() => {
    const holds = [...this.chosen().values()];
    const found = KINDS.map((k) => k.kind).filter((kind) => holds.includes(kind));
    return found.length && !holds.includes('any') ? found : KINDS.map((k) => k.kind);
  });
  /** The file a test encode would use: the first chosen one whose type is switched on. */
  readonly testable = computed(() => [...this.chosen()].find(([, holds]) => holds && holds !== 'any' && this.profile()[holds].enabled)?.[0] ?? '');
  readonly testing = signal(false);
  readonly scanning = signal(false);
  readonly nothingOn = computed(() => this.offered().every((kind) => !this.profile()[kind].enabled));
  readonly profile = signal<Profile>(stored());
  readonly mode = signal<OutputMode>('directory');
  readonly dir = signal('');
  readonly busy = signal(false);
  readonly uploading = signal<number | null>(null);
  readonly dragging = signal(false);
  readonly confirming = signal(false);
  readonly deleting = signal(false);
  readonly doomed = signal<FileEntry | null>(null);
  readonly canUpload = computed(() => !this.session.desktop() && !!this.listing()?.places.uploads);
  readonly shown = computed(() => this.listing()?.entries.slice(0, this.limit()) ?? []);
  readonly allChosen = computed(() => {
    const entries = this.listing()?.entries ?? [];
    return !!entries.length && entries.every((e) => this.chosen().has(e.path));
  });
  readonly bytes = bytes;
  private latest = 0;

  constructor() {
    void this.open('');
  }

  async open(path: string): Promise<void> {
    const request = ++this.latest;
    this.loading.set(true);
    try {
      const listing = await this.api.files(path);
      if (request !== this.latest) return;
      this.listing.set(listing);
      this.limit.set(STEP);
      this.error.set('');
      if (!this.dir()) this.dir.set(listing.places.output);
    } catch (err) {
      if (request === this.latest) this.error.set(errorMessage(err, 'Could not open that folder'));
    } finally {
      if (request === this.latest) this.loading.set(false);
    }
  }

  toggle(entry: FileEntry, on: boolean): void {
    const next = new Map(this.chosen());
    if (on) next.set(entry.path, entry.dir ? 'any' : entry.kind);
    else next.delete(entry.path);
    this.choose(next);
  }

  /** Switches a type on the first time a file of that type is chosen. */
  private choose(next: Map<string, Holds>): void {
    const before = new Set(this.chosen().values());
    this.chosen.set(next);
    for (const kind of new Set(next.values())) {
      if (kind && kind !== 'any' && !before.has(kind)) {
        this.profile.update((p) => ({ ...p, [kind]: { ...p[kind], enabled: true } }));
      }
    }
  }

  toggleAll(on: boolean): void {
    for (const entry of this.listing()?.entries ?? []) this.toggle(entry, on);
  }

  clearChosen(): void {
    this.chosen.set(new Map());
  }

  icon(entry: FileEntry): string {
    if (entry.dir) return 'lucideFolder';
    return KINDS.find((k) => k.kind === entry.kind)?.icon ?? 'lucideFile';
  }

  details(entry: FileEntry): string {
    if (entry.dir) return 'Folder';
    const type = entry.name.split('.').pop()!.toUpperCase();
    return [type, entry.width ? `${entry.width}×${entry.height}` : '', bytes(entry.size)].filter(Boolean).join(' · ');
  }

  preview(entry: FileEntry): string {
    return entry.kind === 'image' || entry.kind === 'video' ? this.api.thumbnailUrl(entry.path, entry.modified) : '';
  }

  downloadUrl = (entry: FileEntry) => this.api.downloadUrl(entry.path);

  /** Uploads and converted files are the app's own, so they can be removed here. */
  removable(entry: FileEntry): boolean {
    const places = this.listing()?.places;
    if (!places?.uploads || entry.dir) return false;
    return [places.uploads, places.output].some((place) => entry.path.startsWith(`${place}/`));
  }

  ask(entry: FileEntry): void {
    this.doomed.set(entry);
    this.deleting.set(true);
  }

  async remove(): Promise<void> {
    const entry = this.doomed()!;
    if (!(await attempt(() => this.api.deleteFile(entry.path), 'Could not delete that file', 'File deleted'))) return;
    this.toggle(entry, false);
    await this.open(this.listing()!.path);
  }

  /** Desktop only: the system chooser. */
  async pick(directory: boolean): Promise<void> {
    await attempt(async () => {
      const { path } = await this.api.pick(directory);
      if (!path) return;
      if (directory) await this.open(path);
      else this.choose(new Map(this.chosen()).set(path, kindOf(path)));
    }, 'Could not open the file chooser');
  }

  drag(event: DragEvent, over: boolean): void {
    if (!this.canUpload() || !event.dataTransfer?.types.includes('Files')) return;
    event.preventDefault();
    this.dragging.set(over);
  }

  drop(event: DragEvent): void {
    this.drag(event, false);
    if (this.canUpload()) void this.upload(event.dataTransfer?.files);
  }

  picked(input: HTMLInputElement): void {
    void this.upload(input.files).finally(() => (input.value = ''));
  }

  async upload(list: FileList | null | undefined): Promise<void> {
    if (!list?.length || this.uploading() !== null) return;
    this.uploading.set(0);
    try {
      const { paths } = await this.api.upload([...list], (percent) => this.uploading.set(Math.round(percent)));
      this.choose(new Map([...this.chosen(), ...paths.map((path): [string, Holds] => [path, kindOf(path)])]));
      toast.success(paths.length === 1 ? 'File uploaded' : `${paths.length} files uploaded`);
      await this.open(this.listing()!.places.uploads);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Upload failed');
    } finally {
      this.uploading.set(null);
    }
  }

  async convert(confirmed = false): Promise<void> {
    if (this.mode() === 'overwrite' && !confirmed) {
      this.confirming.set(true);
      return;
    }
    this.busy.set(true);
    await attempt(async () => {
      const profile = this.profile();
      const { queued } = await this.api.enqueue({
        paths: [...this.chosen().keys()],
        outputMode: this.mode(),
        outputDir: this.dir(),
        confirmOverwrite: confirmed,
        profile,
      });
      localStorage.setItem(PROFILE_KEY, JSON.stringify(profile));
      toast.success(queued === 1 ? '1 file queued' : `${queued} files queued`);
      await this.router.navigate(['/']);
    }, 'Could not queue those files');
    this.busy.set(false);
  }
}

/** The settings last used in this browser. */
function stored(): Profile {
  const base = defaultProfile();
  try {
    const saved = JSON.parse(localStorage.getItem(PROFILE_KEY) ?? 'null');
    if (!saved) return base;
    return { image: { ...base.image, ...saved.image }, audio: { ...base.audio, ...saved.audio }, video: { ...base.video, ...saved.video } };
  } catch {
    return base;
  }
}
