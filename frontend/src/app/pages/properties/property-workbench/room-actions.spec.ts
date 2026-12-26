import { TestBed } from '@angular/core/testing';
import { provideRouter, Router, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { PlusOutline } from '@ant-design/icons-angular/icons';
import { provideNzIcons } from 'ng-zorro-antd/icon';
import { NzMessageService } from 'ng-zorro-antd/message';
import { firstValueFrom, of } from 'rxjs';
import { LeasingService } from '../../../api/generated/client';
import { routes } from '../../../app.routes';
import { CurrentUser } from '../../../core/current-user';
import { RoomWalkthrough } from '../room-walkthrough';

const property = '0193f111-0000-7000-8000-000000000001';
const id = (number: string) => '0193f111-0000-7000-8000-000000000' + number;
const edit = (number: string) => '/workbench/rooms/' + id(number) + '/edit';
const scope = '?property=' + property;
const at = (number: string) => '/workbench' + scope + '&room=' + id(number);
const reason = '已有租約或抄表紀錄，不能刪除';
const failed = '暫時無法操作房間，請稍後再試。';
const page = (items: unknown[]) => of({ items, page: 1, pageSize: 100, total: items.length });

describe('room walkthrough', () => {
  let harness: RouterTestingHarness;
  let staff: boolean;
  const root = () => harness.routeNativeElement!;
  const field = (selector: string) => root().querySelector<HTMLInputElement>(selector)!;
  const url = () => TestBed.inject(Router).url;
  const stable = () => harness.fixture.whenStable();
  const button = (text: string) =>
    [...root().querySelectorAll('button')].find((item) => item.textContent.trim() === text);

  beforeEach(async () => {
    staff = false;
    TestBed.configureTestingModule({
      providers: [
        provideRouter(
          routes
            .flatMap((route) => route.children ?? [])
            .filter((route) => route.path?.startsWith('workbench')),
          withComponentInputBinding(),
        ),
        provideNzIcons([PlusOutline]),
        {
          provide: CurrentUser,
          useValue: {
            load: () => of({}),
            can: (action: string) => action.startsWith('leasing.room.'),
            profile: () => ({ roles: [staff ? 'leasing_staff' : 'admin'] }),
          },
        },
        {
          provide: LeasingService,
          useValue: {
            listRooms: () => page([]),
            listFacilities: () => page([]),
            listProperties: () =>
              page([
                {
                  id: 'other',
                  displayName: '海景大樓',
                  status: 'managed',
                  allowedActions: ['leasing.room.create'],
                  blockedActions: [],
                },
              ]),
          },
        },
      ],
    });
    harness = await RouterTestingHarness.create();
  });

  async function confirm(verb: string, number: string, consequence: string) {
    button(verb)!.click();
    await stable();
    const dialog = document.querySelector('[role=dialog]')!;
    expect(dialog.textContent).toContain(`確定要${verb} 山景大樓 ${number} 嗎？`);
    expect(dialog.textContent).toContain(consequence);
    const ok = dialog.querySelector<HTMLButtonElement>('button.ant-btn-primary')!;
    expect(ok.textContent.trim()).toBe(verb);
    expect(ok.classList.contains('ant-btn-dangerous')).toBe(verb === '刪除');
    ok.click();
    TestBed.tick();
  }

  function fill(selector: string, value: string) {
    const input = field(selector);
    input.value = value;
    input.dispatchEvent(new Event('input'));
  }

  it('updates both panels under search and shares the selection with edit', async () => {
    await harness.navigateByUrl(at('203'));
    const success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    fill('[type=search]', '203');
    field('[type=search]').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
    await stable();
    expect(root().querySelectorAll('[role=option]')).toHaveLength(1);
    expect(root().textContent).not.toContain('刪除');
    expect(button('恢復')).toBeUndefined();
    expect(button('停用')!.classList).not.toContain('ant-btn-dangerous');
    await confirm('停用', '203', '停用後不能再建立新租約，資料會保留，之後可以恢復。');
    await vi.waitFor(() => expect(success).toHaveBeenCalledWith('已停用 山景大樓 203'));
    await vi.waitFor(() => expect(document.querySelector('[role=dialog]')).toBeNull());
    await stable();
    expect(url()).toBe(at('203'));
    expect(field('[aria-selected=true]').textContent).toContain('已停用');
    expect(field('nz-descriptions').textContent).toContain('已停用');
    expect(button('停用')).toBeUndefined();
    field('a[href*="/edit"]').click();
    await stable();
    expect(field('#number').value).toBe('203');
    field('form a').click();
    await stable();
    expect(button('恢復')!.classList).not.toContain('ant-btn-dangerous');
    await confirm('恢復', '203', '恢復後可以再出租。');
    await vi.waitFor(() => expect(success).toHaveBeenCalledWith('已恢復 山景大樓 203'));
    await stable();
    expect(field('[aria-selected=true]').textContent).not.toContain('已停用');
    expect(field('nz-descriptions').textContent).toContain('可出租');
    expect(url()).toBe(at('203'));
  });

  it('keeps both panels unchanged on failure', async () => {
    await harness.navigateByUrl(at('205'));
    const error = vi.spyOn(TestBed.inject(NzMessageService), 'error');
    await confirm('停用', '205', '停用後不能再建立新租約，資料會保留，之後可以恢復。');
    await vi.waitFor(() => expect(error).toHaveBeenCalledWith(failed));
    expect(field('[aria-selected=true]').textContent.trim()).toBe('205');
    expect(field('nz-descriptions').textContent).toContain('可出租');
    expect(button('恢復')).toBeUndefined();
  });

  it('locks both actions and fields until failure without losing edits', async () => {
    await harness.navigateByUrl(edit('205'));
    const error = vi.spyOn(TestBed.inject(NzMessageService), 'error');
    fill('#number', '306');
    fill('#note', '未儲存');
    await confirm('刪除', '205', '刪除後無法復原。');
    function locked(expected: boolean) {
      for (const name of ['儲存', '刪除']) expect(button(name)!.disabled).toBe(expected);
      for (const selector of [
        '#number',
        '#floor',
        '#note',
        '#areaHundredths',
        '[aria-label="月繳月租金"]',
      ])
        expect(field(selector).disabled).toBe(expected);
    }
    locked(true);
    await vi.waitFor(() => expect(error).toHaveBeenCalledWith(failed));
    await stable();
    locked(false);
    expect(field('#number').value).toBe('306');
    expect(field('#note').value).toBe('未儲存');
    expect(url()).toBe(edit('205'));
  });

  it.each(['', scope])('clears the deleted room and preserves scope %s', async (query) => {
    await harness.navigateByUrl('/workbench' + query + (query ? '&' : '?') + 'room=' + id('203'));
    field('a[href*="/edit"]').click();
    await stable();
    const success = vi.spyOn(TestBed.inject(NzMessageService), 'success');
    await confirm('刪除', '203', '刪除後無法復原。');
    await vi.waitFor(() => expect(url()).toBe('/workbench' + query));
    await stable();
    expect(success).toHaveBeenCalledWith('已刪除 山景大樓 203');
    expect(root().textContent).toContain('請從左側選擇房間');
    expect(field('[role=listbox]').textContent).not.toContain('203');
    expect(field('[role=listbox]').textContent).toContain('204');
  });

  it.each([
    [edit('204'), '刪除', reason],
    [at('203'), '新增房間', '此物業已結束代管，不能新增房間'],
  ])('explains the disabled action on hover and focus at %s', async (path, label, message) => {
    await harness.navigateByUrl(path);
    const control = field(`[aria-disabled=true][aria-label="${label}"]`);
    expect(button(label)!.disabled).toBe(true);
    const tooltip = () => document.querySelector('.ant-tooltip-inner')?.textContent;
    control.dispatchEvent(new MouseEvent('mouseenter'));
    await stable();
    expect(tooltip()).toBe(message);
    control.dispatchEvent(new MouseEvent('mouseleave'));
    await stable();
    expect(tooltip()).toBeUndefined();
    control.focus();
    await stable();
    expect(tooltip()).toBe(message);
  });

  it.each(['203', '204'])('omits deletion and its reason for staff editing %s', async (number) => {
    staff = true;
    await harness.navigateByUrl(edit(number));
    const room = await firstValueFrom(TestBed.inject(RoomWalkthrough).getRoom(id(number)));
    expect(room.allowedActions).not.toContain('leasing.room.delete');
    expect(room.blockedActions).toEqual([]);
    expect(button('儲存')).toBeDefined();
    expect(button('刪除')).toBeUndefined();
    expect(root().textContent).not.toContain(reason);
  });

  it.each(['', '?property=other'])('links to create in an allowed scope %s', async (query) => {
    await harness.navigateByUrl('/workbench' + query);
    expect(field('a[pageActions]').getAttribute('href')).toBe('/workbench/rooms/new' + query);
  });
});
