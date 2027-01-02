import { NzTypographyModule } from 'ng-zorro-antd/typography';
import { DownOutline } from '@ant-design/icons-angular/icons';
import { NzIconModule, provideNzIconsPatch } from 'ng-zorro-antd/icon';
import { NzDropdownModule } from 'ng-zorro-antd/dropdown';
import { NzDividerModule } from 'ng-zorro-antd/divider';
import { DialogForm } from '../../../templates/dialog-form/dialog-form';
import { VoidLeaseDialog } from './void-lease-dialog';
import type { LeaseDetails } from '../../../api/generated/client/model';
import type { NextDue } from './next-due';
import {
  afterNextRender,
  DestroyRef,
  ElementRef,
  Injector,
  ChangeDetectionStrategy,
  Component,
  TemplateRef,
  ViewChild,
  viewChild,
  computed,
  inject,
  linkedSignal,
  output,
  input,
} from '@angular/core';
import { Params, RouterLink } from '@angular/router';
import { NzButtonModule } from 'ng-zorro-antd/button';
import type { RoomListItem, WorkbenchRow } from '../../../api/generated/client/model';
import { UrlValue } from '../../../core/list-query';
import { PanelActions } from '../../../templates/panel/panel-actions';
import { common, pageNames } from '../../../core/shared-text';
import { toObservable, toSignal } from '@angular/core/rxjs-interop';
import { EMPTY, Subject, catchError, finalize, of, startWith, switchMap } from 'rxjs';
import { LeasingService } from '../../../api/generated/client';
import { formatDate, formatDateTime } from '../../../core/format';
import { CollectionPanel } from './collection-panel';
import { ViewState, errorState } from '../../../core/view-state';
import { NzTabsModule } from 'ng-zorro-antd/tabs';
import { NzFlexModule } from 'ng-zorro-antd/flex';
import { ReceiptHistory } from './receipt-history';
import { LeaseData } from './lease-data';
import { ActionButton } from '../../../templates/action-button/action-button';
import { Panel } from '../../../templates/panel/panel';
import { ViewStateDisplay } from '../../../templates/view-state/view-state';
import { roomTitle } from './workbench-items';
import { roomAction, type RefreshUpdate } from './room-actions';
import { RoomData } from './room-data';
import { roomDetails } from './room-details';

const noRoom: ViewState = { kind: 'empty', title: '請從左側選擇房間' };
const roomNotFound: ViewState = { kind: 'notFound', title: '找不到此房間' };

const voidAction = 'leasing.lease.void';
function voidTitle(lease: LeaseDetails) {
  return `作廢租約：${lease.room.number} ${lease.tenant.name}` as const;
}

