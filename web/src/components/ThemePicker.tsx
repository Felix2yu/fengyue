import { Monitor, Moon, Sun } from 'lucide-react';
import type { ThemeMode } from '../theme';

const options: { id: ThemeMode; label: string; icon: typeof Sun }[] = [
  { id: 'light', label: '浅色', icon: Sun },
  { id: 'dark', label: '暗色', icon: Moon },
  { id: 'system', label: '跟随系统', icon: Monitor },
];

export function ThemePicker({
  mode,
  onChange,
  compact = false,
}: {
  mode: ThemeMode;
  onChange: (mode: ThemeMode) => void;
  compact?: boolean;
}) {
  return (
    <div
      role="group"
      aria-label="外观主题"
      className={`inline-flex items-center rounded-[10px] border border-line bg-tint p-0.5 ${
        compact ? 'gap-0' : 'gap-0.5'
      }`}
    >
      {options.map(({ id, label, icon: Icon }) => {
        const active = mode === id;
        return (
          <button
            key={id}
            type="button"
            title={label}
            aria-label={label}
            aria-pressed={active}
            onClick={() => onChange(id)}
            className={`inline-flex items-center justify-center gap-1.5 rounded-lg font-medium transition-colors ${
              compact ? 'h-7 w-7' : 'px-2.5 py-1.5 text-[12px]'
            } ${
              active
                ? 'bg-tint-active text-accent-ink'
                : 'text-ink-mute hover:text-ink hover:bg-tint-strong'
            }`}
          >
            <Icon size={compact ? 14 : 13} />
            {!compact && <span>{label}</span>}
          </button>
        );
      })}
    </div>
  );
}
