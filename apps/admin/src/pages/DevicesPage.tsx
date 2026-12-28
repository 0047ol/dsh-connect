import { useCallback, useState } from 'react';
import { Tabs, Typography } from 'antd';
import { useSearchParams } from 'react-router-dom';
import { DesktopDevicesPanel } from '../components/DesktopDevicesPanel';
import { MobileDevicesPanel } from './MobilePage';
import { DesktopPairingWizard } from './PairingPage';

const { Title, Text } = Typography;

export function DevicesPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const [wizardOpen, setWizardOpen] = useState(false);
  const [refreshKey, setRefreshKey] = useState(0);
  const activeTab = searchParams.get('tab') === 'mobile' ? 'mobile' : 'desktop';
  const handlePaired = useCallback(() => setRefreshKey((value) => value + 1), []);

  return (
    <div>
      <div style={{ marginBottom: 20 }}>
        <Title level={4} style={{ marginBottom: 2 }}>设备管理</Title>
        <Text type="secondary">管理桌面 Connector 配对与手机登录设备；访问权限由用户策略与桌面开放范围共同决定</Text>
      </div>
      <Tabs
        activeKey={activeTab}
        onChange={(key) => setSearchParams(key === 'mobile' ? { tab: 'mobile' } : {}, { replace: true })}
        items={[
          { key: 'desktop', label: '桌面 Connector' },
          { key: 'mobile', label: '手机设备' },
        ]}
      />
      {activeTab === 'mobile' ? (
        <MobileDevicesPanel />
      ) : (
        <DesktopDevicesPanel refreshKey={refreshKey} onAddDesktop={() => setWizardOpen(true)} />
      )}
      <DesktopPairingWizard open={wizardOpen} onClose={() => setWizardOpen(false)} onPaired={handlePaired} />
    </div>
  );
}
