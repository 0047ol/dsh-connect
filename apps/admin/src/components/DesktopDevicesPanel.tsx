import { useCallback, useEffect, useRef, useState } from 'react';
import {
  App as AntApp,
  Button,
  Card,
  Descriptions,
  Empty,
  Input,
  Modal,
  Popconfirm,
  Space,
  Switch,
  Table,
  Tag,
  Tooltip,
  Typography,
} from 'antd';
import { DeleteOutlined, EditOutlined, KeyOutlined, PlusOutlined, ReloadOutlined, StopOutlined } from '@ant-design/icons';
import type { ColumnsType } from 'antd/es/table';
import { adminApi, ApiError, meApi } from '../api/client';
import type { Device, Workspace } from '../api/client';
import { useAuth } from '../auth/AuthProvider';
import { deviceStatusMeta, formatDateTime, formatRelative } from '../utils/format';
import { PairingHistoryPanel } from '../pages/PairingPage';

const { Text } = Typography;

interface DesktopDevicesPanelProps {
  refreshKey: number;
  onAddDesktop: () => void;
  personal?: boolean;
}

function visibilityKey(deviceId: string, workspaceId: string): string {
  return `${deviceId}:${workspaceId}`;
}

interface WorkspaceSettingsProps {
  device: Device;
  savingKeys: ReadonlySet<string>;
  onToggle: (device: Device, workspace: Workspace, visible: boolean) => void;
}

function WorkspaceSettings({ device, savingKeys, onToggle }: WorkspaceSettingsProps) {
  const workspaces = device.workspaces ?? [];
  return (
    <div>
      <Text type="secondary" style={{ display: 'block', marginBottom: 12 }}>
        “在手机端显示”仅对当前账号的所有手机生效，不影响桌面端或其他用户；隐藏的空间仍可在 Web 中查看。
      </Text>
      {workspaces.length === 0 ? (
        <Text type="secondary">暂无已授权空间</Text>
      ) : (
        <Space orientation="vertical" size={12} style={{ width: '100%' }}>
          {workspaces.map((workspace) => {
            const key = visibilityKey(device.deviceId, workspace.id);
            const saving = savingKeys.has(key);
            return (
              <div key={workspace.id} style={{ display: 'flex', alignItems: 'center', gap: 16 }}>
                <div style={{ minWidth: 0, flex: 1 }}>
                  <Text strong>{workspace.name}</Text>
                  <div>
                    <Text type="secondary" style={{ fontSize: 12 }}>{workspace.path}</Text>
                  </div>
                </div>
                <Space size={8}>
                  <Text type="secondary">在手机端显示</Text>
                  <Switch
                    aria-label={`${workspace.name}：在手机端显示`}
                    checked={workspace.mobileVisible ?? true}
                    disabled={saving}
                    loading={saving}
                    onChange={(visible) => onToggle(device, workspace, visible)}
                  />
                </Space>
              </div>
            );
          })}
        </Space>
      )}
    </div>
  );
}

