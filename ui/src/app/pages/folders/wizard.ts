import { Component, ElementRef, OnInit, computed, inject, signal, viewChild } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { NgIcon, provideIcons } from '@ng-icons/core';
import { lucideCheck, lucideFlaskConical, lucideFolderOpen } from '@ng-icons/lucide';
import { toast } from '@spartan-ng/brain/sonner';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmInputImports } from '@spartan-ng/helm/input';
import { HlmSpinnerImports } from '@spartan-ng/helm/spinner';
import { Api, errorMessage } from '../../core/api';
import { baseName, bytes } from '../../core/format';
import { KINDS, countOf, defaultProfile, matching, recipesFor } from '../../core/profile';
import { Session } from '../../core/session';
import { Kind, OutputMode, Preset, Profile, ScanReport } from '../../core/types';
import { PageTitle } from '../../core/page';
import { Confirm } from '../../shared/confirm';
import { FolderBrowser } from '../../shared/folder-browser';
import { PathField } from '../../shared/path-field';
import { RecipePicker } from '../../shared/recipe-picker';
import { TestDialog } from '../../shared/test-dialog';

const STEPS = ['Folder', 'Convert', 'Results', 'Review'];

/** Sets up a watch folder one question at a time. */
@Component({
  selector: 'app-folder-wizard',
  imports: [Confirm, FolderBrowser, NgIcon, PathField, RecipePicker, RouterLink, TestDialog, HlmButtonImports, HlmInputImports, HlmSpinnerImports],
  providers: [provideIcons({ lucideCheck, lucideFlaskConical, lucideFolderOpen })],
  host: { class: 'mx-auto flex w-full max-w-2xl flex-col gap-5' },
  template: `
    <nav aria-label="Progress">
      <ol class="flex items-center gap-2">
        @for (label of steps; track label; let i = $index) {
          <li class="flex flex-1 flex-col gap-1.5">
            <span class="h-1 rounded-full" [class]="i <= step() ? 'bg-primary' : 'bg-muted'" aria-hidden="true"></span>
            <button type="button" class="flex items-center gap-1 text-left text-xs disabled:cursor-default" [class]="i === step() ? 'font-medium' : 'text-muted-foreground'" [disabled]="i >= step()" [attr.aria-current]="i === step() ? 'step' : null" (click)="go(i)">
              @if (i < step()) {
                <ng-icon name="lucideCheck" class="text-primary" aria-hidden="true" />
              }
              {{ label }}
            </button>
          </li>
        }
      </ol>
    </nav>

    <div>
      <h2 #heading tabindex="-1" class="text-lg font-semibold outline-none">{{ titles[step()] }}</h2>
      <p class="text-muted-foreground text-sm">{{ hints[step()] }}</p>
    </div>

    @switch (step()) {
      @case (0) {
        @if (session.desktop()) {
          <div class="bg-card flex flex-col gap-2 rounded-lg border p-4">
            <app-path-field inputId="watch-path" [value]="path()" (valueChange)="choose($event)" />
          </div>
        } @else {
          <app-folder-browser [value]="path()" (valueChange)="choose($event)" />
        }
        @if (path()) {
          <div class="bg-card rounded-lg border p-4" role="status">
            <p class="text-sm font-medium break-all">{{ name() }}</p>
            @if (contentsError()) {
              <p class="text-danger mt-1 text-sm">{{ contentsError() }}</p>
            } @else if (contents(); as c) {
              <p class="text-muted-foreground mt-1 text-sm">{{ inside() }}</p>
            } @else {
              <p class="text-muted-foreground mt-1 flex items-center gap-2 text-sm"><hlm-spinner />Looking inside…</p>
            }
          </div>
        }
      }

      @case (1) {
        <app-recipe-picker [(profile)]="profile" [notes]="notes()" [kinds]="order()" prefix="n" />
      }

      @case (2) {
        <fieldset class="flex flex-col gap-2">
          <legend class="mb-2 text-sm font-medium">Where should converted files go?</legend>
          <label [class]="card">
            <input type="radio" name="mode" class="accent-primary mt-0.5" [checked]="mode() === 'directory'" (change)="mode.set('directory')" />
            <span><span class="block text-sm font-medium">Into another folder</span><span class="text-muted-foreground block text-xs">Your originals stay exactly as they are.</span></span>
          </label>
          @if (mode() === 'directory') {
            <div class="ps-7">
              <label class="sr-only" for="watch-out">Output folder</label>
              <app-path-field inputId="watch-out" [(value)]="dir" />
            </div>
          }
          <label [class]="card">
            <input type="radio" name="mode" class="accent-primary mt-0.5" [checked]="mode() === 'overwrite'" (change)="mode.set('overwrite')" />
            <span><span class="block text-sm font-medium">Replace the originals</span><span class="text-muted-foreground block text-xs">Saves the most space. Each original is removed once its replacement is complete, and cannot be got back.</span></span>
          </label>
        </fieldset>

        <fieldset class="flex flex-col gap-2">
          <legend class="mb-2 text-sm font-medium">What about the files already in there?</legend>
          <label [class]="card">
            <input type="radio" name="existing" class="accent-primary mt-0.5" [checked]="!newOnly()" (change)="newOnly.set(false)" />
            <span><span class="block text-sm font-medium">Convert them too</span><span class="text-muted-foreground block text-xs">{{ existing() }}</span></span>
          </label>
          <label [class]="card">
            <input type="radio" name="existing" class="accent-primary mt-0.5" [checked]="newOnly()" (change)="newOnly.set(true)" />
            <span><span class="block text-sm font-medium">Only new files</span><span class="text-muted-foreground block text-xs">Leave what is there now, and convert what arrives from now on.</span></span>
          </label>
        </fieldset>
      }

      @case (3) {
        <dl class="bg-card divide-y rounded-lg border">
          @for (row of summary(); track row.label) {
            <div class="grid grid-cols-[1fr_auto] items-start gap-x-3 gap-y-0.5 p-3 sm:grid-cols-[5rem_1fr_auto]">
              <dt class="text-muted-foreground col-span-2 text-xs leading-5 sm:col-span-1">{{ row.label }}</dt>
              <dd class="min-w-0 text-sm break-words">{{ row.value }}</dd>
              <button hlmBtn variant="link" size="xs" type="button" [attr.aria-label]="'Change ' + row.label.toLowerCase()" (click)="go(row.step)">Change</button>
            </div>
          }
        </dl>

        @if (!newOnly()) {
          <div class="bg-card rounded-lg border p-4" role="status">
            @if (estimate(); as e) {
              @if (e.convert) {
                <p class="text-2xl font-semibold tabular-nums">{{ saving() }}</p>
                <p class="text-muted-foreground text-sm">{{ e.convert }} {{ e.convert === 1 ? 'file' : 'files' }} to convert now, {{ size(e.convertSize) }} becoming about {{ size(e.estimate) }}. A rough guess; a test gives a better one.</p>
              } @else {
                <p class="text-muted-foreground text-sm">Nothing in there needs converting yet. New files are picked up as they arrive.</p>
              }
            } @else if (estimateError()) {
              <p class="text-muted-foreground text-sm">{{ estimateError() }}</p>
            } @else {
              <p class="text-muted-foreground flex items-center gap-2 text-sm"><hlm-spinner />Working out what this might save…</p>
            }
          </div>
        }

        @if (samples().length) {
          <div class="flex flex-wrap items-center gap-2">
            <span class="text-muted-foreground text-sm">Not sure? Try it on a real file first:</span>
            @for (sample of samples(); track sample.kind) {
              <button hlmBtn variant="outline" size="sm" type="button" (click)="test(sample.path)"><ng-icon name="lucideFlaskConical" aria-hidden="true" />Test {{ sample.label }}</button>
            }
          </div>
        }
      }
    }

    @if (error()) {
      <p class="text-danger text-sm" role="alert">{{ error() }}</p>
    }

    <div class="bg-background sticky bottom-0 z-10 -mx-1 flex items-center gap-2 px-1 py-3">
      <a hlmBtn variant="ghost" routerLink="/folders">Cancel</a>
      @if (blocker()) {
        <p class="text-muted-foreground ms-auto text-right text-xs">{{ blocker() }}</p>
      }
      @if (step()) {
        <button hlmBtn variant="outline" type="button" [class.ms-auto]="!blocker()" (click)="go(step() - 1)">Back</button>
      }
      <button hlmBtn type="button" [class.ms-auto]="!step() && !blocker()" [disabled]="!!blocker() || busy()" (click)="next()">
        {{ step() < 3 ? 'Next' : busy() ? 'Starting…' : 'Start watching' }}
      </button>
    </div>

    <app-test-dialog [(open)]="testing" [path]="sample()" [profile]="profile()" />
    <app-confirm [(open)]="overwriting" title="Replace originals?" description="Every file converted from this folder replaces the original. This cannot be undone." action="Replace originals" (confirmed)="create(true)" />
  `,
})
export class FolderWizard implements OnInit {
  private readonly api = inject(Api);
  private readonly router = inject(Router);
  private readonly title = inject(PageTitle);
  readonly session = inject(Session);
  private readonly heading = viewChild<ElementRef<HTMLElement>>('heading');

