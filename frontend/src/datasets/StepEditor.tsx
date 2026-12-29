import type { Column } from './csv'

export const operations = {
  trim: 'Trim whitespace', missing: 'Handle missing values', cast: 'Cast type',
  filter: 'Filter rows', deduplicate: 'Remove duplicates', derive: 'Derive column',
  rename: 'Rename column', select: 'Select columns',
}
const modes = {
  missing: { empty_to_null: 'Convert empty strings to null', fill: 'Fill nulls', drop: 'Drop rows with nulls' },
  cast: { reject: 'Reject invalid rows', null: 'Set invalid values to null' },
  filter: { eq: 'Equals', ne: 'Does not equal', gt: 'Greater than', lt: 'Less than', contains: 'Contains',
    is_null: 'Is null', present: 'Is not null', empty: 'Is empty' },
  derive: { upper: 'Uppercase', lower: 'Lowercase', length: 'Character count' },
}
const modeLabels = { missing: 'Missing values', cast: 'Invalid values', filter: 'Keep rows where', derive: 'Calculation' }

export type Step = {
  op: keyof typeof operations; column?: string; columns?: string[]
  name?: string; mode?: string; target?: string; value?: string
}

function needsValue(mode?: string) {
  return !!mode && ['eq', 'ne', 'gt', 'lt', 'contains', 'fill'].includes(mode)
}

export function newStep(columns: Column[], op: Step['op'] = columns.some(c => c.type === 'text') ? 'trim' : 'filter'): Step {
  if (op === 'select' || op === 'deduplicate') return { op, columns: columns.map(c => c.name) }
  const source = op === 'trim' || op === 'derive' ? columns.find(c => c.type === 'text') : columns[0]
  const step: Step = { op, column: source?.name }
  if (op === 'cast') step.target = 'decimal'
  if (op === 'derive' || op === 'rename') step.name = ''
  if (op in modes) step.mode = Object.keys(modes[op as keyof typeof modes])[0]
  if (needsValue(step.mode)) step.value = ''
  return step
}

// Only calculate field choices here. The server validates each intermediate schema.
export function nextColumns(columns: Column[], s: Step): Column[] {
  if (s.op === 'select') return s.columns!.flatMap(name => columns.filter(c => c.name === name))
  if (s.op === 'derive') return [...columns, { name: s.name ?? '', type: s.mode === 'length' ? 'integer' : 'text' }]
  if (s.op === 'rename') return columns.map(c => c.name === s.column ? { ...c, name: s.name ?? '' } : c)
  if (s.op === 'cast') return columns.map(c => c.name === s.column ? { ...c, type: s.target! } : c)
  return columns
}

type Props = {
  step: Step; columns: Column[]; index: number
  change: (s: Step) => void; remove: () => void
}

export function StepEditor({ step, columns, index, change, remove }: Props) {
  const { op, mode } = step
  const text = columns.some(c => c.type === 'text')
  const choices = columns.filter(c => (op !== 'derive' && op !== 'trim') || c.type === 'text')
  const validColumn = choices.some(c => c.name === step.column)
  const kind = choices.find(c => c.name === step.column)?.type
  const group = op as keyof typeof modes
  const selected = step.columns ?? []
  const stale = selected.filter(name => !columns.some(c => c.name === name))
  return <fieldset className="operation">
    <legend>Step {index + 1}</legend>
    <div className="fields">
      <label>Operation
        <select value={op} onChange={e => change(newStep(columns, e.target.value as Step['op']))}>
          {Object.entries(operations).map(([id, title]) =>
            <option key={id} value={id} disabled={!text && ['derive', 'trim'].includes(id)}>{title}</option>)}
        </select>
      </label>
      {op !== 'deduplicate' && op !== 'select' && <label>Column
        <select value={validColumn ? step.column : ''} onChange={e => change({ ...step, column: e.target.value })}>
          {!validColumn && <option value="" disabled>Choose a column</option>}
          {choices.map((c, i) => <option key={i} value={c.name}>{c.name} · {c.type}</option>)}
        </select>
      </label>}
      {(op === 'rename' || op === 'derive') && <label>New column name
        <input maxLength={256} value={step.name ?? ''} onChange={e => change({ ...step, name: e.target.value })} />
      </label>}
      {op === 'cast' && <label>Target type
        <select value={step.target} onChange={e => change({ ...step, target: e.target.value })}>
          {['decimal', 'integer', 'date', 'boolean', 'text'].map(type => <option key={type}>{type}</option>)}
        </select>
      </label>}
      {op in modes && <label>{modeLabels[group]}
        <select value={mode} onChange={e => change({ ...step, mode: e.target.value,
          value: needsValue(e.target.value) ? step.value ?? '' : undefined })}>
          {Object.entries(modes[group]).map(([id, title]) =>
            <option key={id} value={id} disabled={id === 'contains' && kind !== 'text'}>{title}</option>)}
        </select>
      </label>}
      {needsValue(mode) && <label>Value ({kind})
        <input value={step.value ?? ''} maxLength={1024} placeholder={kind === 'date' ? 'YYYY-MM-DD' : kind}
          onChange={e => change({ ...step, value: e.target.value })} />
      </label>}
    </div>
    {step.columns && <>
      <p>{op === 'select' ? 'Keep columns in the order checked.' : 'Match on checked columns. Keep the first row. Null keys match.'}</p>
      <div className="keys">
        {[...columns.map(c => c.name), ...stale].map((name, i) => <label key={i}>
          <input type="checkbox" checked={selected.includes(name)}
            onChange={e => change({ op, columns: e.target.checked ? [...selected, name] : selected.filter(n => n !== name) })} />
          {name}{stale.includes(name) && ' (missing)'}
        </label>)}
      </div>
    </>}
    <div className="dataset-title">
      <small>{op === 'cast' ? 'Nulls stay null. Empty strings are invalid for non-text types.'
        : op === 'filter' ? 'Only “Is null” keeps nulls. Comparisons use the column type.'
        : op === 'derive' || op === 'trim' ? 'Text only. Nulls stay null.' : ''}</small>
      <button className="link danger" onClick={remove}>Remove step {index + 1}</button>
    </div>
  </fieldset>
}
