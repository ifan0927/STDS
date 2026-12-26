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

import { WalkthroughRooms } from './pages/properties/walkthrough-rooms';
import { routes } from './app.routes';
import { unauthorizedInterceptor } from './core/unauthorized-interceptor';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    // Existing workbench shots exercise the generated client's loading and error states.
    ...('useRoomApiFixtures' in globalThis ? [] : [WalkthroughRooms]),
    // Component input binding hands query parameters to page inputs. Pages
    // read path parameters with pathParam instead; core/path-param.ts says why.
    provideRouter(routes, withComponentInputBinding()),
    provideHttpClient(withInterceptors([unauthorizedInterceptor])),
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
