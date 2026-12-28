import assert from 'node:assert/strict';
import test from 'node:test';
import type { ApplicationStorage } from '@chatto/client';
import { ServerStore } from './serverStore.ts';
import { parsePoll } from './poll.ts';

function storageFixture() {
  const docs = new Map<string, { key: string; json: string; revision: string }>();
  let generation = 0;
  let fail = false;
  const api = {
    async list() {
      return { documents: [...docs.values()], page: { hasMore: false } };
    },
    async put(key: string, json: string, expected: string) {
      if ((docs.get(key)?.revision ?? '') !== expected) throw new Error('Revision conflict');
      const doc = { key, json, revision: String(++generation) };
      docs.set(key, doc);
      if (fail) throw new Error('Response lost after commit');
      return doc;
    },
    async delete(key: string, expected: string) {
      assert.equal(docs.get(key)?.revision, expected);
      docs.delete(key);
    }
  };
  return {
    api: api as unknown as ApplicationStorage,
    docs,
    loseResponse() {
      fail = true;
    }
  };
}

test('server storage recovers polls, votes, setup and duplicate guards after restart', async () => {
  const { api, docs } = storageFixture();
  const first = await ServerStore.open(api, 'bot');
  const poll = parsePoll('@poll Lunch? | Pizza | Sushi', 'poll')!;
  first.start('room', 'setup', 'request-setup', 'creator');
  first.addOption('setup');
  first.add('room', 'message', 'request-poll', poll, true);
  first.record('message', poll, 'interaction', 'voter', 'vote-0');
  await first.flush();
  first.close();
  const second = await ServerStore.open(api, 'bot');
  assert.equal(second.setup('setup', 'room')?.count, 3);
  const restored = second.read('message', 'room')!;
  assert.equal(restored.poll.votes[0]?.choice, 0);
  assert.equal(restored.dirty, true);
  assert.deepEqual(second.record('message', restored.poll, 'interaction', 'voter', 'change'), []);
  assert.equal(second.hasRequest('request-poll'), true);
  second.remove('message');
  await second.flush();
  assert.equal(docs.has('poll-bot/message'), false);
  second.close();
});

test('an uncertain commit requires restart instead of overwriting later state', async () => {
  const fixture = storageFixture();
  const first = await ServerStore.open(fixture.api, 'bot');
  first.add('room', 'message', 'request', parsePoll('@poll Q? | A | B', 'poll')!, true);
  fixture.loseResponse();
  await assert.rejects(first.flush(), /Response lost/);
  first.setDirty('message', false);
  await assert.rejects(first.flush());
  first.close();
  const restored = await ServerStore.open(fixture.api, 'bot');
  assert.equal(restored.read('message', 'room')?.dirty, true);
  restored.close();
});
