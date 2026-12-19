import { useEffect, useRef, useState, type KeyboardEvent } from 'react';

interface Props {
  disabled: boolean;
  busy: boolean;
  onSend: (text: string) => void;
  onAbort: () => void;
}

export function Composer({ disabled, busy, onSend, onAbort }: Props) {
  const [value, setValue] = useState('');
  const taRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    if (!disabled && !busy) taRef.current?.focus();
  }, [disabled, busy]);

  const submit = () => {
    const trimmed = value.trim();
    if (!trimmed || disabled || busy) return;
    onSend(trimmed);
    setValue('');
  };

  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
      e.preventDefault();
      submit();
    }
  };

  return (
    <form
      className="composer"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      <textarea
        ref={taRef}
        value={value}
        onChange={(e) => setValue(e.target.value)}
        onKeyDown={onKeyDown}
        rows={3}
        placeholder={
          disabled
            ? 'まずセッションを選択するか、+ New Session で作成してください'
            : 'メッセージを入力 (⌘/Ctrl + Enter で送信)'
        }
        disabled={disabled}
      />
      <div className="composer-actions">
        {busy ? (
          <button type="button" className="btn-secondary" onClick={onAbort}>
            停止
          </button>
        ) : (
          <button
            type="submit"
            className="btn-primary"
            disabled={disabled || value.trim() === ''}
          >
            送信
          </button>
        )}
      </div>
    </form>
  );
}
