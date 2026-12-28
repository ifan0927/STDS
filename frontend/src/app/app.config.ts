import { walkthroughProvider } from './pages/properties/property-workbench/walkthrough-data';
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
import { zhTW } from 'date-fns/locale/zh-TW';
import { provideNzDateFnsAdapter } from 'ng-zorro-antd/core/time';
import { provideNzI18n, zh_TW } from 'ng-zorro-antd/i18n';
import { provideNzIcons } from 'ng-zorro-antd/icon';

import { routes } from './app.routes';
import { expectedUserInterceptor } from './core/expected-user-interceptor';
import { unauthorizedInterceptor } from './core/unauthorized-interceptor';

export const appConfig: ApplicationConfig = {
  providers: [
    walkthroughProvider,
    provideBrowserGlobalErrorListeners(),
    // Component input binding hands query parameters to page inputs. Pages
    // read path parameters with pathParam instead; core/path-param.ts says why.
    provideRouter(routes, withComponentInputBinding()),
    provideHttpClient(withInterceptors([expectedUserInterceptor, unauthorizedInterceptor])),
    provideNzI18n(zh_TW),
    provideNzDateFnsAdapter({ locale: zhTW }),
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
