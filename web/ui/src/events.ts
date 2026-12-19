import type { AdkEvent, UIMessage } from './types';

/**
 * Convert a sequence of AdkEvents into UI bubbles. Multiple consecutive
 * partial text events from the same author are folded into a single bubble
 * (text appended) so streaming feels continuous. When ADK emits the final
 * aggregated non-partial event for the same turn, it replaces the streaming
 * bubble's text and marks it done (avoiding duplicate text).
 */
export function applyEvent(messages: UIMessage[], event: AdkEvent): UIMessage[] {
  const parts = event.content?.parts ?? [];
  let next = messages;

  // Function calls / responses (a turn may contain multiple parallel calls).
  const functionCalls = parts.flatMap((p) => (p.functionCall ? [p.functionCall] : []));
  if (functionCalls.length > 0) {
    next = finalizeStreaming(next, event.author);
    return [
      ...next,
      ...functionCalls.map((fc, i) => ({
        kind: 'tool-call' as const,
        id: functionCalls.length === 1 ? event.id : `${event.id}-fc-${i}`,
        author: event.author,
        name: fc.name,
        args: fc.args ?? {},
        status: 'done' as const,
      })),
    ];
  }

  const functionResponses = parts.flatMap((p) =>
    p.functionResponse ? [p.functionResponse] : [],
  );
  if (functionResponses.length > 0) {
    next = finalizeStreaming(next, event.author);
    return [
      ...next,
      ...functionResponses.map((fr, i) => ({
        kind: 'tool-response' as const,
        id: functionResponses.length === 1 ? event.id : `${event.id}-fr-${i}`,
        author: event.author,
        name: fr.name,
        response: fr.response ?? {},
        status: 'done' as const,
      })),
    ];
  }

  const text = parts
    .filter((p) => !p.thought)
    .map((p) => p.text ?? '')
    .join('');

  if (!text) {
    if (event.errorMessage || event.errorCode) {
      next = finalizeStreaming(next, event.author);
      const errText = event.errorMessage || `エラー (${event.errorCode})`;
      return [
        ...next,
        {
          kind: 'agent',
          id: event.id,
          author: event.author || 'system',
          text: errText,
          status: 'failed',
          errorMessage: errText,
        },
      ];
    }
    // Empty content with turnComplete only — finalize the streaming bubble.
    if (event.turnComplete && !event.partial) {
      return finalizeStreaming(next, event.author);
    }
    return next;
  }

  const last = next[next.length - 1];
  const isSameStreaming =
    last &&
    last.kind === 'agent' &&
    last.author === event.author &&
    last.status === 'streaming';

  if (event.partial) {
    // Keep status as 'streaming' even when turnComplete=true on the final
    // chunk, because ADK's streamingResponseAggregator emits a follow-up
    // non-partial event containing the aggregated text.
    if (isSameStreaming) {
      return [
        ...next.slice(0, -1),
        { ...last, text: last.text + text, status: 'streaming' },
      ];
    }
    return [
      ...next,
      {
        kind: 'agent',
        id: event.id,
        author: event.author,
        text,
        status: 'streaming',
      },
    ];
  }

  // Non-partial event: either the aggregated summary of a streamed turn
  // (replace the streaming bubble) or a standalone non-streamed message.
  if (isSameStreaming) {
    return [
      ...next.slice(0, -1),
      { ...last, id: event.id, text, status: 'done' },
    ];
  }

  return [
    ...next,
    {
      kind: 'agent',
      id: event.id,
      author: event.author,
      text,
      status: 'done',
    },
  ];
}

function finalizeStreaming(messages: UIMessage[], author: string): UIMessage[] {
  const last = messages[messages.length - 1];
  if (last && last.kind === 'agent' && last.author === author && last.status === 'streaming') {
    return [...messages.slice(0, -1), { ...last, status: 'done' }];
  }
  return messages;
}

/** Mark any lingering streaming bubbles as done (called when an SSE stream ends). */
export function finalizeAllStreaming(messages: UIMessage[]): UIMessage[] {
  let changed = false;
  const next = messages.map((m) => {
    if (m.status === 'streaming') {
      changed = true;
      return { ...m, status: 'done' as const };
    }
    return m;
  });
  return changed ? next : messages;
}

/** Re-hydrate UI messages from a session loaded from the server. */
export function eventsToMessages(events: AdkEvent[]): UIMessage[] {
  let acc: UIMessage[] = [];
  for (const ev of events) {
    if (ev.author === 'user') {
      const text = (ev.content?.parts ?? []).map((p) => p.text ?? '').join('');
      acc.push({ kind: 'user', id: ev.id, text, status: 'done' });
      continue;
    }
    acc = applyEvent(acc, ev);
  }
  // Any trailing 'streaming' entries from the rehydrate path become 'done'.
  return finalizeAllStreaming(acc);
}
