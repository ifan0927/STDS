import { bootstrapApplication } from '@angular/platform-browser';

import { App } from './app/app';
import { appConfig } from './app/app.config';
import { routes } from './app/app.routes';

import { preview } from './app/pages/properties/property-workbench/walkthrough';

appConfig.providers.push({
  provide: preview,
  useValue:
    location.hostname === 'localhost' || new URLSearchParams(location.search).has('collection'),
});

// Only the offline screenshot harness serves this host.
if (location.hostname === 'stds.test') {
  routes.unshift({
    path: 'panel-form-test',
    loadComponent: () => import('./testing/panel-page').then((m) => m.PanelPage),
  });
}

bootstrapApplication(App, appConfig).catch((err) => console.error(err));