  readonly steps = STEPS;
  readonly titles = ['Which folder should Reframe watch?', 'What should happen to new files?', 'What about the results?', 'Ready to go?'];
  readonly hints = [
    'Open the folder that files arrive in. Everything inside it counts, including subfolders.',
    'Switch on the types to convert and pick a choice for each. Types left off are ignored.',
    'You can change any of this later.',
    'Files are converted once they have stopped changing for a couple of minutes.',
  ];
  readonly card = 'has-checked:border-primary has-checked:bg-primary/5 hover:bg-muted/60 flex cursor-pointer items-start gap-3 rounded-md border p-3 transition-colors';
  readonly size = bytes;

  readonly step = signal(0);
  readonly path = signal('');
  readonly name = computed(() => baseName(this.path()) || this.path());
  readonly contents = signal<ScanReport | null>(null);
  readonly contentsError = signal('');
  readonly profile = signal<Profile>(defaultProfile());
  readonly mode = signal<OutputMode>('directory');
  readonly dir = signal('');
  readonly newOnly = signal(false);
  readonly estimate = signal<ScanReport | null>(null);
  readonly estimateError = signal('');
  readonly presets = signal<Preset[]>([]);
  readonly busy = signal(false);
  readonly error = signal('');
  readonly testing = signal(false);
  readonly sample = signal('');
  readonly overwriting = signal(false);

