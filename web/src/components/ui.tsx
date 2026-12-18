import { useEffect, useRef, type ReactNode, type Ref } from 'react';
import { Loader2, Search, X } from 'lucide-react';

type Variant = 'primary' | 'secondary' | 'ghost' | 'danger' | 'subtle';

export function Button({
  children,
  onClick,
  variant = 'secondary',
  size = 'md',
  disabled,
  title,
  type = 'button',
  className = '',
  ref,
}: {
  children: ReactNode;
  onClick?: () => void;
  variant?: Variant;
  size?: 'sm' | 'md';
  disabled?: boolean;
  title?: string;
  type?: 'button' | 'submit';
  className?: string;
  ref?: Ref<HTMLButtonElement>;
}) {
  return (
    <button
      ref={ref}
      type={type}
      title={title}
      disabled={disabled}
      onClick={onClick}
      className={`btn btn--${variant} ${size === 'sm' ? 'btn--sm' : ''} ${className}`}
    >
      {children}
    </button>
  );
}

export function IconButton({
  children,
  onClick,
  title,
  active,
  disabled,
}: {
  children: ReactNode;
  onClick?: () => void;
  title?: string;
  active?: boolean;
  disabled?: boolean;
}) {
  return (
    <button
      type="button"
      title={title}
      aria-label={title}
      aria-pressed={active}
      disabled={disabled}
      onClick={onClick}
      className={`icon-btn ${active ? 'icon-btn--active' : ''}`}
    >
      {children}
    </button>
  );
}

export type Tone = 'slate' | 'blue' | 'green' | 'amber' | 'rose';

export function Badge({
  children,
  tone = 'slate',
  dot = false,
}: {
  children: ReactNode;
  tone?: Tone;
  dot?: boolean;
}) {
  return (
    <span className={`badge badge--${tone}`}>
      {dot && <span className="badge__dot" />}
      {children}
    </span>
  );
}

export function Field({
  label,
  children,
  hint,
}: {
  label: string;
  children: ReactNode;
  hint?: string;
}) {
  return (
    <label className="field">
      <span className="field__label">
        {label}
        {hint && <span className="text-[11px] font-normal text-ink-mute">{hint}</span>}
      </span>
      {children}
    </label>
  );
}

export function SearchField({
  value,
  onChange,
  placeholder,
  label,
  className = '',
}: {
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  /** 读屏名称；缺省回落到 placeholder，保证控件一定有可访问名称。 */
  label?: string;
  className?: string;
}) {
  return (
    <div className={`search-field ${className}`}>
      <Search size={14} className="search-field__icon" aria-hidden="true" />
      <input
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        aria-label={label ?? placeholder}
        className="search-field__input"
      />
    </div>
  );
}

function useOverlay(
  onClose: () => void,
  panelRef: React.RefObject<HTMLDivElement | null>,
  initialFocusRef?: React.RefObject<HTMLElement | null> | null,
) {
  // onClose 每次渲染都是新函数（父组件内联箭头函数很常见），不能作为 effect 依赖：
  // 否则弹窗内每敲一个字都会重跑 effect，焦点被退回面板甚至恢复给打开前的元素。
  const onCloseRef = useRef(onClose);
  useEffect(() => {
    onCloseRef.current = onClose;
  }, [onClose]);
  // 模态打开期间锁住背景滚动；嵌套 Overlay（如抽屉里再开确认框）关闭时各自恢复进入前的值。
  useEffect(() => {
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    return () => {
      document.body.style.overflow = previousOverflow;
    };
  }, []);
  useEffect(() => {
    // 打开时记住来源焦点并把焦点移入面板（或调用方指定的初始控件，如危险确认的「取消」）；
    // 关闭后恢复，键盘用户不会迷路。
    const previouslyFocused = document.activeElement as HTMLElement | null;
    const panel = panelRef.current;
    (initialFocusRef?.current ?? panel)?.focus();
    const handler = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        onCloseRef.current();
        return;
      }
      // 模态焦点陷阱：Tab 循环限制在面板内部（WCAG 2.4.3 / 2.1.2）。
      if (event.key !== 'Tab' || !panel) return;
      const focusables = Array.from(
        panel.querySelectorAll<HTMLElement>(
          'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])',
        ),
      );
      if (focusables.length === 0) {
        event.preventDefault();
        panel.focus();
        return;
      }
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      const active = document.activeElement;
      if (event.shiftKey && (active === first || active === panel)) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && active === last) {
        event.preventDefault();
        first.focus();
      }
    };
    window.addEventListener('keydown', handler);
    return () => {
      window.removeEventListener('keydown', handler);
      previouslyFocused?.focus?.();
    };
  }, [panelRef, initialFocusRef]);
}

