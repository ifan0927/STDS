import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { ApplicationConfig, provideBrowserGlobalErrorListeners } from '@angular/core';
import { provideRouter, withComponentInputBinding } from '@angular/router';
import {
  GoogleOutline,
  HomeOutline,
  LogoutOutline,
  MenuFoldOutline,
  MenuUnfoldOutline,
  PlusOutline,
  TeamOutline,
  UserOutline,
} from '@ant-design/icons-angular/icons';
import { provideNzI18n, zh_TW } from 'ng-zorro-antd/i18n';
import { provideNzIcons } from 'ng-zorro-antd/icon';

import { routes } from './app.routes';
import { unauthorizedInterceptor } from './core/unauthorized-interceptor';
import { roomsWalkthrough } from './pages/properties/property-workbench/rooms.walkthrough';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    // Component input binding hands query parameters to page inputs. Pages
    // read path parameters with pathParam instead; core/path-param.ts says why.
    provideRouter(routes, withComponentInputBinding()),
    // roomsWalkthrough: fixed rooms until the rooms contract is complete.
    provideHttpClient(withInterceptors([unauthorizedInterceptor, roomsWalkthrough])),
    provideNzI18n(zh_TW),
    // Only the icons the screens use, so the others stay out of the bundle.
    provideNzIcons([
      GoogleOutline,
      HomeOutline,
      LogoutOutline,
      MenuFoldOutline,
      MenuUnfoldOutline,
      PlusOutline,
      TeamOutline,
      UserOutline,
    ]),
  ],
};