@Component({
  selector: 'app-room-panel',
  providers: [DialogForm, provideNzIconsPatch([DownOutline])],
  imports: [
    NzDropdownModule,
    NzDividerModule,
    NzTypographyModule,
    NzIconModule,
    RouterLink,
    NzButtonModule,
    ActionButton,
    Panel,
    PanelActions,
    NzTabsModule,
    NzFlexModule,
    LeaseData,
    ReceiptHistory,
    CollectionPanel,
    ViewStateDisplay,
    RoomData,
  ],
  templateUrl: './room-panel.html',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoomPanel {
  // Render directly in the grid item so the panel stretches to the full row height.
  @ViewChild('panel', { static: true }) readonly template!: TemplateRef<void>;
  private readonly collection = viewChild(CollectionPanel);
  readonly canSwitch = () => this.collection()?.switchGuard?.canSwitch() ?? true;
  readonly trySwitch = () => this.collection()?.switchGuard?.trySwitch() ?? true;
  readonly canLeave = () => this.collection()?.switchGuard?.canLeave() ?? true;

  protected readonly pageNames = pageNames;
  readonly leaseQuery = input.required<Params | null>();
  readonly roomId = input.required<UrlValue>();
  readonly selected = input.required<WorkbenchRow | null>();
  readonly listLoading = input.required<boolean>();
  readonly listFailed = input.required<boolean>();
  readonly changed = output<RoomListItem>();
  readonly filter = input.required<string>();
  readonly nextDue = input<NextDue>();
  readonly collected = output<void>();
  readonly refreshCollection = input.required<() => Promise<boolean>>();
  protected readonly refreshCharges = (changedLeaseId?: string) => {
    if (changedLeaseId) this.collection()?.clearPayment(changedLeaseId);
    return this.refreshCollection()();
  };
  private readonly api = inject(LeasingService);
  private readonly leaseId = computed(() => this.selected()?.lease?.id);
  private readonly reload = new Subject<(update: RefreshUpdate) => void>();
  // Consume the replacement lease once, when the room selection follows a void.
  replacement?: LeaseDetails;
  private readonly detail = toSignal(
    toObservable(this.leaseId).pipe(
      switchMap((id) => {
        if (!id) return of(null);
        const replacement = this.replacement;
        this.replacement = undefined;
        let hasLease = false;
        return this.reload.pipe(
          startWith(null),
          switchMap((done) => {
            let update: RefreshUpdate = null;
            const source =
              !done && replacement?.id === id ? of(replacement) : this.api.getLease(id);
            const request = source.pipe(
              switchMap((lease) => {
                // Stage background results until all lists have succeeded.
                if (done && hasLease) {
                  update = { apply: () => this.lease.set(lease) };
                  return EMPTY;
                }
                hasLease = true;
                update = {};
                return of({ lease, state: { kind: 'ready' } as ViewState });
              }),
              catchError((error) =>
                hasLease ? EMPTY : of({ lease: null, state: errorState(error) }),
              ),
            );
            if (!done) return request.pipe(startWith(null));
            // Cancellation also settles the caller.
            return request.pipe(finalize(() => done(update)));
          }),
        );
      }),
    ),
  );

  /** A failed or superseded lease read returns no update. */
  refreshLease(): Promise<RefreshUpdate> {
    if (!this.leaseId()) return Promise.resolve({});
    if (!this.reload.observed) return Promise.resolve(null);
    return new Promise((done) => this.reload.next(done));
  }

  protected readonly lease = linkedSignal(() => this.detail()?.lease ?? null);
  protected readonly leaseState = computed<ViewState>(
    () => this.detail()?.state ?? { kind: 'loading' },
  );
  readonly refreshVoid =
    input.required<
      (lease: LeaseDetails, result: 'saved' | 'cancelled' | 'rejected') => Promise<void>
    >();
  private readonly dialogs = inject(DialogForm);
  protected readonly dateTime = formatDateTime;
  protected readonly renewReason = computed(
    () =>
      this.lease()?.blockedActions.find((item) => item.action === 'leasing.lease.renew')?.reason,
  );
  protected readonly canVoid = computed(() => this.lease()?.allowedActions.includes(voidAction));
  protected readonly reason = computed(
    () => this.lease()?.blockedActions.find((item) => item.action === voidAction)?.reason,
  );
  protected menuVisible = false;

  protected focusMenu(menu: HTMLElement) {
    this.menuVisible = true;
    queueMicrotask(() => menu.querySelector<HTMLElement>('a, button')?.focus());
  }

  private readonly destroy = inject(DestroyRef);
  private readonly injector = inject(Injector);
  private readonly leaseAction = viewChild('leaseAction', { read: ElementRef<HTMLElement> });

  protected openVoid() {
    const lease = this.lease();
    if (!lease || !this.canVoid() || this.reason() || !this.canSwitch()) return;
    const refresh = this.refreshVoid();
    const restoreFocus = () => {
      if (!this.destroy.destroyed && this.selected()?.room.id === lease.room.id)
        this.leaseAction()?.nativeElement.focus();
    };
    const reload = async (result: 'saved' | 'cancelled' | 'rejected') => {
      await refresh(lease, result);
      if (!this.destroy.destroyed && result !== 'rejected') {
        afterNextRender(
          () => {
            if (document.activeElement === document.body) restoreFocus();
          },
          { injector: this.injector },
        );
      }
    };
    this.menuVisible = false;
    this.dialogs.open({
      title: voidTitle(lease),
      content: VoidLeaseDialog,
      data: {
        leaseId: lease.id,
        hasOthers: lease.otherLeases.length > 0,
        refresh: reload,
        restoreFocus,
      },
      saved: () => reload('saved'),
    });
  }

  protected readonly date = formatDate;
  readonly tab = input<UrlValue>();
  readonly tabChange = output<string | null>();
  readonly leaseChange = output<string>();
  private readonly tabs = ['lease', 'receipts', 'room'];
  protected readonly defaultIndex = computed(() => (this.selected()?.lease ? 0 : 2));
  protected readonly index = computed(() => {
    const index = this.tabs.findIndex((tab) => tab === this.tab());
    return index < 0 ? this.defaultIndex() : index;
  });

  protected switchTab(index: number) {
    if (index !== this.index())
      this.tabChange.emit(index === this.defaultIndex() ? null : this.tabs[index]);
  }

  protected readonly common = common;
  protected readonly roomTitle = roomTitle;
  readonly details = roomDetails(() => this.selected()?.room.id);

  readonly leased = output<void>();
  protected readonly change = roomAction(
    this.details,
    (room) => this.changed.emit(room),
    () => this.leased.emit(),
  );
  protected readonly right = computed<ViewState>(() => {
    if (this.roomId() === undefined) return noRoom;
    if (this.selected()) return { kind: 'ready' };
    if (this.listLoading()) return { kind: 'loading' };
    if (this.listFailed()) return noRoom;
    return roomNotFound;
  });
}
