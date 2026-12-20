import { Typography } from 'antd';
import { MobileDevicesPanel } from './MobilePage';

const { Title, Text } = Typography;

export function MyMobileDevicesPage() {
  return (
    <div>
      <div style={{ marginBottom: 20 }}>
        <Title level={4} style={{ marginBottom: 2 }}>登录设备</Title>
        <Text type="secondary">查看并吊销当前账号的手机登录凭据，不包含其他用户的设备</Text>
      </div>
      <MobileDevicesPanel personal />
    </div>
  );
}