export function DesktopDevicesPanel({ refreshKey, onAddDesktop, personal = false }: DesktopDevicesPanelProps) {
  const { message } = AntApp.useApp();
  const { user } = useAuth();
  const [devices, setDevices] = useState<Device[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [renaming, setRenaming] = useState<Device | null>(null);
  const [renameValue, setRenameValue] = useState('');
  const [detailId, setDetailId] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [savingVisibility, setSavingVisibility] = useState<ReadonlySet<string>>(new Set());
  const visibilityInFlight = useRef(new Set<string>());

  const api = personal ? meApi : adminApi;
  const canManage = personal || user?.role === 'owner' || user?.role === 'admin';
  const canManageDevice = (device: Device) => !personal || (device.ownership
    ? device.ownership === 'owned'
    : device.ownerUserId === user?.id);
  const detail = detailId ? devices.find((device) => device.deviceId === detailId) ?? null : null;

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      setDevices(await api.devices());
    } catch (cause) {
      setError(cause instanceof ApiError ? cause.message : '加载设备失败');
    } finally {
      setLoading(false);
    }
  }, [api]);

  useEffect(() => {
    void load();
  }, [load, refreshKey]);

  const revoke = async (target: Device) => {
    try {
      await api.revokeDevice(target.deviceId);
      message.success(personal ? '设备已解除接入，Connector 凭据已失效' : '设备已吊销，Connector 凭据已失效');
      await load();
    } catch (cause) {
      message.error(cause instanceof ApiError ? cause.message : personal ? '解除接入失败' : '吊销失败');
    }
  };

  const remove = async (target: Device) => {
    if (personal) return;
    try {
      await adminApi.deleteDevice(target.deviceId);
      message.success('设备已删除');
      await load();
    } catch (cause) {
      message.error(cause instanceof ApiError ? cause.message : '删除失败');
    }
  };

  const submitRename = async () => {
    if (!renaming || !renameValue.trim()) return;
    setSubmitting(true);
    try {
      await api.renameDevice(renaming.deviceId, renameValue.trim());
      message.success('设备名称已更新');
      setRenaming(null);
      await load();
    } catch (cause) {
      message.error(cause instanceof ApiError ? cause.message : '重命名失败');
    } finally {
      setSubmitting(false);
    }
  };

  const setWorkspaceVisibility = (deviceId: string, workspaceId: string, visible: boolean) => {
    setDevices((current) => current.map((device) => device.deviceId === deviceId ? {
      ...device,
      workspaces: (device.workspaces ?? []).map((workspace) => workspace.id === workspaceId
        ? { ...workspace, mobileVisible: visible }
        : workspace),
    } : device));
  };

  const toggleWorkspaceVisibility = async (target: Device, workspace: Workspace, visible: boolean) => {
    if (!personal) return;
    const key = visibilityKey(target.deviceId, workspace.id);
    if (visibilityInFlight.current.has(key)) return;
    const previous = workspace.mobileVisible ?? true;
    visibilityInFlight.current.add(key);
    setSavingVisibility((current) => new Set(current).add(key));
    setWorkspaceVisibility(target.deviceId, workspace.id, visible);
    try {
      await meApi.updateWorkspaceMobileVisibility(target.deviceId, workspace.id, visible);
      message.success('手机端空间可见性已保存');
    } catch (cause) {
      setWorkspaceVisibility(target.deviceId, workspace.id, previous);
      message.error(`${cause instanceof ApiError ? cause.message : '保存失败'}，已恢复原设置`);
    } finally {
      visibilityInFlight.current.delete(key);
      setSavingVisibility((current) => {
        const next = new Set(current);
        next.delete(key);
        return next;
      });
    }
  };

  const workspaceSettings = (device: Device) => (
    <WorkspaceSettings
      device={device}
      savingKeys={savingVisibility}
      onToggle={(target, workspace, visible) => void toggleWorkspaceVisibility(target, workspace, visible)}
    />
  );

  const columns: ColumnsType<Device> = [
    {
      title: '设备',
      key: 'device',
      render: (_, row) => (
        <div>
          <Button type="link" style={{ padding: 0, fontWeight: 600 }} onClick={() => setDetailId(row.deviceId)}>
            {row.deviceName}
          </Button>
          <div><Text type="secondary" style={{ fontSize: 12 }}>{row.deviceId}</Text></div>
          {personal ? <Tag color={row.ownership === 'shared' ? 'default' : 'blue'}>{row.ownership === 'shared' ? '共享给我' : '我的设备'}</Tag> : null}
        </div>
      ),
    },
    {
      title: '状态',
      dataIndex: 'status',
      key: 'status',
      width: 130,
      render: (status: string) => {
        const meta = deviceStatusMeta(status);
        return <Tag color={meta.color}>{meta.label}</Tag>;
      },
    },
    {
      title: 'Connector',
      dataIndex: 'connectorVersion',
      key: 'connectorVersion',
      width: 120,
      render: (value: string) => <Tag>{value || '未知'}</Tag>,
    },
    {
      title: '工作区',
      dataIndex: 'workspaces',
      key: 'workspaces',
      width: 110,
      render: (workspaces: Device['workspaces']) => `${workspaces?.length ?? 0} 个`,
    },
    {
      title: '权限',
      dataIndex: 'scopes',
      key: 'scopes',
      width: 160,
      render: (scopes: string[]) => (
        <Space size={4} wrap>
          {(scopes ?? []).map((scope) => <Tag key={scope} color="blue">{scope}</Tag>)}
          {(scopes ?? []).length === 0 ? <Text type="secondary">—</Text> : null}
        </Space>
      ),
    },
    {
      title: '最近在线',
      dataIndex: 'lastSeenAt',
      key: 'lastSeenAt',
      width: 140,
      render: (value?: string) => (
        <Tooltip title={formatDateTime(value)}>
          <Text type={value ? undefined : 'secondary'}>{formatRelative(value)}</Text>
        </Tooltip>
      ),
    },
    {
      title: '操作',
      key: 'actions',
      width: personal ? 180 : 200,
      render: (_, row) => (
        <Space size={2}>
          <Button
            type="link"
            size="small"
            icon={<EditOutlined />}
            disabled={!canManageDevice(row)}
            onClick={() => {
              setRenaming(row);
              setRenameValue(row.deviceName);
            }}
          >
            改名
          </Button>
          <Popconfirm
            title={personal ? '解除这台设备的接入？' : '吊销该设备？'}
            description="设备凭据立即失效，正在连接的 Connector 会被断开，需要重新配对。"
            onConfirm={() => void revoke(row)}
            disabled={!canManageDevice(row) || row.status === 'revoked'}
          >
            <Button
              type="link"
              size="small"
              danger
              icon={<StopOutlined />}
              disabled={!canManageDevice(row) || row.status === 'revoked'}
            >
              {personal ? '解除接入' : '吊销'}
            </Button>
          </Popconfirm>
          {!personal ? (
            <Popconfirm
              title="删除该设备记录？"
              description="删除后设备的授权与历史身份一并移除。"
              okButtonProps={{ danger: true }}
              onConfirm={() => void remove(row)}
              disabled={!canManage}
            >
              <Button type="link" size="small" danger icon={<DeleteOutlined />} disabled={!canManage} />
            </Popconfirm>
          ) : null}
        </Space>
      ),
    },
  ];

  return (
    <div>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 16, gap: 16 }}>
        <Text type="secondary">{personal ? '显示当前账号接入的桌面和共享给你的空间；设备管理仅适用于本人设备' : '已配对的桌面、授权工作区与在线状态'}</Text>
        <Space>
          <Button icon={<ReloadOutlined />} onClick={() => void load()} loading={loading}>刷新</Button>
          <Button type="primary" icon={<PlusOutlined />} disabled={!canManage} onClick={onAddDesktop}>
            {personal ? '添加设备' : '添加桌面'}
          </Button>
        </Space>
      </div>

      <Card>
        {error ? <Empty description={error} /> : (
          <Table<Device>
            rowKey="deviceId"
            size="middle"
            loading={loading}
            columns={columns}
            dataSource={devices}
            expandable={personal ? {
              expandedRowRender: workspaceSettings,
              rowExpandable: (device) => (device.workspaces ?? []).length > 0,
            } : undefined}
            pagination={{ pageSize: 10, hideOnSinglePage: true }}
            locale={{ emptyText: <Empty description="还没有桌面完成配对" /> }}
          />
        )}
      </Card>
      <PairingHistoryPanel refreshKey={refreshKey} api={personal ? meApi : adminApi} />

      <Modal
        open={detail !== null}
        title={detail?.deviceName}
        footer={null}
        onCancel={() => setDetailId(null)}
        width={640}
        destroyOnHidden
      >
        {detail ? (
          <Descriptions column={1} bordered size="small">
            <Descriptions.Item label="设备 ID">{detail.deviceId}</Descriptions.Item>
            <Descriptions.Item label="状态">
              <Tag color={deviceStatusMeta(detail.status).color}>{deviceStatusMeta(detail.status).label}</Tag>
            </Descriptions.Item>
            <Descriptions.Item label="指纹">{detail.ownership === 'shared' ? <Text type="secondary">共享设备不显示</Text> : <Text code>{detail.fingerprint}</Text>}</Descriptions.Item>
            <Descriptions.Item label="Connector 版本">{detail.connectorVersion}</Descriptions.Item>
            <Descriptions.Item label="凭据">
              {detail.ownership === 'shared'
                ? <Text type="secondary">共享设备不显示凭据信息</Text>
                : detail.hasToken ? <Tag color="green" icon={<KeyOutlined />}>已签发</Tag> : <Tag>未签发</Tag>}
            </Descriptions.Item>
            <Descriptions.Item label="授权权限">
              {(detail.scopes ?? []).length > 0 ? detail.scopes.join(', ') : '—'}
            </Descriptions.Item>
            <Descriptions.Item label="授权工作区">
              {personal ? workspaceSettings(detail) : (detail.workspaces ?? []).length === 0 ? <Text type="secondary">无</Text> : (
                <Space orientation="vertical" size={2}>
                  {detail.workspaces.map((workspace) => (
                    <span key={workspace.id}>
                      <Text strong>{workspace.name}</Text>{' '}
                      <Text type="secondary" style={{ fontSize: 12 }}>{workspace.path}</Text>
                    </span>
                  ))}
                </Space>
              )}
            </Descriptions.Item>
            <Descriptions.Item label="创建时间">{formatDateTime(detail.createdAt)}</Descriptions.Item>
            <Descriptions.Item label="最近在线">{formatDateTime(detail.lastSeenAt)}</Descriptions.Item>
          </Descriptions>
        ) : null}
      </Modal>

      <Modal
        open={renaming !== null}
        title="重命名设备"
        okText="保存"
        confirmLoading={submitting}
        onOk={() => void submitRename()}
        onCancel={() => setRenaming(null)}
        destroyOnHidden
      >
        <Input
          value={renameValue}
          maxLength={256}
          placeholder="例如：李伟的 MacBook Pro"
          onChange={(event) => setRenameValue(event.target.value)}
          onPressEnter={() => void submitRename()}
        />
      </Modal>
    </div>
  );
}
