import { useCallback, useRef, useState, type ReactNode } from 'react';
import { Button, Overlay, Spinner } from './components/ui';

export interface ConfirmOptions {
  title: string;
  description?: ReactNode;
  confirmLabel?: string;
  /** 默认按危险操作呈现，普通操作传 false。 */
  danger?: boolean;
  action: () => void | Promise<void>;
}

/**
 * 统一的二次确认：危险操作不再散落 window.confirm，措辞与按钮层级保持一致。
 * 独立成文件是为了让 components/ui.tsx 只导出组件（Fast Refresh 的前提），
 * 同时让 hook 与组件各自获得稳定的热更新边界。
 */
export function useConfirm() {
  const [options, setOptions] = useState<ConfirmOptions | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  // 危险确认打开时焦点落在「取消」而不是破坏性主按钮（批次 3/4 统一契约）。
  const cancelRef = useRef<HTMLButtonElement>(null);

  const ask = useCallback((next: ConfirmOptions) => {
    setError('');
    setOptions(next);
  }, []);

  const close = useCallback(() => {
    if (!busy) setOptions(null);
  }, [busy]);

  const element = options ? (
    <Overlay onClose={close} ariaLabel={options.title} initialFocusRef={cancelRef}>
      <div className="px-5 pt-4 pb-2">
        <h2 className="text-[14px] font-semibold text-ink">{options.title}</h2>
        {options.description && (
          <div className="mt-2 text-[12.5px] leading-6 text-ink-soft">{options.description}</div>
        )}
        {/* action 抛错时就地显示，不再吞成未处理的 Promise 静默失败。 */}
        {error && (
          <div role="alert" className="mt-2 text-[12px] leading-5 text-rose-ink">
            {error}
          </div>
        )}
      </div>
      <div className="flex justify-end gap-2 border-t border-line bg-canvas/40 px-5 py-3">
        <Button ref={cancelRef} onClick={close} disabled={busy}>
          取消
        </Button>
        <Button
          variant={options.danger === false ? 'primary' : 'danger'}
          disabled={busy}
          onClick={() => {
            void (async () => {
              setBusy(true);
              setError('');
              try {
                await options.action();
                setOptions(null);
              } catch (err) {
                setError((err as Error).message || '操作失败，请重试');
              } finally {
                setBusy(false);
              }
            })();
          }}
        >
          {busy ? <Spinner /> : null}
          {options.confirmLabel ?? '确认'}
        </Button>
      </div>
    </Overlay>
  ) : null;

  return { ask, element };
}
