import {
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  View,
} from 'react-native';

import { ActionButton } from '@/components/action-button';
import { EmptyState } from '@/components/empty-state';
import { StatusBadge } from '@/components/status-badge';
import { Typography } from '@/constants/theme';
import { useAppTheme } from '@/hooks/use-app-theme';
import { formatScopes } from '@shared/lib/format';
import { orderWorkspaces } from '@shared/lib/workspace-order';
import { useResponsiveLayout } from '@shared/hooks/use-responsive-layout';
import { useWorkspaceOrder } from '@shared/hooks/use-workspace-order';
import type { MobileHomeDesktop } from '@shared/lib/mobile-home';

export function DevicesTab({
  desktops,
  onOpenSessions,
  refreshing,
  onRefresh,
}: {
  desktops: MobileHomeDesktop[];
  onOpenSessions: (deviceId: string) => void;
  refreshing: boolean;
  onRefresh: () => void;
}) {
  const theme = useAppTheme();
  const layout = useResponsiveLayout(false);
  const contentWidth = Math.max(0, layout.detailWidth - 48);
  const cardWidth = layout.isExpanded && contentWidth >= 576 ? (contentWidth - 16) / 2 : undefined;
  const owned = desktops.filter((desktop) => desktop.ownership === 'owned');
  const shared = desktops.filter((desktop) => desktop.ownership === 'shared');
  const renderCards = (items: MobileHomeDesktop[]) => items.map((desktop) => (
    <View key={desktop.deviceId} style={cardWidth === undefined ? styles.fullWidth : { width: cardWidth }}>
      <DesktopCard desktop={desktop} onOpenSessions={onOpenSessions} />
    </View>
  ));

  return (
    <ScrollView
      contentContainerStyle={[styles.content, layout.isExpanded && styles.expandedContent]}
      refreshControl={
        <RefreshControl refreshing={refreshing} onRefresh={onRefresh} tintColor={theme.accent} />
      }
      showsVerticalScrollIndicator={false}
    >
      <View style={[styles.header, styles.fullWidth]}>
        <Text style={[styles.title, { color: theme.text }]}>设备</Text>
        <Text style={[styles.subtitle, { color: theme.textSecondary }]}>
          {desktops.length === 0
            ? '还没有接入桌面'
            : `${desktops.length} 台桌面 · ${desktops.filter((desktop) => desktop.online).length} 台在线`}
        </Text>
      </View>

      <View style={[styles.explain, styles.fullWidth, { backgroundColor: theme.surfaceMuted, borderColor: theme.border }]}>
        <Text style={[styles.explainTitle, { color: theme.text }]}>个人接入</Text>
        <Text style={[styles.explainStep, { color: theme.textSecondary }]}>在 Web 端接入自己的桌面后，即使暂时没有可见空间，设备也会保留在“我的设备”中。</Text>
        <Text style={[styles.explainStep, { color: theme.textSecondary }]}>其他账号共享给你的桌面会单独列出；空间与动作以当前有效权限为准。</Text>
      </View>

      {desktops.length === 0 ? (
        <View style={styles.fullWidth}>
          <EmptyState
            title="接入你的第一台桌面"
            description="在 Web 端登录同一账号，按个人接入指引安装并连接 DSH Connect。"
            secondary="接入完成后回到本页下拉刷新，无需联系管理员。"
          />
        </View>
      ) : (
        <>
          {owned.length > 0 ? (
            <>
              <Text style={[styles.groupTitle, styles.fullWidth, { color: theme.textSecondary }]}>我的设备 · {owned.length}</Text>
              {renderCards(owned)}
            </>
          ) : null}
          {shared.length > 0 ? (
            <>
              <Text style={[styles.groupTitle, styles.fullWidth, { color: theme.textSecondary }]}>共享设备 · {shared.length}</Text>
              {renderCards(shared)}
            </>
          ) : null}
        </>
      )}
    </ScrollView>
  );
}

