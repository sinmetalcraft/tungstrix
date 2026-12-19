import { useCallback, useEffect, useState } from 'react';
import { api } from './api';
import { Sidebar } from './components/Sidebar';
import { ChatPane } from './components/ChatPane';
import type { AppConfig, Me, Session } from './types';

export function App() {
  const [me, setMe] = useState<Me | null>(null);
  const [config, setConfig] = useState<AppConfig | null>(null);
  const [appName, setAppName] = useState<string | null>(null);
  const [sessions, setSessions] = useState<Session[]>([]);
  const [currentSessionId, setCurrentSessionId] = useState<string | null>(null);
  const [bootError, setBootError] = useState<string | null>(null);

  // Bootstrap: identity, config, app list.
  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const [meResp, cfgResp, apps] = await Promise.all([
          api.getMe(),
          api.getConfig(),
          api.listApps(),
        ]);
        if (cancelled) return;
        setMe(meResp);
        setConfig(cfgResp);
        const appList = apps ?? [];
        if (appList.length === 0) {
          setBootError('登録されているagentがありません (list-apps が空)');
          return;
        }
        setAppName(appList[0]);
      } catch (e) {
        if (!cancelled) setBootError(formatError(e));
      }
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  // Load sessions whenever the user/app pair is known.
  useEffect(() => {
    if (!me || !appName) return;
    let cancelled = false;
    (async () => {
      try {
        const list = (await api.listSessions(appName, me.userId)) ?? [];
        if (cancelled) return;
        const sorted = [...list].sort((a, b) => b.lastUpdateTime - a.lastUpdateTime);
        setSessions(sorted);
      } catch (e) {
        if (!cancelled) setBootError(formatError(e));
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [me, appName]);

  const handleNewSession = useCallback(async () => {
    if (!me || !appName) return;
    const created = await api.createSession(appName, me.userId);
    setSessions((prev) => [created, ...prev]);
    setCurrentSessionId(created.id);
  }, [me, appName]);

  const handleDeleteSession = useCallback(
    async (sessionId: string) => {
      if (!me || !appName) return;
      if (!confirm('このセッションを削除しますか？')) return;
      await api.deleteSession(appName, me.userId, sessionId);
      setSessions((prev) => prev.filter((s) => s.id !== sessionId));
      setCurrentSessionId((cur) => (cur === sessionId ? null : cur));
    },
    [me, appName],
  );

  const handleSessionTouched = useCallback((sessionId: string) => {
    setSessions((prev) => {
      const idx = prev.findIndex((s) => s.id === sessionId);
      if (idx < 0) return prev;
      const updated: Session = { ...prev[idx], lastUpdateTime: Math.floor(Date.now() / 1000) };
      const next = [...prev];
      next.splice(idx, 1);
      return [updated, ...next];
    });
  }, []);

  if (bootError) {
    return (
      <div className="boot-error">
        <h1>tungstrix</h1>
        <p>起動に失敗しました: {bootError}</p>
      </div>
    );
  }

  if (!me || !appName) {
    return (
      <div className="boot">
        <p>読み込み中…</p>
      </div>
    );
  }

  return (
    <div className="layout">
      <Sidebar
        me={me}
        config={config}
        appName={appName}
        sessions={sessions}
        currentSessionId={currentSessionId}
        onSelect={setCurrentSessionId}
        onNew={handleNewSession}
        onDelete={handleDeleteSession}
      />
      <ChatPane
        appName={appName}
        userId={me.userId}
        sessionId={currentSessionId}
        onSessionTouched={handleSessionTouched}
      />
    </div>
  );
}

function formatError(e: unknown): string {
  if (e instanceof Error) return e.message;
  return String(e);
}
