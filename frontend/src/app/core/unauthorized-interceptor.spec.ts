import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';
import { firstValueFrom } from 'rxjs';

import { unauthorizedInterceptor } from './unauthorized-interceptor';

describe('unauthorizedInterceptor', () => {
  let http: HttpTestingController;
  let navigate: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([]),
        provideHttpClient(withInterceptors([unauthorizedInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpTestingController);
    navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
  });

  afterEach(() => http.verify());

  // Sends a request, answers it with `status`, and returns the error the caller sees.
  async function failWith(status: number): Promise<unknown> {
    const response = firstValueFrom(TestBed.inject(HttpClient).get('/api/v1/users'));
    http.expectOne('/api/v1/users').flush(null, { status, statusText: 'Error' });
    return response.catch((error: unknown) => error);
  }

  it('sends the browser to /login on 401 and still reports the error', async () => {
    const error = await failWith(401);
    expect(navigate).toHaveBeenCalledWith('/login');
    expect(error).toMatchObject({ status: 401 });
  });

  it('leaves other errors to the screen', async () => {
    const error = await failWith(403);
    expect(navigate).not.toHaveBeenCalled();
    expect(error).toMatchObject({ status: 403 });
  });
});
