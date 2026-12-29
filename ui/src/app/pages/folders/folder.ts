import { Component, DestroyRef, OnInit, computed, inject, input, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { HlmButtonImports } from '@spartan-ng/helm/button';
import { HlmSkeletonImports } from '@spartan-ng/helm/skeleton';
import { Api, OutputMode, Profile, errorMessage } from '../../core/api';
import { PageTitle } from '../../core/page';
import { baseName } from '../../core/format';
import { defaultProfile } from '../../core/profile';
import { attempt } from '../../shared/attempt';
import { Confirm } from '../../shared/confirm';
import { OutputFields } from '../../shared/output-fields';
import { PathField } from '../../shared/path-field';
import { ProfileForm } from '../../shared/profile-form';

/** Adds or edits one watch folder. The route id "new" adds one. */
@Component({
  selector: 'app-folder',
  imports: [Confirm, OutputFields, PathField, ProfileForm, RouterLink, HlmButtonImports, HlmSkeletonImports],
  host: { class: 'mx-auto flex w-full max-w-2xl flex-col gap-4' },
  template: `
    @if (loadError()) {
      <p class="text-danger text-sm" role="alert">{{ loadError() }}</p>
    } @else if (ready()) {
      <div class="bg-card grid gap-3 rounded-lg border p-4">
        <label class="text-sm font-medium" for="watch-path">Folder to watch</label>
        <app-path-field inputId="watch-path" [(value)]="path" />
      </div>
      <app-profile-form [(profile)]="profile" prefix="w" />
      <div class="bg-card rounded-lg border p-4">
        <app-output-fields [(mode)]="mode" [(dir)]="dir" prefix="w" />
      </div>
      @if (error()) {
        <p class="text-danger text-sm" role="alert">{{ error() }}</p>
      }
      <div class="flex flex-wrap items-center gap-2">
        @if (!isNew()) {
          <button hlmBtn variant="ghost" type="button" (click)="forgetting.set(true)">Convert everything again</button>
        }
        <a hlmBtn variant="outline" routerLink="/folders" class="ms-auto">Cancel</a>
        <button hlmBtn type="button" [disabled]="busy()" (click)="save()">{{ busy() ? 'Saving…' : 'Save' }}</button>
      </div>
    } @else {
      <hlm-skeleton class="h-40 w-full" />
    }
    <app-confirm [(open)]="forgetting" title="Convert everything again?" description="Reframe forgets which files in this folder it has handled, and queues all of them that need converting." action="Convert again" (confirmed)="forget()" />
    <app-confirm [(open)]="overwriting" title="Replace originals?" description="Every file converted from this folder replaces the original. This cannot be undone." action="Replace originals" (confirmed)="save(true)" />
  `,
})
export class FolderPage implements OnInit {
  private readonly api = inject(Api);
  private readonly router = inject(Router);
  private readonly title = inject(PageTitle);

  readonly id = input.required<string>();
  readonly isNew = computed(() => this.id() === 'new');
  readonly path = signal('');
  readonly mode = signal<OutputMode>('directory');
  readonly dir = signal('');
  readonly profile = signal<Profile>(defaultProfile());
  readonly ready = signal(false);
  readonly busy = signal(false);
  readonly error = signal('');
  readonly loadError = signal('');
  readonly forgetting = signal(false);
  readonly overwriting = signal(false);
  private enabled = true;

  constructor() {
    inject(DestroyRef).onDestroy(() => this.title.detail.set(''));
  }

  async ngOnInit(): Promise<void> {
    try {
      if (this.isNew()) {
        this.dir.set((await this.api.files('')).places.output);
        this.title.detail.set('New folder');
      } else {
        const folder = (await this.api.folders()).find((f) => f.id === Number(this.id()));
        if (!folder) throw new Error('missing');
        this.path.set(folder.path);
        this.mode.set(folder.outputMode);
        this.dir.set(folder.outputDir);
        this.profile.set(folder.profile);
        this.enabled = folder.enabled;
        this.title.detail.set(baseName(folder.path));
      }
      this.ready.set(true);
    } catch (err) {
      this.loadError.set(errorMessage(err, 'Could not load that watch folder'));
    }
  }

  async save(confirmed = false): Promise<void> {
    this.error.set('');
    if (this.mode() === 'overwrite' && !confirmed) {
      this.overwriting.set(true);
      return;
    }
    this.busy.set(true);
    try {
      await this.api.saveFolder(
        { path: this.path(), enabled: this.enabled, outputMode: this.mode(), outputDir: this.dir(), profile: this.profile(), confirmOverwrite: confirmed },
        this.isNew() ? undefined : Number(this.id()),
      );
      await this.router.navigate(['/folders']);
    } catch (err) {
      this.error.set(errorMessage(err, 'Could not save the folder'));
    } finally {
      this.busy.set(false);
    }
  }

  forget(): Promise<boolean> {
    return attempt(() => this.api.forgetFolder(Number(this.id())), 'Could not reset that folder', 'Its files will be checked again');
  }
}
