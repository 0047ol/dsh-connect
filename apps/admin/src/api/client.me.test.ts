import { beforeEach, expect, it, vi } from 'vitest';
import { meApi } from './client';

const fetchMock = vi.hoisted(() => vi.fn());
vi.stubGlobal('fetch', fetchMock);

function response(payload: unknown): Response {
  return {
    ok: true,
    status: 200,
    text: async () => JSON.stringify(payload),
  } as Response;
}

function url(path: string): string {
  return new URL(path, window.location.origin).toString();
}

beforeEach(() => {
  fetchMock.mockReset();
  fetchMock.mockResolvedValue(response({ devices: [], codes: [] }));
});

it('keeps every personal operation on the me API with the agreed methods and bodies', async () => {
  await meApi.devices();
  await meApi.createPairingCode();
  await meApi.pairingCodes();
  await meApi.renameDevice('desktop/1', 'My Desktop');
  await meApi.revokeDevice('desktop/1');
  await meApi.updateWorkspaceMobileVisibility('desktop/1', 'workspace/1', false);
  await meApi.mobileDevices();
  await meApi.revokeMobileDevice('mobile/1');

  expect(fetchMock).toHaveBeenNthCalledWith(1, url('/v1/me/desktop-devices'), expect.objectContaining({ method: 'GET' }));
  expect(fetchMock).toHaveBeenNthCalledWith(2, url('/v1/me/pairing-codes'), expect.objectContaining({ method: 'POST' }));
  expect(fetchMock).toHaveBeenNthCalledWith(3, url('/v1/me/pairing-codes'), expect.objectContaining({ method: 'GET' }));
  expect(fetchMock).toHaveBeenNthCalledWith(
    4,
    url('/v1/me/desktop-devices/desktop%2F1'),
    expect.objectContaining({ method: 'PATCH', body: JSON.stringify({ deviceName: 'My Desktop' }) }),
  );
  expect(fetchMock).toHaveBeenNthCalledWith(
    5,
    url('/v1/me/desktop-devices/desktop%2F1/revoke'),
    expect.objectContaining({ method: 'POST' }),
  );
  expect(fetchMock).toHaveBeenNthCalledWith(
    6,
    url('/v1/me/desktop-devices/desktop%2F1/workspaces/workspace%2F1/mobile-visibility'),
    expect.objectContaining({ method: 'PUT', body: JSON.stringify({ visible: false }) }),
  );
  expect(fetchMock).toHaveBeenNthCalledWith(7, url('/v1/me/mobile-devices'), expect.objectContaining({ method: 'GET' }));
  expect(fetchMock).toHaveBeenNthCalledWith(
    8,
    url('/v1/me/mobile-devices/mobile%2F1/revoke'),
    expect.objectContaining({ method: 'POST' }),
  );
});
