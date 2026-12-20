import { useMemo, useState } from 'react';
import {
  RefreshControl,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  Pressable,
  View,
} from 'react-native';

import { EmptyState } from '@/components/empty-state';
import { ActionButton } from '@/components/action-button';
import { StatusBadge } from '@/components/status-badge';
import { Typography } from '@/constants/theme';
import { useAppTheme } from '@/hooks/use-app-theme';
import { formatRelative } from '@shared/lib/format';
import { matchesMobileSessionFilter, type MobileNewSessionAction, type MobileSessionFilter } from '@shared/lib/mobile-home';
import type { MobileAccessWarning, MobileSession } from '@shared/types/mobile';

type StatusFilter = 'all' | 'running' | 'idle';

export type WorkspaceFilter = MobileSessionFilter;

export function SessionsTab({
  sessions,
  warnings,
  workspaceCount,
  workspaceFilter,
  onClearFilter,
  onOpenSession,
  newSessionAction,
  onNewSession,
  refreshing,
  onRefresh,
  loading,
}: {
  sessions: MobileSession[];
  warnings: MobileAccessWarning[];
  workspaceCount: number;
  workspaceFilter: WorkspaceFilter | null;
  onClearFilter: () => void;
  onOpenSession: (session: MobileSession) => void;
  newSessionAction: MobileNewSessionAction;
  onNewSession: () => void;
  refreshing: boolean;
  onRefresh: () => void;
  loading: boolean;
}) {
  const theme = useAppTheme();
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState<StatusFilter>('all');

  const visible = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return sessions.filter((session) => {
      if (!matchesMobileSessionFilter(session, workspaceFilter)) return false;
      if (filter !== 'all' && session.status !== filter) return false;
      if (!needle) return true;
      return (
        session.title.toLowerCase().includes(needle) ||
        session.workspaceName.toLowerCase().includes(needle) ||
        session.deviceName.toLowerCase().includes(needle)
      );
    });
  }, [filter, query, sessions, workspaceFilter]);

  const running = sessions.filter((session) => session.status === 'running').length;

  return (
    <ScrollView
      contentContainerStyle={styles.content}
      keyboardShouldPersistTaps="handled"
      refreshControl={
        <RefreshControl refreshing={refreshing} onRefresh={onRefresh} tintColor={theme.accent} />
      }
      showsVerticalScrollIndicator={false}
    >
      <View style={styles.header}>
        <View style={styles.headerText}>
          <Text style={[styles.title, { color: theme.text }]}>会话</Text>
          <Text style={[styles.subtitle, { color: theme.textSecondary }]}>
            {workspaceCount === 0
              ? '账号暂无可访问的工作区'
              : `${sessions.length} 个会话${running > 0 ? ` · ${running} 个运行中` : ''}`}
          </Text>
        </View>
        <View style={styles.headerActions}>
          <ActionButton
            label="新建会话"
            disabled={!newSessionAction.enabled}
            accessibilityHint={newSessionAction.disabledReason ?? '在在线且具备查看和发送权限的空间新建会话'}
            onPress={onNewSession}
            style={styles.newSession}
          />
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="刷新会话"
            onPress={onRefresh}
            style={({ pressed }) => [
              styles.refresh,
              { borderColor: theme.border, backgroundColor: theme.surface },
              pressed && styles.pressed,
            ]}
          >
            <Text style={[styles.refreshText, { color: theme.accent }]}>刷新</Text>
          </Pressable>
        </View>
      </View>
      {!newSessionAction.enabled ? (
        <Text style={[styles.disabledReason, { color: theme.textSecondary }]}>{newSessionAction.disabledReason}</Text>
      ) : null}

      {workspaceCount === 0 ? (
        <EmptyState
          title="还没有可见空间"
          description="在 Web 端接入自己的桌面，或恢复空间可见性后下拉刷新。"
          secondary={newSessionAction.disabledReason ?? '选择空间即可发起第一个桌面任务。'}
          actionLabel="新建会话"
          actionDisabled={!newSessionAction.enabled}
          actionHint={newSessionAction.disabledReason ?? undefined}
          onAction={onNewSession}
        />
      ) : (
        <>
          <View style={[styles.search, { backgroundColor: theme.surface, borderColor: theme.border }]}>
            <Text style={[styles.searchIcon, { color: theme.textSecondary }]}>⌕</Text>
            <TextInput
              accessibilityLabel="搜索会话"
              autoCapitalize="none"
              autoCorrect={false}
              placeholder="搜索标题、工作区或桌面"
              placeholderTextColor={theme.textSecondary}
              value={query}
              onChangeText={setQuery}
              style={[styles.searchInput, { color: theme.text }]}
            />
          </View>

          <View style={styles.chips}>
            {(
              [
                ['all', '全部'],
                ['running', '运行中'],
                ['idle', '空闲'],
              ] as const
            ).map(([key, label]) => {
              const selected = filter === key;
              return (
                <Pressable
                  key={key}
                  accessibilityRole="button"
                  accessibilityState={{ selected }}
                  onPress={() => setFilter(key)}
                  style={[
                    styles.chip,
                    {
                      backgroundColor: selected ? theme.accent : theme.surface,
                      borderColor: selected ? theme.accent : theme.border,
                    },
                  ]}
                >
                  <Text
                    style={[
                      styles.chipText,
                      { color: selected ? theme.onAccent : theme.textSecondary },
                    ]}
                  >
                    {label}
                  </Text>
                </Pressable>
              );
            })}
            {workspaceFilter ? (
              <Pressable
                accessibilityRole="button"
                onPress={onClearFilter}
                style={[styles.chip, { backgroundColor: theme.accentSoft, borderColor: theme.accent }]}
              >
                <Text style={[styles.chipText, { color: theme.accent }]}>
                  {workspaceFilter.label} ×
                </Text>
              </Pressable>
            ) : null}
          </View>

          {warnings.length > 0 ? (
            <View
              style={[styles.warning, { backgroundColor: theme.warningSoft, borderColor: theme.warning }]}
            >
              <Text style={[styles.warningTitle, { color: theme.warning }]}>部分桌面暂不可用</Text>
              {warnings.map((warning) => (
                <Text
                  key={`${warning.deviceId}-${warning.code}`}
                  style={[styles.warningText, { color: theme.warning }]}
                >
                  {warning.deviceName}：{warning.code === 'device_offline' ? '桌面离线' : warning.message}
                </Text>
              ))}
            </View>
          ) : null}

          {loading && sessions.length === 0 ? (
            <Text style={[styles.loading, { color: theme.textSecondary }]}>正在读取会话…</Text>
          ) : visible.length === 0 ? (
            <View style={[styles.emptyCard, { backgroundColor: theme.surface, borderColor: theme.border }]}>
              <Text style={[styles.emptyTitle, { color: theme.text }]}>没有匹配的会话</Text>
              <Text style={[styles.emptyCopy, { color: theme.textSecondary }]}>
                {query || filter !== 'all' || workspaceFilter
                  ? '试试清除筛选条件。'
                  : '还没有会话。选择一个在线且具备查看和发送权限的空间，发起第一个桌面任务。'}
              </Text>
              {sessions.length === 0 && !query && filter === 'all' && !workspaceFilter ? (
                <ActionButton
                  label="新建会话"
                  disabled={!newSessionAction.enabled}
                  accessibilityHint={newSessionAction.disabledReason ?? '在在线且具备查看和发送权限的空间新建会话'}
                  onPress={onNewSession}
                  style={styles.emptyAction}
                />
              ) : null}
            </View>
          ) : (
            <View style={styles.list}>
              {visible.map((session) => (
                <SessionCard key={`${session.deviceId}-${session.sessionId}`} session={session} onPress={() => onOpenSession(session)} />
              ))}
            </View>
          )}
        </>
      )}
    </ScrollView>
  );
}

