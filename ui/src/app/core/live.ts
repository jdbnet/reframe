import { DestroyRef, Injectable, inject, signal } from '@angular/core';

type Handler = (data: any) => void;

/** One server-sent event stream shared by the whole app, open while anything is listening. */
@Injectable({ providedIn: 'root' })
export class Live {
  private source: EventSource | null = null;
  private readonly handlers = new Map<string, Set<Handler>>();
  readonly connected = signal(true);

  /** Listens until the calling component is destroyed. `open` fires on every (re)connection. */
  on(event: 'job' | 'progress' | 'queue' | 'log' | 'open', handler: Handler, destroy: DestroyRef): void {
    this.open();
    let set = this.handlers.get(event);
    if (!set) {
      set = new Set();
      this.handlers.set(event, set);
      if (event !== 'open') this.listen(event);
    }
    set.add(handler);
    destroy.onDestroy(() => {
      set.delete(handler);
      if ([...this.handlers.values()].every((s) => !s.size)) this.close();
    });
  }

  private open(): void {
    if (this.source) return;
    this.source = new EventSource('/api/v1/events');
    this.source.onopen = () => {
      this.connected.set(true);
      this.emit('open', null);
    };
    this.source.onerror = () => this.connected.set(false);
    for (const event of this.handlers.keys()) if (event !== 'open') this.listen(event);
  }

  private listen(event: string): void {
    this.source?.addEventListener(event, (e) => this.emit(event, JSON.parse((e as MessageEvent).data)));
  }

  private emit(event: string, data: unknown): void {
    for (const handler of this.handlers.get(event) ?? []) handler(data);
  }

  private close(): void {
    this.source?.close();
    this.source = null;
    this.handlers.clear();
  }
}
