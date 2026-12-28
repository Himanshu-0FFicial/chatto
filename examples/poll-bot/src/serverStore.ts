import { Code, isConnectCode } from '@chatto/client/api/connect';
import type { ApplicationStorage } from '@chatto/client';
import { Store, type PollSnapshot } from './store.ts';

/** Keep SQLite only in memory. One conditional server document commits each
 * poll, its setup and its duplicate guard together before a view is published.
 * Only one process may run a bot. A failed or uncertain write stops subsequent
 * flushes until restart; it never overwrites a concurrent process's state.
 */
export class ServerStore extends Store {
  private readonly saved = new Map<string, { revision: string; json: string }>();
  private failed = false;
  private pending: Promise<void> = Promise.resolve();

  private constructor(
    private readonly storage: ApplicationStorage,
    identity: string
  ) {
    super(':memory:', identity);
  }

  static async open(storage: ApplicationStorage, identity: string) {
    const store = new ServerStore(storage, identity);
    try {
      for (let offset = 0; ;) {
        const page = await storage.list('poll-bot/', { limit: 100, offset });
        for (const doc of page.documents) {
          const snapshot = JSON.parse(doc.json) as PollSnapshot;
          if (doc.key !== 'poll-bot/' + snapshot.message) throw new Error('Invalid poll document');
          store.restore(snapshot);
          store.saved.set(snapshot.message, { revision: doc.revision, json: doc.json });
        }
        if (!page.page?.hasMore) break;
        offset += page.documents.length;
        if (!page.documents.length) throw new Error('Invalid poll storage page');
      }
      return store;
    } catch (error) {
      store.close();
      throw error;
    }
  }

  override flush() {
    this.pending = this.pending.then(() => this.flushNow());
    return this.pending;
  }

  private async flushNow() {
    if (this.failed) throw new Error('Restart Poll Bot to reconcile its storage');
    try {
      const current = this.snapshots();
      for (const snapshot of current.values()) {
        const json = JSON.stringify(snapshot);
        const previous = this.saved.get(snapshot.message);
        if (previous?.json === json) continue;
        const doc = await this.storage.put(
          'poll-bot/' + snapshot.message,
          json,
          previous?.revision ?? ''
        );
        this.saved.set(snapshot.message, { revision: doc.revision, json });
      }
      for (const [message, previous] of this.saved) {
        if (current.has(message)) continue;
        await this.storage.delete('poll-bot/' + message, previous.revision);
        this.saved.delete(message);
      }
    } catch (error) {
      // A timeout can hide a commit. Even NOT_FOUND on a conditional delete
      // must not start a replace-all retry with a newer revision.
      this.failed = true;
      if (isConnectCode(error, Code.Aborted))
        throw new Error('Another Poll Bot changed this state');
      throw error;
    }
  }
}
