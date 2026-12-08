import type { ReactNode } from 'react';
import { X } from 'lucide-react';

export function Button({
  children,
  onClick,
  variant = 'ghost',
  disabled,
  title,
  type = 'button',
  className = '',
}: {
  children: ReactNode;
  onClick?: () => void;
  variant?: 'primary' | 'ghost' | 'danger' | 'subtle';
  disabled?: boolean;
  title?: string;
  type?: 'button' | 'submit';
  className?: string;
}) {
  const styles = {
    primary: 'bg-blue-600 hover:bg-blue-500 text-white border-blue-500',
    ghost: 'bg-slate-800/60 hover:bg-slate-700/70 text-slate-200 border-slate-700',
    danger: 'bg-rose-950/60 hover:bg-rose-900/60 text-rose-300 border-rose-900',
    subtle: 'bg-transparent hover:bg-slate-800/70 text-slate-400 border-transparent',
  };
  return (
    <button
      type={type}
      title={title}
      disabled={disabled}
      onClick={onClick}
      className={`inline-flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs whitespace-nowrap transition-colors disabled:cursor-not-allowed disabled:opacity-40 ${styles[variant]} ${className}`}
    >
      {children}
    </button>
  );
}

export function Badge({
  children,
  tone = 'slate',
}: {
  children: ReactNode;
  tone?: 'slate' | 'blue' | 'green' | 'amber' | 'rose' | 'violet';
}) {
  const tones = {
    slate: 'bg-slate-700/40 text-slate-300 border-slate-600/50',
    blue: 'bg-blue-950/60 text-blue-300 border-blue-800/60',
    green: 'bg-emerald-950/60 text-emerald-300 border-emerald-800/60',
    amber: 'bg-amber-950/60 text-amber-300 border-amber-800/60',
    rose: 'bg-rose-950/60 text-rose-300 border-rose-800/60',
    violet: 'bg-violet-950/60 text-violet-300 border-violet-800/60',
  };
  return (
    <span
      className={`inline-flex items-center rounded border px-1.5 py-0.5 text-[10px] leading-none ${tones[tone]}`}
    >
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
    <label className="flex min-w-0 flex-col gap-1">
      <span className="text-[11px] text-slate-400">
        {label}
        {hint && <span className="ml-1 text-slate-600">{hint}</span>}
      </span>
      {children}
    </label>
  );
}

function Overlay({
  children,
  onClose,
  side,
}: {
  children: ReactNode;
  onClose: () => void;
  side?: boolean;
}) {
  return (
    <div className="fixed inset-0 z-50 flex" role="presentation">
      <div className="absolute inset-0 bg-black/65 backdrop-blur-[2px]" onClick={onClose} />
      <div
        className={`relative z-10 flex max-h-[92vh] flex-col overflow-hidden border border-slate-700/80 bg-[#0f1523] shadow-2xl ${
          side ? 'ml-auto w-full max-w-2xl rounded-l-xl' : 'm-auto w-full max-w-2xl rounded-xl'
        }`}
      >
        {children}
      </div>
    </div>
  );
}

export function Modal({
  title,
  children,
  onClose,
  footer,
}: {
  title: string;
  children: ReactNode;
  onClose: () => void;
  footer?: ReactNode;
}) {
  return (
    <Overlay onClose={onClose}>
      <div className="flex items-center justify-between border-b border-slate-800 px-4 py-2.5">
        <h2 className="text-sm font-semibold text-slate-100">{title}</h2>
        <button className="text-slate-500 hover:text-slate-200" onClick={onClose} aria-label="关闭">
          <X size={16} />
        </button>
      </div>
      <div className="overflow-y-auto px-4 py-3">{children}</div>
      {footer && (
        <div className="flex justify-end gap-2 border-t border-slate-800 px-4 py-2.5">{footer}</div>
      )}
    </Overlay>
  );
}

export function Drawer({
  title,
  children,
  onClose,
  footer,
}: {
  title: string;
  children: ReactNode;
  onClose: () => void;
  footer?: ReactNode;
}) {
  return (
    <Overlay onClose={onClose} side>
      <div className="flex items-center justify-between border-b border-slate-800 px-4 py-2.5">
        <h2 className="truncate text-sm font-semibold text-slate-100">{title}</h2>
        <button className="text-slate-500 hover:text-slate-200" onClick={onClose} aria-label="关闭">
          <X size={16} />
        </button>
      </div>
      <div className="overflow-y-auto px-4 py-3">{children}</div>
      {footer && (
        <div className="flex justify-end gap-2 border-t border-slate-800 px-4 py-2.5">{footer}</div>
      )}
    </Overlay>
  );
}

export function Empty({ text }: { text: string }) {
  return (
    <div className="flex flex-col items-center justify-center gap-1 py-16 text-slate-500">
      <span className="text-sm">{text}</span>
    </div>
  );
}

export function SectionTitle({ children, right }: { children: ReactNode; right?: ReactNode }) {
  return (
    <div className="mb-2 flex items-center justify-between">
      <h3 className="text-xs font-semibold tracking-wide text-slate-300 uppercase">{children}</h3>
      {right}
    </div>
  );
}