function DesktopCard({
  desktop,
  onOpenSessions,
}: {
  desktop: MobileHomeDesktop;
  onOpenSessions: (deviceId: string) => void;
}) {
  const theme = useAppTheme();
  const grant = desktop.grant;
  const { order } = useWorkspaceOrder(desktop.deviceId);
  const workspaces = orderWorkspaces(grant?.workspaces ?? [], order);
  const hasVisibleWorkspaces = desktop.visibleWorkspaceCount > 0 || workspaces.length > 0;

  return (
    <View style={[styles.card, { backgroundColor: theme.surface, borderColor: theme.border }]}>
      <View style={styles.cardHead}>
        <View style={[styles.deviceIcon, { backgroundColor: theme.accentSoft }]}>
          <Text style={[styles.deviceIconText, { color: theme.accent }]}>PC</Text>
        </View>
        <View style={styles.cardTitleWrap}>
          <Text numberOfLines={1} style={[styles.cardTitle, { color: theme.text }]}>
            {desktop.deviceName}
          </Text>
          <Text style={[styles.cardMeta, { color: theme.textSecondary }]}>
            Connector {desktop.connectorVersion || '—'}
          </Text>
        </View>
        <StatusBadge
          label={desktop.online ? '在线' : '离线'}
          tone={desktop.online ? 'success' : 'neutral'}
        />
      </View>

      <View style={[styles.divider, { borderColor: theme.border }]} />

      <View style={styles.row}>
        <Text style={[styles.rowLabel, { color: theme.textSecondary }]}>设备来源</Text>
        <StatusBadge label={desktop.ownership === 'owned' ? '我的' : '共享'} tone={desktop.ownership === 'owned' ? 'accent' : 'neutral'} />
      </View>

      <Text style={[styles.scopeText, { color: theme.textSecondary }]}>
        可见空间 {desktop.visibleWorkspaceCount}
        {desktop.ownership === 'owned' ? ` / 总空间 ${desktop.totalWorkspaceCount ?? '—'}` : ''}
      </Text>

      {grant ? (
        <View style={styles.granted}>
          {workspaces.map((workspace) => (
            <View key={workspace.id} style={[styles.workspaceChip, { backgroundColor: theme.surfaceMuted }]}>
              <Text style={[styles.workspaceChipText, { color: theme.text }]}>{workspace.name}</Text>
            </View>
          ))}
          <Text style={[styles.scopeText, { color: theme.textSecondary }]}>
            动作：{formatScopes(grant.scopes) || '—'}
          </Text>
        </View>
      ) : null}

      {!hasVisibleWorkspaces ? (
        <Text style={[styles.pendingHint, { color: theme.textSecondary }]}>当前没有可见空间。请在 Web 端恢复至少一个空间的可见性后下拉刷新。</Text>
      ) : null}

      <View style={styles.actions}>
        <ActionButton
          label="查看会话"
          disabled={!hasVisibleWorkspaces}
          accessibilityHint={hasVisibleWorkspaces ? '仅显示这台设备的会话' : '没有可见空间，请先在 Web 端恢复空间可见性'}
          onPress={() => onOpenSessions(desktop.deviceId)}
          style={styles.action}
        />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  content: {
    paddingHorizontal: 20,
    paddingTop: 12,
    paddingBottom: 28,
    gap: 14,
  },
  expandedContent: {
    paddingHorizontal: 24,
    paddingTop: 24,
    gap: 16,
    flexDirection: 'row',
    flexWrap: 'wrap',
  },
  fullWidth: {
    width: '100%',
  },
  header: {
    gap: 4,
  },
  title: {
    fontSize: 30,
    lineHeight: 36,
    fontWeight: '700',
    letterSpacing: -0.6,
  },
  subtitle: {
    fontSize: Typography.body,
    lineHeight: 21,
  },
  explain: {
    borderWidth: 1,
    borderRadius: 16,
    padding: 14,
    gap: 5,
  },
  explainTitle: {
    fontSize: Typography.body,
    lineHeight: 20,
    fontWeight: '700',
    marginBottom: 2,
  },
  explainStep: {
    fontSize: Typography.body,
    lineHeight: 21,
  },
  groupTitle: {
    fontSize: Typography.body,
    lineHeight: 20,
    fontWeight: '700',
  },
  card: {
    borderWidth: 1,
    borderRadius: 18,
    padding: 16,
    gap: 11,
  },
  cardHead: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 11,
  },
  deviceIcon: {
    width: 40,
    height: 40,
    borderRadius: 13,
    alignItems: 'center',
    justifyContent: 'center',
  },
  deviceIconText: {
    fontSize: Typography.caption,
    lineHeight: 18,
    fontWeight: '800',
  },
  cardTitleWrap: {
    flex: 1,
    gap: 2,
  },
  cardTitle: {
    fontSize: Typography.reading,
    lineHeight: 22,
    fontWeight: '600',
  },
  cardMeta: {
    fontSize: Typography.caption,
    lineHeight: 18,
  },
  divider: {
    borderTopWidth: StyleSheet.hairlineWidth,
  },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 12,
  },
  rowLabel: {
    fontSize: Typography.body,
    lineHeight: 20,
  },
  granted: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 6,
    alignItems: 'center',
  },
  workspaceChip: {
    borderRadius: 9,
    paddingHorizontal: 9,
    paddingVertical: 4,
  },
  workspaceChipText: {
    fontSize: Typography.caption,
    lineHeight: 18,
    fontWeight: '600',
  },
  scopeText: {
    fontSize: Typography.secondary,
    lineHeight: 20,
  },
  pendingHint: {
    fontSize: Typography.secondary,
    lineHeight: 20,
  },
  actions: {
    flexDirection: 'row',
    gap: 9,
  },
  action: {
    flex: 1,
  },
  pressed: {
    opacity: 0.7,
  },
});
