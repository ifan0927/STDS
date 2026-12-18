import { IdempotencyKey } from './idempotency-key';

describe('IdempotencyKey', () => {
  it('sends the same key again when a submission is retried', () => {
    const key = new IdempotencyKey();
    const first = key.current();
    // The first attempt failed (for example, the network dropped): retry.
    expect(key.current()).toBe(first);
  });

  it('uses a new key for the next submission after a success', () => {
    const key = new IdempotencyKey();
    const first = key.current();
    key.succeeded();
    expect(key.current()).not.toBe(first);
  });

  it('gives each form its own key', () => {
    expect(new IdempotencyKey().current()).not.toBe(new IdempotencyKey().current());
  });

  it('fits the contract: 1 to 200 characters', () => {
    const length = new IdempotencyKey().current().length;
    expect(length).toBeGreaterThanOrEqual(1);
    expect(length).toBeLessThanOrEqual(200);
  });
});
