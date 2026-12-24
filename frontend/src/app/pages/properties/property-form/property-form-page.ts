import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { ActivatedRoute, Router } from '@angular/router';
import { NzMessageService } from 'ng-zorro-antd/message';
import { CurrentUser } from '../../../core/current-user';
import { savedMessage } from '../../../core/saved-message';
import { pageNames } from '../../../core/shared-text';
import { PageBody } from '../../../templates/page-frame/page-body';
import { PageFrame } from '../../../templates/page-frame/page-frame';
import { PropertyForm } from './property-form';

@Component({
  selector: 'app-property-form-page',
  imports: [PageBody, PageFrame, PropertyForm],
  templateUrl: './property-form-page.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PropertyFormPage {
  protected readonly pageNames = pageNames;
  protected readonly forbidden = inject(ActivatedRoute).snapshot.data['forbidden'] === true;
  protected readonly user = inject(CurrentUser);
  private readonly router = inject(Router);
  private readonly message = inject(NzMessageService);

  protected saved() {
    this.message.success(savedMessage);
    void this.router.navigate(['/properties'], { queryParamsHandling: 'preserve' });
  }
}
