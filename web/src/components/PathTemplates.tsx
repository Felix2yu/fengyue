import { useRef, useState } from 'react';
import { AlertTriangle, Braces, RotateCcw } from 'lucide-react';
import {
  renderTemplate,
  sampleFields,
  templateIssues,
  templateSlots,
  templateVariables,
} from '../templates';
import { Badge, Button, SectionTitle } from './ui';

export function PathTemplates({
  value,
  defaults,
  onChange,
  allowEmpty = false,
  emptyHint = '留空则使用全局默认模板',
}: {
  value: Record<string, string>;
  defaults: Record<string, string>;
  onChange: (next: Record<string, string>) => void;
  /** 媒体库可留空继承全局默认；全局默认不可留空。 */
  allowEmpty?: boolean;
  emptyHint?: string;
}) {
  const [active, setActive] = useState('video');
  const [missingPreview, setMissingPreview] = useState(false);
  const refs = useRef<Record<string, HTMLInputElement | null>>({});

  const fields = missingPreview
    ? { ...sampleFields, studio: '', cd: '', sub: '', actor: '', definition: '' }
    : sampleFields;

  const update = (key: string, next: string) => {
    onChange({ ...value, [key]: next });
  };

  const insert = (token: string) => {
    const input = refs.current[active];
    const current = value[active] ?? '';
    if (!input) {
      update(active, current + token);
      return;
    }
    const start = input.selectionStart ?? current.length;
    const end = input.selectionEnd ?? current.length;
    const next = current.slice(0, start) + token + current.slice(end);
    update(active, next);
    requestAnimationFrame(() => {
      input.focus();
      const caret = start + token.length;
      input.setSelectionRange(caret, caret);
    });
  };

  return (
    <div className="flex flex-col gap-3">
      <div className="rounded-xl border border-line/60 bg-canvas/40 px-3 py-2 text-[11px] leading-5 text-ink-mute">
        模板是相对「整理目标位置」的路径，用变量拼装。方括号{' '}
        <code className="rounded bg-tint-strong px-1 font-mono text-[10.5px]">[ ]</code>{' '}
        内是可选组：组内变量全为空时整段省略；
        <code className="rounded bg-tint-strong px-1 font-mono text-[10.5px]">
          &#123;x?&#125;
        </code>{' '}
        表示该变量为空时连分隔符一起省略。缺失的非可选变量输出 Unknown。
      </div>

      {templateSlots.map((slot) => {
        const tpl = value[slot.key] ?? '';
        const fallback = defaults[slot.key] ?? '';
        const effective = tpl.trim() === '' ? fallback : tpl;
        const issues = templateIssues(slot.key, effective);
        const preview = renderTemplate(effective, fields);
        return (
          <div key={slot.key} className="rounded-xl border border-line bg-tint/60 p-3">
            <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
              <span className="text-[12.5px] font-medium text-ink">{slot.label}</span>
              <span className="font-mono text-[10.5px] text-ink-mute">{slot.key}</span>
              <span className="text-[10.5px] text-ink-mute">{slot.desc}</span>
              <div className="ml-auto inline-flex items-center gap-2">
                {fallback && tpl.trim() === '' ? (
                  <button
                    className="inline-flex items-center gap-1 text-[10.5px] text-ink-mute transition-colors hover:text-accent-ink"
                    onClick={() => update(slot.key, fallback)}
                    title="把默认模板填进输入框，再按需修改"
                  >
                    <Braces size={10} /> 填入默认
                  </button>
                ) : null}
                {(tpl.trim() !== '' && tpl !== fallback) || (allowEmpty && tpl !== '') ? (
                  <button
                    className="inline-flex items-center gap-1 text-[10.5px] text-ink-mute transition-colors hover:text-accent-ink"
                    onClick={() => update(slot.key, allowEmpty ? '' : fallback)}
                    title={allowEmpty ? '改用全局默认' : '恢复默认'}
                  >
                    <RotateCcw size={10} /> {allowEmpty ? '用全局默认' : '恢复默认'}
                  </button>
                ) : null}
              </div>
            </div>
            <input
              aria-label={`路径模板 ${slot.key}`}
              ref={(node) => {
                refs.current[slot.key] = node;
              }}
              value={tpl}
              onChange={(event) => update(slot.key, event.target.value)}
              onFocus={() => setActive(slot.key)}
              placeholder={fallback || emptyHint}
              spellCheck={false}
              className="mt-2 w-full font-mono text-[11.5px]"
            />
            <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-[10.5px] text-ink-mute">
              <span>落盘预览</span>
              <code className="min-w-0 break-all rounded bg-canvas/60 px-1.5 py-0.5 font-mono text-ink-soft">
                {preview || '（空）'}
              </code>
            </div>
            {issues.length > 0 && (
              <div className="mt-1.5 flex flex-col gap-0.5">
                {issues.map((issue) => (
                  <span
                    key={issue}
                    className="inline-flex items-center gap-1 text-[10.5px] leading-4 text-amber-ink"
                  >
                    <AlertTriangle size={10} /> {issue}
                  </span>
                ))}
              </div>
            )}
          </div>
        );
      })}

      <div>
        <SectionTitle
          right={
            <label className="flex items-center gap-1.5 text-[10.5px] text-ink-mute">
              <input
                type="checkbox"
                checked={missingPreview}
                onChange={(event) => setMissingPreview(event.target.checked)}
              />
              按缺字段预览
            </label>
          }
        >
          可用变量 · 点选插入到「{templateSlots.find((slot) => slot.key === active)?.label}」
        </SectionTitle>
        <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
          {templateVariables.map((variable) => (
            <button
              key={variable.name}
              type="button"
              onClick={() => insert(`{${variable.name}}`)}
              className="flex items-start gap-2 rounded-lg border border-line bg-tint px-2 py-1.5 text-left transition-colors hover:border-line-strong hover:bg-tint-strong"
              title={`插入 {${variable.name}}`}
            >
              <code className="shrink-0 rounded bg-canvas/60 px-1 font-mono text-[10.5px] text-accent-ink">
                {`{${variable.name}}`}
              </code>
              <span className="min-w-0 flex-1">
                <span className="block truncate text-[11px] text-ink-soft">
                  {variable.label}
                  <span className="ml-1 text-ink-mute">例 {variable.sample}</span>
                </span>
                <span className="block truncate text-[10px] text-ink-mute">{variable.note}</span>
              </span>
            </button>
          ))}
        </div>
        <div className="mt-2 flex flex-wrap items-center gap-1.5">
          <Badge>
            <Braces size={9} /> 常用组合
          </Badge>
          <Button
            size="sm"
            onClick={() => update(active, `{studio}/{number}/{number}{cd?}{sub?}{ext}`)}
          >
            制作商 / 番号 / 番号
          </Button>
          <Button size="sm" onClick={() => update(active, `{number}/{number} [{title}]{ext}`)}>
            番号目录 + 标题
          </Button>
          <Button size="sm" onClick={() => update(active, `{year}/{studio}/{number}{ext}`)}>
            年份 / 制作商 / 番号
          </Button>
        </div>
      </div>
    </div>
  );
}