export function Overlay({
  children,
  onClose,
  side,
  wide,
  centered,
  ariaLabel,
  initialFocusRef,
}: {
  children: ReactNode;
  onClose: () => void;
  side?: boolean;
  wide?: boolean;
  centered?: boolean;
  /** 对话框的可访问名称，Modal/Drawer 会传入标题。 */
  ariaLabel?: string;
  /** 打开时优先聚焦的控件（危险确认传「取消」按钮，避免回车键直接落到破坏性操作）。 */
  initialFocusRef?: React.RefObject<HTMLElement | null> | null;
}) {
  const panelRef = useRef<HTMLDivElement>(null);
  useOverlay(onClose, panelRef, initialFocusRef);
  return (
    <div className="overlay" role="presentation">
      <div className="overlay__backdrop" onClick={onClose} aria-hidden />
      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-label={ariaLabel ?? '对话框'}
        tabIndex={-1}
        className={`overlay__panel ${
          centered
            ? 'overlay__panel--detail'
            : side
              ? 'overlay__panel--side'
              : 'overlay__panel--center'
        } ${wide && !side && !centered ? 'overlay__panel--wide' : ''}`}
      >
        {children}
      </div>
    </div>
  );
}

function OverlayHeader({ title, onClose }: { title: string; onClose: () => void }) {
  return (
    <div className="modal-header">
      <h2 className="modal-header__title">{title}</h2>
      <button type="button" className="icon-btn" onClick={onClose} aria-label="关闭">
        <X size={15} aria-hidden="true" />
      </button>
    </div>
  );
}

export function Modal({
  title,
  children,
  onClose,
  footer,
  wide,
}: {
  title: string;
  children: ReactNode;
  onClose: () => void;
  footer?: ReactNode;
  wide?: boolean;
}) {
  return (
    <Overlay onClose={onClose} wide={wide} ariaLabel={title}>
      <OverlayHeader title={title} onClose={onClose} />
      <div className="modal-body">{children}</div>
      {footer && <div className="modal-footer">{footer}</div>}
    </Overlay>
  );
}

export function Drawer({
  title,
  children,
  onClose,
  footer,
  wide = true,
  centered = false,
}: {
  title: string;
  children: ReactNode;
  onClose: () => void;
  footer?: ReactNode;
  wide?: boolean;
  centered?: boolean;
}) {
  return (
    <Overlay onClose={onClose} side={!centered} wide={wide} centered={centered} ariaLabel={title}>
      <OverlayHeader title={title} onClose={onClose} />
      <div className="modal-body">{children}</div>
      {footer && <div className="modal-footer">{footer}</div>}
    </Overlay>
  );
}

export function Empty({ text, icon }: { text: string; icon?: ReactNode }) {
  return (
    <div className="empty">
      {icon && <div className="empty__icon">{icon}</div>}
      <span className="empty__text">{text}</span>
    </div>
  );
}

export function SectionTitle({ children, right }: { children: ReactNode; right?: ReactNode }) {
  return (
    <div className="section-title">
      <h3 className="section-title__text">{children}</h3>
      {right}
    </div>
  );
}

export function Spinner({ className = '' }: { className?: string }) {
  return <Loader2 size={14} className={`animate-spin ${className}`} aria-hidden="true" />;
}

/** 列表加载态：用 role=status 播报，图标本身是装饰。 */
export function Loading({ text = '加载中…' }: { text?: string }) {
  return (
    <div className="empty" role="status">
      <Spinner />
      <span className="empty__text">{text}</span>
    </div>
  );
}

/** 列表错误态：常驻可见 + role=alert 播报，不再只靠自动消失的 toast。 */
export function ErrorState({ text, onRetry }: { text: string; onRetry?: () => void }) {
  return (
    <div className="empty" role="alert">
      <span className="empty__text">{text}</span>
      {onRetry && (
        <Button variant="secondary" size="sm" onClick={onRetry}>
          重试
        </Button>
      )}
    </div>
  );
}

export function PageToolbar({ children }: { children: ReactNode }) {
  return <div className="page-toolbar">{children}</div>;
}

// Toggle 是一个紧凑的开关，用于布尔型热配置。
export function Toggle({
  checked,
  onChange,
  label,
  hint,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  label: string;
  hint?: string;
}) {
  return (
    <button
      type="button"
      aria-pressed={checked}
      onClick={() => onChange(!checked)}
      className={`toggle ${checked ? 'toggle--on' : ''}`}
    >
      <span className="toggle__track">
        <span className="toggle__thumb" />
      </span>
      <span className="min-w-0">
        <span className="toggle__label">{label}</span>
        {hint && <span className="toggle__hint">{hint}</span>}
      </span>
    </button>
  );
}
