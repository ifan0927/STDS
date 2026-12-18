/**
 * The Idempotency-Key of one create form (ADR 0010). Create one per form:
 * `private readonly idempotencyKey = new IdempotencyKey();`
 *
 * Every attempt sends `current()` until one succeeds. After a network
 * failure the person cannot tell whether the request went through; sending
 * the same key again lets the backend return the first result instead of
 * creating a second record. The backend keeps only successful results, so
 * reusing the key after an error it reported is safe too.
 *
 * Call `succeeded()` after success: the next submission is a new request
 * and gets a new key.
 */
export class IdempotencyKey {
  private key: string | null = null;

  /** The key to send with this submission. */
  current(): string {
    this.key ??= crypto.randomUUID();
    return this.key;
  }

  /** Forget the key once the backend has accepted the submission. */
  succeeded(): void {
    this.key = null;
  }
}
