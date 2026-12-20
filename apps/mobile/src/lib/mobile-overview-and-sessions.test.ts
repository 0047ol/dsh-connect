import assert from 'node:assert/strict';
import test from 'node:test';

import { settleMobileOverviewAndSessions } from '@shared/lib/mobile-overview-and-sessions';
import type { MobileAccessOverview, MobileOwnedDeviceList, MobileSessionList } from '@shared/types/mobile';

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((resolvePromise, rejectPromise) => {
    resolve = resolvePromise;
    reject = rejectPromise;
  });
  return { promise, resolve, reject };
}

test('publishes desktop access before a slow session list settles', async () => {
  const ownedDevicesRequest = deferred<MobileOwnedDeviceList>();
  const overviewRequest = deferred<MobileAccessOverview>();
  const sessionsRequest = deferred<MobileSessionList>();
  const overview = { desktops: [] };
  const published: string[] = [];
  const pending = settleMobileOverviewAndSessions(overviewRequest.promise, sessionsRequest.promise, {
    ownedDevices: () => published.push('ownedDevices'),
    overview: (value) => {
      assert.equal(value, overview);
      published.push('overview');
    },
    sessions: () => published.push('sessions'),
  }, ownedDevicesRequest.promise);

  overviewRequest.resolve(overview);
  await new Promise<void>((resolve) => setImmediate(resolve));
  assert.deepEqual(published, ['overview']);

  ownedDevicesRequest.resolve({ devices: [] });
  sessionsRequest.reject(new Error('session timeout'));
  const result = await pending;
  assert.equal(result.ownedDevices.status, 'fulfilled');
  assert.equal(result.overview.status, 'fulfilled');
  assert.equal(result.sessions.status, 'rejected');
  assert.deepEqual(published, ['overview', 'ownedDevices']);
});

test('keeps a successful session list when desktop access fails', async () => {
  const sessions = { sessions: [], warnings: [] };
  const published: string[] = [];
  const result = await settleMobileOverviewAndSessions(
    Promise.reject(new Error('access failed')),
    Promise.resolve(sessions),
    {
      ownedDevices: () => published.push('ownedDevices'),
      overview: () => published.push('overview'),
      sessions: (value) => {
        assert.equal(value, sessions);
        published.push('sessions');
      },
    },
    Promise.resolve({ devices: [] }),
  );

  assert.equal(result.overview.status, 'rejected');
  assert.equal(result.sessions.status, 'fulfilled');
  assert.deepEqual(published, ['ownedDevices', 'sessions']);
});

test('keeps owned desktops and sessions when access fails independently', async () => {
  const ownedDevices = { devices: [] };
  const sessions = { sessions: [], warnings: [] };
  const published: string[] = [];
  const result = await settleMobileOverviewAndSessions(
    Promise.reject(new Error('old server without access')),
    Promise.resolve(sessions),
    {
      ownedDevices: (value) => {
        assert.equal(value, ownedDevices);
        published.push('ownedDevices');
      },
      overview: () => published.push('overview'),
      sessions: (value) => {
        assert.equal(value, sessions);
        published.push('sessions');
      },
    },
    Promise.resolve(ownedDevices),
  );

  assert.equal(result.ownedDevices.status, 'fulfilled');
  assert.equal(result.overview.status, 'rejected');
  assert.equal(result.sessions.status, 'fulfilled');
  assert.deepEqual(published, ['ownedDevices', 'sessions']);
});
