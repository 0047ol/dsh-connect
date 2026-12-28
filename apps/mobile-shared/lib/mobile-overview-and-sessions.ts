import type { MobileAccessOverview, MobileOwnedDeviceList, MobileSessionList } from '../types/mobile';

export interface MobileOverviewAndSessionsSettlement {
  readonly ownedDevices: PromiseSettledResult<MobileOwnedDeviceList>;
  readonly overview: PromiseSettledResult<MobileAccessOverview>;
  readonly sessions: PromiseSettledResult<MobileSessionList>;
}

/**
 * Publishes each successful request as soon as it resolves. A slow or failed
 * session list must not discard the already available desktop permissions.
 */
export async function settleMobileOverviewAndSessions(
  overviewRequest: Promise<MobileAccessOverview>,
  sessionsRequest: Promise<MobileSessionList>,
  publish: {
    readonly ownedDevices?: (value: MobileOwnedDeviceList) => void;
    readonly overview: (value: MobileAccessOverview) => void;
    readonly sessions: (value: MobileSessionList) => void;
  },
  ownedDevicesRequest: Promise<MobileOwnedDeviceList> = Promise.resolve({ devices: [] }),
): Promise<MobileOverviewAndSessionsSettlement> {
  const [ownedDevices, overview, sessions] = await Promise.allSettled([
    ownedDevicesRequest.then((value) => {
      publish.ownedDevices?.(value);
      return value;
    }),
    overviewRequest.then((value) => {
      publish.overview(value);
      return value;
    }),
    sessionsRequest.then((value) => {
      publish.sessions(value);
      return value;
    }),
  ]);
  return { ownedDevices, overview, sessions };
}
