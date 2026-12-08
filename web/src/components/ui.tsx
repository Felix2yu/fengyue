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
  const styles: Record<Variant, string> = {
    primary:
      'border-transparent bg-gradient-to-b from-indigo-500 to-indigo-600 text-white shadow-[0_6px_18px_-10px_rgb(99_102_241/0.9)] hover:from-indigo-400 hover:to-indigo-500',
    secondary: 'border-line bg-tint text-ink hover:border-line-strong hover:bg-tint-strong',
    ghost: 'border-transparent text-ink-soft hover:bg-tint-strong hover:text-ink',
    danger:
      'border-rose-500/25 bg-rose-500/10 text-rose-ink hover:border-rose-500/40 hover:bg-rose-500/15',
    subtle: 'border-transparent text-ink-mute hover:bg-tint-strong hover:text-ink',
  };
  return (
    <button
      type={type}
      title={title}
      disabled={disabled}
      onClick={onClick}
      className={`inline-flex shrink-0 items-center justify-center gap-1.5 rounded-[10px] border font-medium whitespace-nowrap transition-colors disabled:opacity-40 ${
        size === 'sm' ? 'px-2.5 py-1 text-[12px]' : 'px-3 py-1.5 text-[13px]'
      } ${styles[variant]} ${className}`}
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
      disabled={disabled}
      onClick={onClick}
      className={`inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-[10px] border transition-colors disabled:opacity-40 ${
        active
          ? 'border-indigo-400/40 bg-indigo-500/15 text-accent-ink'
          : 'border-line bg-tint text-ink-soft hover:border-line-strong hover:bg-tint-strong hover:text-ink'
      }`}
    >
      {children}
    </button>
  );
}

export type Tone = 'slate' | 'blue' | 'green' | 'amber' | 'rose' | 'violet';

export function Badge({
  children,
  tone = 'slate',
  dot = false,
}: {
  children: ReactNode;
  tone?: Tone;
  dot?: boolean;
}) {
  const tones: Record<Tone, string> = {
    slate: 'bg-tint-strong text-ink-soft border-line',
    blue: 'bg-indigo-500/12 text-accent-ink border-indigo-400/25',
    green: 'bg-emerald-500/12 text-emerald-ink border-emerald-400/25',
    amber: 'bg-amber-500/12 text-amber-ink border-amber-400/25',
    rose: 'bg-rose-500/12 text-rose-ink border-rose-400/25',
    violet: 'bg-violet-500/12 text-violet-ink border-violet-400/25',
  };
  const dots: Record<Tone, string> = {
    slate: 'bg-slate-400',
    blue: 'bg-indigo-400',
    green: 'bg-emerald-400',
    amber: 'bg-amber-400',
    rose: 'bg-rose-400',
    violet: 'bg-violet-400',
  };
  return (
    <span
      className={`inline-flex items-center gap-1 rounded-md border px-1.5 py-0.5 text-[11px] leading-none font-medium whitespace-nowrap ${tones[tone]}`}
    >
      {dot && <span className={`h-1.5 w-1.5 rounded-full ${dots[tone]}`} />}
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
    <label className="flex min-w-0 flex-col gap-1.5">
      <span className="flex items-baseline gap-1.5 text-[12px] font-medium text-ink-soft">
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
    <div className={`relative ${className}`}>
      <Search
        size={14}
        className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-ink-mute"
      />
      <input
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
        className="w-full pr-3 pl-8"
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
}: {
  children: ReactNode;
  onClose: () => void;
  side?: boolean;
  wide?: boolean;
}) {
  useOverlay(onClose);
  return (
    <div className="fixed inset-0 z-50 flex" role="presentation">
      <div
        className="absolute inset-0 bg-overlay/75 backdrop-blur-sm"
        onClick={onClose}
        aria-hidden
      />
      <div
        className={`animate-[fade-up_0.2s_ease-out] relative z-10 flex max-h-[92vh] flex-col overflow-hidden border border-line bg-surface shadow-2xl ${
          side
            ? `ml-auto h-full max-h-full w-full rounded-l-2xl ${wide ? 'max-w-3xl' : 'max-w-2xl'}`
            : `m-auto w-full rounded-2xl ${wide ? 'max-w-3xl' : 'max-w-2xl'}`
        }`}
      >
        {children}
      </div>
    </div>
  );
}

