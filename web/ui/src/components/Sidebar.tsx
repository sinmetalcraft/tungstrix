import type { AppConfig, Me, Session } from '../types';

interface Props {
  me: Me;
  config: AppConfig | null;
  appName: string;
  sessions: Session[];
  currentSessionId: string | null;
  onSelect: (id: string) => void;
  onNew: () => void;
  onDelete: (id: string) => void;
}

export function Sidebar({
  me,
  config,
  appName,
  sessions,
  currentSessionId,
  onSelect,
  onNew,
  onDelete,
}: Props) {
  return (
    <aside className="sidebar">
      <div className="sidebar-head">
        <div className="brand">
          <strong>tungstrix</strong>
          <span className="app-name">{appName}</span>
        </div>
        <button className="btn-primary" onClick={onNew}>
          + New Session
        </button>
      </div>
      <ul className="session-list">
        {sessions.length === 0 && <li className="muted">セッションがありません</li>}
        {sessions.map((s) => {
          const active = s.id === currentSessionId;
          return (
            <li
              key={s.id}
              className={'session-item' + (active ? ' active' : '')}
              onClick={() => onSelect(s.id)}
            >
              <div className="session-id" title={s.id}>
                {shortenId(s.id)}
              </div>
              <div className="session-meta">{formatTime(s.lastUpdateTime)}</div>
              <button
                className="btn-icon"
                title="削除"
                onClick={(ev) => {
                  ev.stopPropagation();
                  onDelete(s.id);
                }}
              >
                ×
              </button>
            </li>
          );
        })}
      </ul>
      <div className="sidebar-foot">
        <div className="user-line" title={me.userId}>
          {me.email || me.userId}
        </div>
        {config?.logoutURL && (
          <a className="btn-link" href={config.logoutURL}>
            Logout
          </a>
        )}
      </div>
    </aside>
  );
}

function shortenId(id: string): string {
  if (id.length <= 12) return id;
  return id.slice(0, 8) + '…';
}

function formatTime(unixSeconds: number): string {
  if (!unixSeconds) return '';
  const d = new Date(unixSeconds * 1000);
  return d.toLocaleString();
}
