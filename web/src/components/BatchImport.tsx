import { useState } from 'react';
import { CheckCircle2, ListPlus, TriangleAlert } from 'lucide-react';
import { api } from '../api';
import { Badge, Button, Field, Modal, Spinner } from './ui';

interface ImportResult {
  created: { number: string; id: number }[];
  existed: { number: string; id: number }[];
  invalid: { line: string; reason: string }[];
  queued: number;
  total: number;
}

const example = `ABC-123
SSIS-001
FC2-PPV-1234567
123456-789`;

/** 多行番号粘贴导入：一次建档多条，并把逐行结果如实回报。 */
export function BatchImportModal({
  onClose,
  onDone,
  notify,
}: {
  onClose: () => void;
  onDone?: () => void;
  notify: (text: string) => void;
}) {
  const [text, setText] = useState('');
  const [scrape, setScrape] = useState(true);
  const [contentType, setContentType] = useState('');
  const [region, setRegion] = useState('');
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<ImportResult | null>(null);

  const lines = text
    .split('\n')
    .map((line) => line.trim())
    .filter(Boolean);

  const submit = async () => {
    if (lines.length === 0) {
      notify('请先粘贴番号，每行一个');
      return;
    }
    setBusy(true);
    try {
      const res = await api<ImportResult>('/api/metadata/import', {
        method: 'POST',
        body: JSON.stringify({
          text,
          scrape,
          content_type: contentType || undefined,
          region: region || undefined,
        }),
      });
      setResult(res);
      setText('');
      onDone?.();
    } catch (err) {
      notify((err as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      title="添加影片"
      onClose={onClose}
      footer={
        result ? (
          <>
            <Button onClick={onClose}>关闭</Button>
            <Button variant="primary" onClick={() => setResult(null)}>
              继续添加
            </Button>
          </>
        ) : (
          <>
            <Button onClick={onClose}>取消</Button>
            <Button variant="primary" disabled={busy} onClick={() => void submit()}>
              {busy ? <Spinner /> : <ListPlus size={14} />} 导入 {lines.length || ''} 条
            </Button>
          </>
        )
      }
    >
      {result ? (
        <div className="flex flex-col gap-3">
          <div className="grid grid-cols-3 gap-2">
            {[
              ['新建条目', result.created.length, 'green'],
              ['已存在', result.existed.length, 'slate'],
              ['无法识别', result.invalid.length, 'rose'],
            ].map(([label, value, tone]) => (
              <div
                key={String(label)}
                className="rounded-xl border border-line bg-tint px-3 py-2.5 text-center"
              >
                <div className="text-[20px] leading-none font-semibold text-ink tabular-nums">
                  {String(value)}
                </div>
                <div className="mt-1 text-[10.5px] text-ink-mute">
                  <Badge tone={tone as 'green' | 'slate' | 'rose'}>{String(label)}</Badge>
                </div>
              </div>
            ))}
          </div>
          <div className="flex items-center gap-2 text-[12px] text-ink-soft">
            <CheckCircle2 size={13} className="text-emerald-ink" />
            已入队刮削 <span className="font-mono text-ink">{result.queued}</span>{' '}
            条，可在「任务」页看进度
          </div>
          {result.created.length > 0 && (
            <Field label="新建" hint={`${result.created.length} 条`}>
              <div className="flex flex-wrap gap-1">
                {result.created.map((item) => (
                  <code
                    key={item.id}
                    className="rounded bg-tint-strong px-1.5 py-0.5 font-mono text-[11px] text-accent-ink"
                  >
                    {item.number}
                  </code>
                ))}
              </div>
            </Field>
          )}
          {result.existed.length > 0 && (
            <Field label="已存在（跳过建档）" hint={`${result.existed.length} 条`}>
              <div className="flex flex-wrap gap-1">
                {result.existed.map((item) => (
                  <code
                    key={item.id}
                    className="rounded bg-tint-strong px-1.5 py-0.5 font-mono text-[11px] text-ink-soft"
                  >
                    {item.number}
                  </code>
                ))}
              </div>
            </Field>
          )}
          {result.invalid.length > 0 && (
            <div className="rounded-xl border border-rose-500/25 bg-rose-500/[0.06] p-3">
              <div className="mb-1.5 flex items-center gap-1.5 text-[11.5px] font-medium text-rose-ink">
                <TriangleAlert size={12} /> 以下内容未能建档
              </div>
              <div className="flex flex-col gap-1">
                {result.invalid.map((item, index) => (
                  <div key={`${item.line}-${index}`} className="text-[11px] leading-4">
                    <code className="font-mono text-ink-soft">{item.line}</code>
                    <span className="ml-2 text-ink-mute">{item.reason}</span>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      ) : (
        <div className="flex flex-col gap-3">
          <Field label="番号" hint="每行一个，可直接粘贴 txt / CSV 中的一列；重复行自动去重">
            <textarea
              value={text}
              onChange={(event) => setText(event.target.value)}
              onKeyDown={(event) => {
                if ((event.metaKey || event.ctrlKey) && event.key === 'Enter') {
                  event.preventDefault();
                  void submit();
                }
              }}
              rows={8}
              spellCheck={false}
              placeholder={example}
              className="w-full resize-none font-mono text-[12.5px] leading-6"
              autoFocus
            />
          </Field>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
            <label className="flex cursor-pointer items-start gap-2 rounded-xl border border-line px-3 py-2">
              <input
                type="checkbox"
                checked={scrape}
                onChange={(event) => setScrape(event.target.checked)}
                className="mt-0.5"
              />
              <span>
                <span className="block text-[12px] font-medium text-ink">导入后自动刮削</span>
                <span className="block text-[10.5px] text-ink-mute">
                  关闭则只建档，之后可在片库多选重新刮削
                </span>
              </span>
            </label>
            <label className="flex flex-col gap-1 rounded-xl border border-line px-3 py-2">
              <span className="text-[12px] font-medium text-ink">产地</span>
              <select
                value={region}
                onChange={(event) => setRegion(event.target.value)}
                className="w-full"
              >
                <option value="">默认（日本）</option>
                <option value="jp">日本</option>
                <option value="cn">国产</option>
                <option value="western">欧美</option>
              </select>
            </label>
            <label className="flex flex-col gap-1 rounded-xl border border-line px-3 py-2">
              <span className="text-[12px] font-medium text-ink">内容类型</span>
              <select
                value={contentType}
                onChange={(event) => setContentType(event.target.value)}
                className="w-full"
              >
                <option value="">自动识别</option>
                <option value="censored">有码</option>
                <option value="uncensored">无码</option>
              </select>
            </label>
          </div>
          <div className="text-[11px] leading-5 text-ink-mute">
            单次最多 500 行。番号需可识别（如 ABC-123、SSIS-001、123456-789），
            无法识别的行会在导入结果里逐条列出。
          </div>
        </div>
      )}
    </Modal>
  );
}
