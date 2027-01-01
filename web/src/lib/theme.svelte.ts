export type ThemeMode = 'light' | 'dark' | 'system';

const STORAGE_KEY = 'fengyue-theme';

function readThemeMode(): ThemeMode {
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

function resolveTheme(mode: ThemeMode): 'light' | 'dark' {
  return mode === 'system' ? (prefersDark() ? 'dark' : 'light') : mode;
}

function applyTheme(mode: ThemeMode) {
  const theme = resolveTheme(mode);
  const root = document.documentElement;
  root.dataset.theme = theme;
  root.style.colorScheme = theme;
  document
    .querySelector('meta[name="theme-color"]')
    ?.setAttribute('content', theme === 'dark' ? '#171713' : '#f2efe7');
}

/**
 * 主题状态（原 theme.ts 的 useThemeMode）：首屏由 app.html 的内联脚本画出，
 * 这里接管切换、系统偏好跟随、跨标签页同步与持久化。
 */
class ThemeStore {
  mode = $state<ThemeMode>(readThemeMode());

  constructor() {
    applyTheme(this.mode);
    window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
      applyTheme(this.mode);
    });
    window.addEventListener('storage', (event) => {
      if (event.key !== STORAGE_KEY) return;
      this.mode = readThemeMode();
      applyTheme(this.mode);
    });
  }

  setMode(next: ThemeMode): void {
    if (next === this.mode) return;
    this.mode = next;
    applyTheme(next);
    try {
      localStorage.setItem(STORAGE_KEY, next);
    } catch {
      // 忽略持久化失败
    }
  }
}

export const theme = new ThemeStore();