function OverlayHeader({ title, onClose }: { title: string; onClose: () => void }) {
  return (
    <div className="flex items-center justify-between gap-3 border-b border-line px-5 py-3.5">
      <h2 className="truncate text-[15px] font-semibold text-ink">{title}</h2>
      <button
        className="rounded-lg p-1.5 text-ink-mute transition-colors hover:bg-tint-strong hover:text-ink"
        onClick={onClose}
        aria-label="关闭"
      >
        <X size={16} />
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
      <div className="min-h-0 flex-1 overflow-y-auto px-5 pt-4 pb-8">{children}</div>
      {footer && (
        <div className="flex justify-end gap-2 border-t border-line bg-canvas/40 px-5 py-3">
          {footer}
        </div>
      )}
    </Overlay>
  );
}

export function Drawer({
  title,
  children,
  onClose,
  footer,
  wide = true,
}: {
  title: string;
  children: ReactNode;
  onClose: () => void;
  footer?: ReactNode;
  wide?: boolean;
}) {
  return (
    <Overlay onClose={onClose} side wide={wide}>
      <OverlayHeader title={title} onClose={onClose} />
      <div className="min-h-0 flex-1 overflow-y-auto px-5 pt-4 pb-8">{children}</div>
      {footer && (
        <div className="flex flex-wrap justify-end gap-2 border-t border-line bg-canvas/40 px-5 py-3">
          {footer}
        </div>
      )}
    </Overlay>
  );
}

export function Empty({ text, icon }: { text: string; icon?: ReactNode }) {
  return (
    <div className="flex flex-col items-center justify-center gap-3 px-6 py-20 text-center">
      {icon && (
        <div className="flex h-12 w-12 items-center justify-center rounded-2xl border border-line bg-tint text-ink-mute">
          {icon}
        </div>
      )}
      <span className="text-[13px] text-ink-mute">{text}</span>
    </div>
  );
}

export function SectionTitle({ children, right }: { children: ReactNode; right?: ReactNode }) {
  return (
    <div className="mb-3 flex items-center justify-between gap-2">
      <h3 className="text-[11px] font-semibold tracking-[0.12em] text-ink-mute uppercase">
        {children}
      </h3>
      {right}
    </div>
  );
}

export function Spinner({ className = '' }: { className?: string }) {
  return <Loader2 size={14} className={`animate-spin ${className}`} />;
}

export function PageToolbar({ children }: { children: ReactNode }) {
  return (
    <div className="panel flex shrink-0 flex-wrap items-center gap-2 px-3 py-2.5">{children}</div>
  );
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
      onClick={() => onChange(!checked)}
      className={`flex items-start gap-2.5 rounded-xl border px-3 py-2 text-left transition-colors ${
        checked ? 'border-indigo-400/40 bg-indigo-500/[0.07]' : 'border-line bg-tint'
      }`}
    >
      <span
        className={`mt-0.5 flex h-4 w-7 shrink-0 items-center rounded-full p-0.5 transition-colors ${
          checked ? 'bg-indigo-500' : 'bg-line-strong'
        }`}
      >
        <span
          className={`h-3 w-3 rounded-full bg-white transition-transform ${
            checked ? 'translate-x-3' : ''
          }`}
        />
      </span>
      <span className="min-w-0">
        <span className="block text-[12px] font-medium text-ink">{label}</span>
        {hint && <span className="block text-[10.5px] leading-4 text-ink-mute">{hint}</span>}
      </span>
    </button>
  );
}
