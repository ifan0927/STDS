import { Component } from '@angular/core';
import { bootstrapApplication } from '@angular/platform-browser';
import { provideNzI18n, zh_TW } from 'ng-zorro-antd/i18n';
import {
  RentComparisonPanel,
  type RentComparison,
} from '../app/pages/properties/rent-comparison/rent-comparison-panel';
import { Grid } from '../app/templates/grid/grid';
import { GridItem } from '../app/templates/grid/grid-item';
import { PageBody } from '../app/templates/page-frame/page-body';
import { PageFrame } from '../app/templates/page-frame/page-frame';

const normal: RentComparison = {
  periods: [
    {
      startDate: '2026-03-12',
      endDate: '2026-03-31',
      before: null,
      after: 3677,
      note: '補足本期，依原租金',
    },
    {
      startDate: '2026-04-01',
      endDate: '2026-04-30',
      before: 2000,
      after: 5800,
      note: '原手動調整為 $2,000，不保留',
    },
  ],
  totalAmount: 9477,
  paidPeriods: 'unchanged',
};

const long: RentComparison = {
  periods: Array.from({ length: 60 }, (_, index) => ({
    startDate: new Date(Date.UTC(2026, index, 1)).toISOString().slice(0, 10),
    endDate: new Date(Date.UTC(2026, index + 1, 0)).toISOString().slice(0, 10),
    before: 36500,
    after: 38500,
  })),
  totalAmount: 2310000,
  paidPeriods: 2,
};

const state = location.search.slice(1);
const failure = '無法試算租金，請稍後再試。';

@Component({
  selector: 'app-root',
  imports: [Grid, GridItem, PageBody, PageFrame, RentComparisonPanel],
  template: `
    <app-page-frame title="租金試算" width="formWithResult">
      <app-grid *appPageBody>
        <app-grid-item [span]="16" />
        <app-grid-item [span]="8">
          <app-rent-comparison-panel [result]="result" [loading]="loading" [failure]="error" />
        </app-grid-item>
      </app-grid>
    </app-page-frame>
  `,
})
class ComparisonShot {
  readonly result = state === 'normal' ? normal : state === 'long' ? long : undefined;
  readonly loading = state === 'loading';
  readonly error = state === 'error' ? failure : '';
}

void bootstrapApplication(ComparisonShot, { providers: [provideNzI18n(zh_TW)] });
