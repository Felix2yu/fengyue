import { useEffect, type ReactNode } from 'react';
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
}: {
  children: ReactNode;
  onClick?: () => void;
  variant?: Variant;
  size?: 'sm' | 'md';
  disabled?: boolean;
  title?: string;
  type?: 'button' | 'submit';
  className?: string;
}) {
  return (
    <button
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
  className = '',
}: {
  value: string;
  onChange: (value: string) => void;
  placeholder?: string;
  className?: string;
}) {
  return (
    <div className={`search-field ${className}`}>
      <Search size={14} className="search-field__icon" />
      <input
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        className="search-field__input"
      />
    </div>
  );
}

function useOverlay(onClose: () => void) {
  useEffect(() => {
    const handler = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', handler);
    return () => window.removeEventListener('keydown', handler);
  }, [onClose]);
}

export function Overlay({
  children,
  onClose,
  side,
  wide,
  centered,
}: {
  children: ReactNode;
  onClose: () => void;
  side?: boolean;
  wide?: boolean;
  centered?: boolean;
}) {
  useOverlay(onClose);
  return (
    <div className="overlay" role="presentation">
      <div className="overlay__backdrop" onClick={onClose} aria-hidden />
      <div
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
      <button className="icon-btn" onClick={onClose} aria-label="关闭">
        <X size={15} />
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
    <Overlay onClose={onClose} wide={wide}>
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
    <Overlay onClose={onClose} side={!centered} wide={wide} centered={centered}>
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
  return <Loader2 size={14} className={`animate-spin ${className}`} />;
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