  private outputRoot = '';
  /** The folder the types were last switched on for, so going back does not undo a choice. */
  private setUpFor = '';
  private looking = 0;
  private guessing = 0;
  private timer = 0;

  /** How many files of each type are in the folder. */
  private readonly found = computed(() => {
    const groups = this.contents()?.groups ?? [];
    return Object.fromEntries(
      KINDS.map(({ kind }) => {
        const mine = groups.filter((g) => g.kind === kind);
        return [kind, { files: mine.reduce((n, g) => n + g.files, 0), size: mine.reduce((n, g) => n + g.size, 0) }];
      }),
    ) as Record<Kind, { files: number; size: number }>;
  });
  readonly notes = computed(() => {
    const found = this.found();
    return Object.fromEntries(KINDS.map(({ kind }) => [kind, found[kind].files ? `${found[kind].files} here now, ${bytes(found[kind].size)}` : 'None here yet'])) as Record<Kind, string>;
  });
  /** What is in the folder comes first. */
  readonly order = computed(() => {
    const found = this.found();
    return (['video', 'image', 'audio'] as Kind[]).sort((a, b) => Number(!found[a].files) - Number(!found[b].files));
  });
  readonly inside = computed(() => {
    const found = this.found();
    const parts = KINDS.filter((k) => found[k.kind].files).map((k) => `${countOf(k.kind, found[k.kind].files)} (${bytes(found[k.kind].size)})`);
    const some = this.contents()?.truncated ? 'At least ' : '';
    return parts.length ? `${some}${parts.join(', ')}` : 'No images, audio or video yet. That is fine for a folder files will arrive in.';
  });
  readonly existing = computed(() => {
    const files = this.contents()?.files ?? 0;
    return files ? `Work through the ${files} already there, skipping any that need nothing done.` : 'There is nothing there at the moment.';
  });
  readonly enabled = computed(() => KINDS.filter((k) => this.profile()[k.kind].enabled));
  readonly blocker = computed(() => {
    if (this.step() === 0 && !this.path()) return 'Open a folder to carry on';
    if (this.step() === 1 && !this.enabled().length) return 'Switch on at least one type';
    if (this.step() === 2 && this.mode() === 'directory' && !this.dir()) return 'Choose an output folder';
    return '';
  });
  readonly summary = computed(() => {
    const recipes = recipesFor(this.presets());
    const enabled = this.enabled();
    const inOrder = this.order().flatMap((kind) => enabled.filter((k) => k.kind === kind));
    const choices = inOrder.map((k) => `${k.label}: ${matching(recipes[k.kind], k.kind, this.profile())?.name ?? 'your own settings'}`);
    return [
      { label: 'Watch', value: this.path(), step: 0 },
      { label: 'Convert', value: choices.join(' · '), step: 1 },
      { label: 'Results', value: this.mode() === 'overwrite' ? 'Replace the originals' : `Saved to ${this.dir()}`, step: 2 },
      { label: 'Existing', value: this.newOnly() ? 'Left alone' : 'Converted too', step: 2 },
    ];
  });
  readonly saving = computed(() => {
    const e = this.estimate();
    if (!e?.convertSize) return '';
    const percent = Math.round((1 - e.estimate / e.convertSize) * 100);
    return percent > 0 ? `About ${bytes(e.convertSize - e.estimate)} saved (${percent}%)` : 'Unlikely to save space';
  });
  readonly samples = computed(() => {
    const samples = (this.newOnly() ? this.contents() : this.estimate())?.samples ?? {};
    const labels: Record<Kind, string> = { video: 'a video', image: 'a picture', audio: 'a track' };
    return this.enabled()
      .filter((k) => samples[k.kind])
      .map((k) => ({ kind: k.kind, path: samples[k.kind]!, label: labels[k.kind] }));
  });

