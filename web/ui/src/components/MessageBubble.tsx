import { useState } from 'react';
import type { UIMessage } from '../types';

interface Props {
  message: UIMessage;
}

export function MessageBubble({ message }: Props) {
  switch (message.kind) {
    case 'user':
      return <UserBubble m={message} />;
    case 'agent':
      return <AgentBubble m={message} />;
    case 'tool-call':
      return <ToolCallBubble m={message} />;
    case 'tool-response':
      return <ToolResponseBubble m={message} />;
  }
}

function UserBubble({ m }: { m: Extract<UIMessage, { kind: 'user' }> }) {
  return (
    <div className={'bubble user status-' + m.status}>
      <div className="bubble-body">{m.text}</div>
      {m.status === 'pending' && <Spinner label="送信中…" />}
      {m.status === 'failed' && (
        <div className="bubble-error">
          <span>送信に失敗: {m.errorMessage}</span>
          {m.retry && (
            <button className="btn-link" onClick={m.retry}>
              リトライ
            </button>
          )}
        </div>
      )}
    </div>
  );
}

function AgentBubble({ m }: { m: Extract<UIMessage, { kind: 'agent' }> }) {
  return (
    <div className={'bubble agent status-' + m.status}>
      <div className="bubble-author">{m.author}</div>
      <div className="bubble-body">
        {m.text}
        {m.status === 'streaming' && <span className="caret" aria-hidden="true">▍</span>}
      </div>
    </div>
  );
}

function ToolCallBubble({ m }: { m: Extract<UIMessage, { kind: 'tool-call' }> }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="bubble tool tool-call">
      <button className="tool-head" onClick={() => setOpen((v) => !v)}>
        <span className="tool-icon">↪</span> tool call: <code>{m.name}</code>
        <span className="tool-toggle">{open ? '▾' : '▸'}</span>
      </button>
      {open && <pre className="tool-body">{JSON.stringify(m.args, null, 2)}</pre>}
    </div>
  );
}

function ToolResponseBubble({ m }: { m: Extract<UIMessage, { kind: 'tool-response' }> }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="bubble tool tool-response">
      <button className="tool-head" onClick={() => setOpen((v) => !v)}>
        <span className="tool-icon">↩</span> tool result: <code>{m.name}</code>
        <span className="tool-toggle">{open ? '▾' : '▸'}</span>
      </button>
      {open && <pre className="tool-body">{JSON.stringify(m.response, null, 2)}</pre>}
    </div>
  );
}

function Spinner({ label }: { label: string }) {
  return (
    <span className="spinner" role="status" aria-label={label}>
      <span className="dot" />
      <span className="dot" />
      <span className="dot" />
    </span>
  );
}
