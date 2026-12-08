import { useCallback, useState, type ReactNode } from 'react';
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

  const ask = useCallback((next: ConfirmOptions) => {
    setOptions(next);
  }, []);

  const close = useCallback(() => {
    if (!busy) setOptions(null);
  }, [busy]);

  const element = options ? (
    <Overlay onClose={close}>
      <div className="px-5 pt-4 pb-2">
        <h2 className="text-[14px] font-semibold text-ink">{options.title}</h2>
        {options.description && (
          <div className="mt-2 text-[12.5px] leading-6 text-ink-soft">{options.description}</div>
        )}
      </div>
      <div className="flex justify-end gap-2 border-t border-line bg-canvas/40 px-5 py-3">
        <Button onClick={close} disabled={busy}>
          取消
        </Button>
        <Button
          variant={options.danger === false ? 'primary' : 'danger'}
          disabled={busy}
          onClick={() => {
            void (async () => {
              setBusy(true);
              try {
                await options.action();
                setOptions(null);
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
