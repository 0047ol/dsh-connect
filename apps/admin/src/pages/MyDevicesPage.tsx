import { useCallback, useState } from 'react';
import { Typography } from 'antd';
import { meApi } from '../api/client';
import { DesktopDevicesPanel } from '../components/DesktopDevicesPanel';
import { DesktopPairingWizard } from './PairingPage';

const { Title, Text } = Typography;

export function MyDevicesPage() {
  const [wizardOpen, setWizardOpen] = useState(false);
  const [refreshKey, setRefreshKey] = useState(0);
  const handlePaired = useCallback(() => setRefreshKey((value) => value + 1), []);

  return (
    <div>
      <div style={{ marginBottom: 20 }}>
        <Title level={4} style={{ marginBottom: 2 }}>我的设备</Title>
        <Text type="secondary">管理当前账号接入的 DSH 桌面，以及各空间在你所有手机上的可见性</Text>
      </div>
      <DesktopDevicesPanel personal refreshKey={refreshKey} onAddDesktop={() => setWizardOpen(true)} />
      <DesktopPairingWizard
        api={meApi}
        personal
        open={wizardOpen}
        onClose={() => setWizardOpen(false)}
        onPaired={handlePaired}
      />
    </div>
  );
}
