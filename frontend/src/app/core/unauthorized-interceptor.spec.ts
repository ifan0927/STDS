import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { DOCUMENT } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { firstValueFrom } from 'rxjs';

import { unauthorizedInterceptor } from './unauthorized-interceptor';

describe('unauthorizedInterceptor', () => {
  let http: HttpTestingController;
  // Stands in for the browser's location: a real assign() would leave the test page.
  let assign: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    assign = vi.fn();
    TestBed.configureTestingModule({
      providers: [
        { provide: DOCUMENT, useValue: { location: { assign } } },
        provideHttpClient(withInterceptors([unauthorizedInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => http.verify());

  // Sends a request, answers it with `status`, and returns the error the caller sees.
  async function failWith(status: number): Promise<unknown> {
    const response = firstValueFrom(TestBed.inject(HttpClient).get('/api/v1/users'));
    http.expectOne('/api/v1/users').flush(null, { status, statusText: 'Error' });
    return response.catch((error: unknown) => error);
  }

  it('loads /login as a full page on 401 and still reports the error', async () => {
    const error = await failWith(401);
    expect(assign).toHaveBeenCalledWith('/login');
    expect(error).toMatchObject({ status: 401 });
  });

  it('leaves other errors to the screen', async () => {
    const error = await failWith(403);
    expect(assign).not.toHaveBeenCalled();
    expect(error).toMatchObject({ status: 403 });
  });
});
