import { useCallback, useEffect, useState } from 'react';

function readParams(): URLSearchParams {
  return new URLSearchParams(window.location.search);
}

/**
 * 把页面筛选/选中状态放进当前 URL 查询串，刷新或前进后退都能恢复。
 * 只改查询串，不新增历史记录，避免逐字输入把后退栈撑满。
 */
export function useUrlParams(): [
  URLSearchParams,
  (patch: Record<string, string | number | boolean | null | undefined>) => void,
] {
  const [params, setParams] = useState<URLSearchParams>(readParams);

  useEffect(() => {
    const sync = () => setParams(readParams());
    window.addEventListener('popstate', sync);
    return () => window.removeEventListener('popstate', sync);
  }, []);

  const update = useCallback(
    (patch: Record<string, string | number | boolean | null | undefined>) => {
      const next = new URLSearchParams(window.location.search);
      for (const [key, value] of Object.entries(patch)) {
        if (value === undefined || value === null || value === '') next.delete(key);
        else next.set(key, String(value));
      }
      const search = next.toString();
      const target = `${window.location.pathname}${search ? `?${search}` : ''}${window.location.hash}`;
      if (
        target !== `${window.location.pathname}${window.location.search}${window.location.hash}`
      ) {
        window.history.replaceState(window.history.state, '', target);
      }
      setParams(next);
    },
    [],
  );

  return [params, update];
}
