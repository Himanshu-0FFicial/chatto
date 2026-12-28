import type { Client } from '@connectrpc/connect';
import { ApplicationStorageService } from '@chatto/api-types/api/v1/application_storage_connect';
import type { ApplicationDocument } from '@chatto/api-types/api/v1/application_storage_pb';
import type { RequestOptions } from '../messaging/types.js';

/** Conditional JSON document storage for the authenticated bot's account.
 * Writes are never automatically retried. After an uncertain outcome, read and
 * reconcile. A conflict requires an application decision, not a blind retry.
 */
export class ApplicationStorage {
  constructor(
    private readonly client: Client<typeof ApplicationStorageService>,
    private readonly owner: (options: RequestOptions) => Promise<string>
  ) {}

  async get(key: string, options: RequestOptions = {}): Promise<ApplicationDocument> {
    const ownerUserId = await this.owner(options);
    const result = await this.client.getDocument(
      { ownerUserId, key },
      { signal: options.signal, timeoutMs: 10_000 }
    );
    if (!result.document) throw new Error('Missing application document response');
    return result.document;
  }

  /** An empty expectedRevision creates only; otherwise replace that revision. */
  async put(
    key: string,
    json: string,
    expectedRevision: string,
    options: RequestOptions = {}
  ): Promise<ApplicationDocument> {
    const ownerUserId = await this.owner(options);
    const result = await this.client.putDocument(
      { ownerUserId, key, json, expectedRevision },
      { signal: options.signal, timeoutMs: 10_000 }
    );
    if (!result.document) throw new Error('Missing application document response');
    return result.document;
  }

  async delete(key: string, expectedRevision: string, options: RequestOptions = {}): Promise<void> {
    const ownerUserId = await this.owner(options);
    await this.client.deleteDocument(
      { ownerUserId, key, expectedRevision },
      { signal: options.signal, timeoutMs: 10_000 }
    );
  }

  /** Live offset pages in key order; concurrent changes can move rows. */
  async list(prefix = '', options: RequestOptions & { limit?: number; offset?: number } = {}) {
    const ownerUserId = await this.owner(options);
    return this.client.listDocuments(
      { ownerUserId, prefix, page: { limit: options.limit ?? 20, offset: options.offset ?? 0 } },
      { signal: options.signal, timeoutMs: 10_000 }
    );
  }

  async usage(options: RequestOptions = {}) {
    const ownerUserId = await this.owner(options);
    const result = await this.client.getUsage(
      { ownerUserId },
      { signal: options.signal, timeoutMs: 10_000 }
    );
    if (!result.usage) throw new Error('Missing application storage usage response');
    return result.usage;
  }
}
