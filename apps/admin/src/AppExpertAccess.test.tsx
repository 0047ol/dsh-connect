import { render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from './App';
import type { AdminUser, Role } from './api/client';
import { AdminThemeProvider } from './theme/ThemeProvider';

const useAuthMock = vi.hoisted(() => vi.fn());
const overviewRouteMock = vi.hoisted(() => vi.fn(() => <div>管理概览已加载</div>));
const myDevicesRouteMock = vi.hoisted(() => vi.fn(() => <div>个人设备已加载</div>));

vi.mock('./auth/AuthProvider', () => ({ useAuth: useAuthMock }));
vi.mock('./pages/OverviewPage', () => ({ OverviewPage: overviewRouteMock }));
vi.mock('./pages/MyDevicesPage', () => ({ MyDevicesPage: myDevicesRouteMock }));

function renderRetiredRoute(role: Role, initialEntry = '/experts') {
  const user: AdminUser = {
    id: `${role}-1`,
    email: `${role}@example.com`,
    displayName: role,
    role,
    status: 'active',
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
  };
  useAuthMock.mockReturnValue({ user, loading: false, signOut: vi.fn() });
  return render(
    <AdminThemeProvider>
      <MemoryRouter initialEntries={[initialEntry]}>
        <App />
      </MemoryRouter>
    </AdminThemeProvider>,
  );
}

beforeEach(() => {
  useAuthMock.mockReset();
  overviewRouteMock.mockClear();
  myDevicesRouteMock.mockClear();
});

describe('retired expert review route', () => {
  it.each(['owner', 'admin', 'auditor'] as const)('redirects %s away from /experts without navigation', async (role) => {
    renderRetiredRoute(role);

    expect(await screen.findByText('管理概览已加载')).toBeInTheDocument();
    expect(screen.getByText('设备管理')).toBeInTheDocument();
    expect(screen.queryByText('我的设备')).not.toBeInTheDocument();
    expect(screen.queryByText('专家库与审核')).not.toBeInTheDocument();
    expect(overviewRouteMock).toHaveBeenCalled();
  });

  it('routes Member to the personal workbench without admin navigation or a 403', async () => {
    renderRetiredRoute('member');

    expect(await screen.findByText('个人设备已加载')).toBeInTheDocument();
    expect(screen.getByRole('menuitem', { name: /我的设备/ })).toBeInTheDocument();
    expect(screen.getByText('登录设备')).toBeInTheDocument();
    expect(screen.queryByText('概览')).not.toBeInTheDocument();
    expect(screen.queryByText('设备管理')).not.toBeInTheDocument();
    expect(screen.queryByText('当前账号没有全局管理权限')).not.toBeInTheDocument();
    expect(screen.queryByText('专家库与审核')).not.toBeInTheDocument();
    expect(overviewRouteMock).not.toHaveBeenCalled();
    expect(myDevicesRouteMock).toHaveBeenCalled();
  });

  it('redirects Member away from a direct global-device URL', async () => {
    renderRetiredRoute('member', '/devices');

    expect(await screen.findByText('个人设备已加载')).toBeInTheDocument();
    expect(screen.queryByText('当前账号没有全局管理权限')).not.toBeInTheDocument();
    expect(overviewRouteMock).not.toHaveBeenCalled();
  });
});
