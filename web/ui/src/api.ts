import type { AdkEvent, AppConfig, Me, Session } from './types';

async function jsonFetch<T>(input: RequestInfo, init?: RequestInit): Promise<T> {
  const resp = await fetch(input, init);
  if (!resp.ok) {
    const body = await resp.text().catch(() => '');
    throw new Error(`${resp.status} ${resp.statusText}${body ? `: ${body}` : ''}`);
  }
  if (resp.status === 204) return undefined as T;
  const text = await resp.text();
  if (!text.trim()) return undefined as T;
  return JSON.parse(text) as T;
}

export const api = {
  getConfig: () => jsonFetch<AppConfig>('/config'),
  getMe: () => jsonFetch<Me>('/me'),
  listApps: () => jsonFetch<string[]>('/list-apps'),
  listSessions: (app: string, userId: string) =>
    jsonFetch<Session[]>(`/apps/${enc(app)}/users/${enc(userId)}/sessions`),
  getSession: (app: string, userId: string, sessionId: string) =>
    jsonFetch<Session>(
      `/apps/${enc(app)}/users/${enc(userId)}/sessions/${enc(sessionId)}`,
    ),
  createSession: (app: string, userId: string) =>
    jsonFetch<Session>(`/apps/${enc(app)}/users/${enc(userId)}/sessions`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{}',
    }),
  deleteSession: (app: string, userId: string, sessionId: string) =>
    jsonFetch<void>(
      `/apps/${enc(app)}/users/${enc(userId)}/sessions/${enc(sessionId)}`,
      { method: 'DELETE' },
    ),
};

function enc(s: string): string {
  return encodeURIComponent(s);
}

/**
 * Run the agent and stream events as they arrive. ADK's /run_sse emits
 * `data: {json}\n` per event (a custom SSE-ish format that does not fit
 * EventSource because the request is POST).
 */
export async function* runSSE(
  req: {
    appName: string;
    userId: string;
    sessionId: string;
    text: string;
  },
  signal: AbortSignal,
): AsyncGenerator<AdkEvent> {
  const resp = await fetch('/run_sse', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream' },
    body: JSON.stringify({
      appName: req.appName,
      userId: req.userId,
      sessionId: req.sessionId,
      newMessage: { role: 'user', parts: [{ text: req.text }] },
      streaming: true,
    }),
    signal,
  });
  if (!resp.ok || !resp.body) {
    const body = await resp.text().catch(() => '');
    throw new Error(`run_sse failed: ${resp.status} ${resp.statusText}${body ? `: ${body}` : ''}`);
  }
  const reader = resp.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  let currentEvent = '';

  const parseLine = (line: string): AdkEvent | null => {
    const trimmed = line.trim();
    if (!trimmed) {
      currentEvent = '';
      return null;
    }
    if (trimmed.startsWith('event:')) {
      currentEvent = trimmed.slice(6).trim();
      return null;
    }
    if (trimmed.startsWith('data:')) {
      const payload = trimmed.slice(5).trimStart();
      if (!payload) return null;
      let parsed: unknown;
      try {
        parsed = JSON.parse(payload);
      } catch (e) {
        console.warn('failed to parse SSE event', payload, e);
        return null;
      }
      // ADK v2 emits `event: error` with `data: {"error": "..."}` on mid-stream errors.
      if (
        currentEvent === 'error' ||
        (parsed &&
          typeof parsed === 'object' &&
          'error' in parsed &&
          typeof (parsed as { error?: unknown }).error === 'string' &&
          !('author' in parsed))
      ) {
        const msg =
          parsed && typeof parsed === 'object' && 'error' in parsed
            ? String((parsed as { error: unknown }).error)
            : payload;
        throw new Error(msg);
      }
      return parsed as AdkEvent;
    }
    // ADK v0.1.0 compatibility: plain "Error while running agent: ..." line.
    if (trimmed.startsWith('Error ')) {
      throw new Error(trimmed);
    }
    return null;
  };

  while (true) {
    const { value, done } = await reader.read();
    if (done) {
      buffer += decoder.decode();
      if (buffer.trim()) {
        const ev = parseLine(buffer);
        if (ev) yield ev;
      }
      break;
    }
    buffer += decoder.decode(value, { stream: true });
    let nl: number;
    while ((nl = buffer.indexOf('\n')) >= 0) {
      const line = buffer.slice(0, nl);
      buffer = buffer.slice(nl + 1);
      const ev = parseLine(line);
      if (ev) yield ev;
    }
  }
}
