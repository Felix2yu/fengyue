import { useEffect, useState } from 'react';

export type ThemeMode = 'light' | 'dark' | 'system';

const STORAGE_KEY = 'fengyue-theme';

export function readThemeMode(): ThemeMode {
  try {
    const value = localStorage.getItem(STORAGE_KEY);
    if (value === 'light' || value === 'dark' || value === 'system') return value;
  } catch {
    // localStorage 不可用时退回跟随系统
  }
  return 'system';
}

function prefersDark(): boolean {
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ?? true;
}

export function resolveTheme(mode: ThemeMode): 'light' | 'dark' {
  return mode === 'system' ? (prefersDark() ? 'dark' : 'light') : mode;
}

export function applyTheme(mode: ThemeMode) {
  const theme = resolveTheme(mode);
  const root = document.documentElement;
  root.dataset.theme = theme;
  root.style.colorScheme = theme;
  document
    .querySelector('meta[name="theme-color"]')
    ?.setAttribute('content', theme === 'dark' ? '#070b13' : '#f3f5fa');
}

export function useThemeMode() {
  const [mode, setMode] = useState<ThemeMode>(() => readThemeMode());

  useEffect(() => {
    applyTheme(mode);
    try {
      localStorage.setItem(STORAGE_KEY, mode);
    } catch {
      // 忽略持久化失败
    }
    const query = window.matchMedia('(prefers-color-scheme: dark)');
    const syncSystem = () => applyTheme(mode);
    query.addEventListener('change', syncSystem);
    const syncTabs = (event: StorageEvent) => {
      if (event.key === STORAGE_KEY) setMode(readThemeMode());
    };
    window.addEventListener('storage', syncTabs);
    return () => {
      query.removeEventListener('change', syncSystem);
      window.removeEventListener('storage', syncTabs);
    };
  }, [mode]);

  return [mode, setMode] as const;
}