  constructor() {
    this.title.detail.set('New folder');
  }

  async ngOnInit(): Promise<void> {
    try {
      const [listing, presets] = await Promise.all([this.api.files(''), this.api.presets()]);
      this.outputRoot = listing.places.output;
      this.presets.set(presets);
    } catch (err) {
      this.error.set(errorMessage(err, 'Could not load the choices'));
    }
  }

  /** Looks inside a folder once browsing pauses on it. */
  choose(path: string): void {
    if (path === this.path()) return;
    this.path.set(path);
    this.contents.set(null);
    this.contentsError.set('');
    clearTimeout(this.timer);
    const run = ++this.looking;
    if (!path) return;
    this.timer = window.setTimeout(async () => {
      try {
        const report = await this.api.scanLibrary(path, everything());
        if (run === this.looking) this.contents.set(report);
      } catch (err) {
        if (run === this.looking) this.contentsError.set(errorMessage(err, 'Could not look inside that folder'));
      }
    }, 300);
  }

  go(step: number): void {
    this.error.set('');
    this.step.set(step);
    if (step === 3) void this.guess();
    // Moves the reader to the new question.
    setTimeout(() => this.heading()?.nativeElement.focus());
  }

  async next(): Promise<void> {
    switch (this.step()) {
      case 0:
        await this.setUp();
        this.go(1);
        break;
      case 3:
        await this.create();
        break;
      default:
        this.go(this.step() + 1);
    }
  }

  /** Starts with the suggested choice for every type the folder holds. */
  private async setUp(): Promise<void> {
    const path = this.path();
    if (this.setUpFor === path) return;
    // The first look may still be running.
    if (!this.contents() && !this.contentsError()) {
      try {
        this.contents.set(await this.api.scanLibrary(path, everything()));
      } catch {
        // The choices still work without knowing what is there.
      }
    }
    this.setUpFor = path;
    const recipes = recipesFor(this.presets());
    const found = this.found();
    const profile = defaultProfile();
    for (const { kind } of KINDS) {
      const suggested = recipes[kind][0]?.profile[kind];
      Object.assign(profile, { [kind]: { ...(suggested ?? profile[kind]), enabled: found[kind].files > 0 } });
    }
    this.profile.set(profile);
    this.dir.set(this.outputRoot ? `${this.outputRoot}/${baseName(path) || 'watched'}` : '');
  }

  private async guess(): Promise<void> {
    const run = ++this.guessing;
    this.estimate.set(null);
    this.estimateError.set('');
    try {
      const report = await this.api.scanLibrary(this.path(), this.profile());
      if (run === this.guessing) this.estimate.set(report);
    } catch (err) {
      if (run === this.guessing) this.estimateError.set(errorMessage(err, 'Could not work out an estimate'));
    }
  }

  test(path: string): void {
    this.sample.set(path);
    this.testing.set(true);
  }

  async create(confirmed = false): Promise<void> {
    this.error.set('');
    if (this.mode() === 'overwrite' && !confirmed) {
      this.overwriting.set(true);
      return;
    }
    this.busy.set(true);
    try {
      await this.api.saveFolder({
        path: this.path(),
        enabled: true,
        outputMode: this.mode(),
        outputDir: this.dir(),
        profile: this.profile(),
        confirmOverwrite: confirmed,
        newOnly: this.newOnly(),
      });
      const files = this.newOnly() ? 0 : (this.estimate()?.convert ?? 0);
      toast.success(`Watching ${this.name()}`, { description: files ? `Starting on the ${files === 1 ? 'file' : `${files} files`} already there.` : 'New files are converted as they arrive.' });
      await this.router.navigate([files ? '/' : '/folders']);
    } catch (err) {
      this.error.set(errorMessage(err, 'Could not save the folder'));
    } finally {
      this.busy.set(false);
    }
  }
}

/** Every type switched on, to see all that a folder holds. */
function everything(): Profile {
  const profile = defaultProfile();
  for (const { kind } of KINDS) profile[kind].enabled = true;
  return profile;
}
