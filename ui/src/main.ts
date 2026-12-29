import { bootstrapApplication } from '@angular/platform-browser';
import { App } from './app/app';
import { appConfig } from './app/app.config';
import { applyAccent, storedAccent } from './app/core/accent';

// The last known accent, so it is right before the server answers.
applyAccent(storedAccent());

bootstrapApplication(App, appConfig).catch((err) => console.error(err));