function SessionCard({ session, onPress }: { session: MobileSession; onPress: () => void }) {
  const theme = useAppTheme();
  const running = session.status === 'running';
  return (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      style={({ pressed }) => [
        styles.card,
        { backgroundColor: theme.surface, borderColor: theme.border },
        pressed && styles.pressed,
      ]}
    >
      <View style={styles.cardTop}>
        <Text numberOfLines={2} style={[styles.cardTitle, { color: theme.text }]}>
          {session.title}
        </Text>
        <StatusBadge
          label={running ? '运行中' : '空闲'}
          tone={running ? 'accent' : 'neutral'}
        />
      </View>
      <View style={styles.cardMeta}>
        <Text numberOfLines={1} style={[styles.cardWorkspace, { color: theme.accent }]}>
          {session.workspaceName}
        </Text>
        <Text numberOfLines={1} style={[styles.cardDevice, { color: theme.textSecondary }]}>
          {session.deviceName}
        </Text>
        <Text style={[styles.cardTime, { color: theme.textSecondary }]}>
          {formatRelative(session.updatedAt)}
        </Text>
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  content: {
    paddingHorizontal: 20,
    paddingTop: 12,
    paddingBottom: 28,
    gap: 14,
  },
  header: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: 12,
  },
  headerText: {
    flex: 1,
    gap: 3,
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
  refresh: {
    borderWidth: 1,
    borderRadius: 12,
    paddingHorizontal: 13,
    paddingVertical: 8,
    marginTop: 4,
  },
  headerActions: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
  },
  newSession: {
    minHeight: 40,
    borderRadius: 12,
    paddingHorizontal: 12,
    paddingVertical: 8,
  },
  disabledReason: {
    fontSize: Typography.secondary,
    lineHeight: 20,
  },
  refreshText: {
    fontSize: Typography.body,
    lineHeight: 20,
    fontWeight: '600',
  },
  search: {
    borderWidth: 1,
    borderRadius: 14,
    minHeight: 44,
    flexDirection: 'row',
    alignItems: 'center',
    paddingHorizontal: 12,
    gap: 8,
  },
  searchIcon: {
    fontSize: 17,
    lineHeight: 20,
  },
  searchInput: {
    flex: 1,
    fontSize: Typography.reading,
    lineHeight: 24,
    paddingVertical: 10,
  },
  chips: {
    flexDirection: 'row',
    flexWrap: 'wrap',
    gap: 8,
  },
  chip: {
    borderWidth: 1,
    borderRadius: 999,
    paddingHorizontal: 13,
    paddingVertical: 6,
  },
  chipText: {
    fontSize: Typography.body,
    lineHeight: 20,
    fontWeight: '600',
  },
  warning: {
    borderWidth: 1,
    borderRadius: 14,
    padding: 12,
    gap: 4,
  },
  warningTitle: {
    fontSize: Typography.body,
    lineHeight: 20,
    fontWeight: '700',
  },
  warningText: {
    fontSize: Typography.secondary,
    lineHeight: 20,
  },
  loading: {
    fontSize: Typography.body,
    lineHeight: 20,
    textAlign: 'center',
    paddingVertical: 24,
  },
  emptyCard: {
    borderWidth: 1,
    borderRadius: 18,
    padding: 22,
    alignItems: 'center',
    gap: 6,
  },
  emptyTitle: {
    fontSize: Typography.reading,
    lineHeight: 22,
    fontWeight: '600',
  },
  emptyCopy: {
    fontSize: Typography.body,
    lineHeight: 21,
    textAlign: 'center',
  },
  emptyAction: {
    alignSelf: 'stretch',
    marginTop: 10,
  },
  list: {
    gap: 10,
  },
  card: {
    borderWidth: 1,
    borderRadius: 18,
    padding: 16,
    gap: 12,
  },
  cardTop: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: 10,
  },
  cardTitle: {
    flex: 1,
    fontSize: Typography.reading,
    lineHeight: 22,
    fontWeight: '600',
  },
  cardMeta: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
  },
  cardWorkspace: {
    fontSize: Typography.caption,
    lineHeight: 18,
    fontWeight: '600',
    maxWidth: '35%',
  },
  cardDevice: {
    flex: 1,
    fontSize: Typography.caption,
    lineHeight: 18,
  },
  cardTime: {
    fontSize: Typography.caption,
    lineHeight: 18,
  },
  pressed: {
    opacity: 0.7,
  },
});
