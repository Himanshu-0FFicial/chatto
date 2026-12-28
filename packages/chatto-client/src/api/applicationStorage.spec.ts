// @vitest-environment node
import { expect, it } from 'vitest';
import { Code, ConnectError } from '@connectrpc/connect';
import { ApplicationStorageService } from '@chatto/api-types/api/v1/application_storage_connect';
import { createChattoClient } from './connect.js';
import { fakeServer } from '../testing/fakeServer.js';
import { ApplicationStorage } from './applicationStorage.js';

it('uses the authenticated account and preserves conditional revisions and pagination', async () => {
  const calls: string[] = [];
  const config = fakeServer((router) =>
    router.service(ApplicationStorageService, {
      getDocument(req) {
        expect(req.ownerUserId).toBe('bot');
        calls.push('get');
        return { document: { key: req.key, json: '{}', revision: 'one', applicationId: 'bot' } };
      },
      putDocument(req) {
        expect(req.ownerUserId).toBe('bot');
        expect(req.expectedRevision).toBe('one');
        calls.push('put');
        return {
          document: { key: req.key, json: req.json, revision: 'two', applicationId: 'bot' }
        };
      },
      deleteDocument(req) {
        expect(req.expectedRevision).toBe('two');
        calls.push('delete');
        return {};
      },
      listDocuments(req) {
        expect(req.prefix).toBe('poll/');
        expect(req.page?.offset).toBe(20);
        expect(req.page?.limit).toBe(10);
        calls.push('list');
        return { documents: [], page: { totalCount: 25n, hasMore: false } };
      },
      getUsage() {
        calls.push('usage');
        return { usage: { documentCount: 2n } };
      }
    })
  );
  const storage = new ApplicationStorage(
    createChattoClient(ApplicationStorageService, config),
    async () => 'bot'
  );
  expect((await storage.get('poll/a')).revision).toBe('one');
  expect((await storage.put('poll/a', 'null', 'one')).revision).toBe('two');
  await storage.delete('poll/a', 'two');
  expect((await storage.list('poll/', { limit: 10, offset: 20 })).page?.totalCount).toBe(25n);
  expect((await storage.usage()).documentCount).toBe(2n);
  expect(calls).toEqual(['get', 'put', 'delete', 'list', 'usage']);
});

it('does not retry conflicting or uncertain writes', async () => {
  let calls = 0;
  const config = fakeServer((router) =>
    router.service(ApplicationStorageService, {
      putDocument() {
        calls++;
        throw new ConnectError('conflict', Code.Aborted);
      }
    })
  );
  const storage = new ApplicationStorage(
    createChattoClient(ApplicationStorageService, config),
    async () => 'bot'
  );
  await expect(storage.put('poll/a', '{}', 'stale')).rejects.toMatchObject({ code: Code.Aborted });
  expect(calls).toBe(1);
});
