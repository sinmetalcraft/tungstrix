import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { api, runSSE } from '../api';
import { applyEvent, eventsToMessages, finalizeAllStreaming } from '../events';
import type { UIMessage } from '../types';
import { MessageBubble } from './MessageBubble';
import { Composer } from './Composer';

interface Props {
  appName: string;
  userId: string;
  sessionId: string | null;
  onSessionTouched: (sessionId: string) => void;
}

export function ChatPane({ appName, userId, sessionId, onSessionTouched }: Props) {
  const [messages, setMessages] = useState<UIMessage[]>([]);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const abortRef = useRef<AbortController | null>(null);
  const scrollRef = useRef<HTMLDivElement>(null);

  // Load history when the active session changes.
  useEffect(() => {
    if (!sessionId) {
      setMessages([]);
      return;
    }
    let cancelled = false;
    setLoading(true);
    api
      .getSession(appName, userId, sessionId)
      .then((s) => {
        if (cancelled) return;
        setMessages(eventsToMessages(s.events ?? []));
      })
      .catch((e) => {
        if (cancelled) return;
        setMessages([
          {
            kind: 'agent',
            id: 'load-error',
            author: 'system',
            text: `セッション履歴の取得に失敗: ${formatError(e)}`,
            status: 'failed',
            errorMessage: formatError(e),
          },
        ]);
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
      abortRef.current?.abort();
    };
  }, [appName, userId, sessionId]);

  // Auto-scroll to the bottom on each update.
  useEffect(() => {
    const el = scrollRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [messages, loading]);

  const send = useCallback(
    async (text: string) => {
      if (!sessionId || busy) return;

      const userMsgId = localId();
      const baseUserMsg: Extract<UIMessage, { kind: 'user' }> = {
        kind: 'user',
        id: userMsgId,
        text,
        status: 'pending',
      };

      setMessages((prev) => [...prev, baseUserMsg]);
      setBusy(true);

      const controller = new AbortController();
      abortRef.current = controller;

      try {
        for await (const event of runSSE(
          { appName, userId, sessionId, text },
          controller.signal,
        )) {
          setMessages((prev) => {
            // First inbound event confirms the user message was accepted.
            const confirmed = updateUserStatus(prev, userMsgId, 'done');
            return applyEvent(confirmed, event);
          });
        }
        setMessages((prev) => finalizeAllStreaming(updateUserStatus(prev, userMsgId, 'done')));
        onSessionTouched(sessionId);
      } catch (e) {
        const aborted = controller.signal.aborted;
        const errMsg = aborted ? '停止しました' : formatError(e);
        const retry = aborted ? undefined : () => void send(text);
        setMessages((prev) =>
          markUserMsgFailed(prev, userMsgId, errMsg, retry),
        );
      } finally {
        setBusy(false);
        abortRef.current = null;
      }
    },
    [appName, userId, sessionId, busy, onSessionTouched],
  );

  const abort = useCallback(() => {
    abortRef.current?.abort();
  }, []);

  const empty = !sessionId;
  const placeholderMessages = useMemo<UIMessage[]>(
    () => [
      {
        kind: 'agent',
        id: 'placeholder',
        author: 'tungstrix',
        text: 'ようこそ。左の「+ New Session」から新しいチャットを始めるか、既存のセッションを選択してください。',
        status: 'done',
      },
    ],
    [],
  );

  const view = empty ? placeholderMessages : messages;

  return (
    <section className="chat">
      <div className="chat-scroll" ref={scrollRef}>
        {loading && <div className="chat-loading">セッション履歴を読み込み中…</div>}
        {!loading &&
          view.map((m) => <MessageBubble key={m.id} message={m} />)}
      </div>
      <Composer disabled={empty} busy={busy} onSend={send} onAbort={abort} />
    </section>
  );
}

function updateUserStatus(
  messages: UIMessage[],
  id: string,
  status: UIMessage['status'],
): UIMessage[] {
  let changed = false;
  const next = messages.map((m) => {
    if (m.id === id && m.status !== status) {
      changed = true;
      return { ...m, status } as UIMessage;
    }
    return m;
  });
  return changed ? next : messages;
}

function markUserMsgFailed(
  messages: UIMessage[],
  id: string,
  errorMessage: string,
  retry?: () => void,
): UIMessage[] {
  return messages.map((m) =>
    m.id === id && m.kind === 'user'
      ? { ...m, status: 'failed', errorMessage, retry }
      : m,
  );
}

function localId(): string {
  return 'local-' + Math.random().toString(36).slice(2, 10);
}

function formatError(e: unknown): string {
  if (e instanceof Error) return e.message;
  return String(e);
}
