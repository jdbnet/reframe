import { Component } from '@angular/core';

/** Two reframing corners around a play mark, in the accent colour. The same drawing as public/favicon.svg. */
@Component({
  selector: 'app-logo',
  host: { class: 'inline-block shrink-0', 'aria-hidden': 'true' },
  template: `
    <svg viewBox="0 0 128 128" class="size-full">
      <rect width="128" height="128" rx="30" class="fill-primary" />
      <g fill="none" stroke-width="11" stroke-linecap="round" stroke-linejoin="round" class="stroke-primary-foreground">
        <path d="M28 58V40q0-12 12-12h18" />
        <path d="M100 70v18q0 12-12 12H70" />
      </g>
      <path d="M52 47.5c0-4 4.3-6.4 7.7-4.4l26 16.4c3.2 2 3.2 6.9 0 8.9l-26 16.5c-3.4 2.1-7.7-.3-7.7-4.4z" class="fill-primary-foreground" />
    </svg>
  `,
})
export class Logo {}
