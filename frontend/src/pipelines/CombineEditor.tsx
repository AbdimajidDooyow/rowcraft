import type { Column } from '../datasets/csv'
import { combinationNames, type Combination, type Pair } from './graph'

type Props = {
  operation: Combination; left: Column[]; right: Column[]; change: (value: Combination) => void
}

export function CombineEditor({ operation, left, right, change }: Props) {
  const { op, pairs } = operation
  const union = op === 'union'
  const canAdd = pairs.length < Math.min(left.length, right.length)
  function put(index: number, pair: Pair) {
    change({ ...operation, pairs: pairs.map((p, i) => i === index ? pair : p) })
  }
  return <div className="combine-settings">
    <label>Operation
      <select value={op} onChange={e => {
        const op = e.target.value as Combination['op']
        change(op === 'join' ? { op, pairs: [], mode: 'inner', duplicates: 'reject' } : { op, pairs: [] })
      }}>
        {Object.entries(combinationNames).map(([key, label]) => <option key={key} value={key}>{label}</option>)}
      </select>
    </label>
    {op === 'join' && <>
      <label>Join type<select value={operation.mode} onChange={e =>
        change({ ...operation, mode: e.target.value as Combination['mode'] })}>
        <option value="inner">Matching rows only</option><option value="left">Keep every left row</option>
      </select></label>
      <label>Duplicate keys<select value={operation.duplicates} onChange={e =>
        change({ ...operation, duplicates: e.target.value as Combination['duplicates'] })}>
        <option value="reject">Reject repeated keys</option><option value="allow">Include every matching pair</option>
      </select></label>
    </>}
    <p>{union ? 'Map every column once. Rows follow input order and duplicates are retained.'
      : op === 'compare' ? 'Use unique, nonempty keys. Left is the baseline and right is the new version.'
        : 'Use nonempty keys with matching types. Each additional pair is part of the same key.'}</p>
    {pairs.map((pair, index) => <div className="pair" key={index} role="group" aria-label={(union ? 'Mapping ' : 'Key pair ') + (index + 1)}>
      <label>Left {union ? 'column' : 'key'} {index + 1}<select value={pair.left}
        onChange={e => put(index, { ...pair, left: e.target.value })}>
        <option value="">Choose column</option>
        {left.map(c => <option key={c.name} value={c.name} disabled={pairs.some((p, i) => i !== index && p.left === c.name)}>
          {c.name} · {c.type}
        </option>)}
      </select></label>
      <label>Right {union ? 'column' : 'key'} {index + 1}<select value={pair.right}
        onChange={e => put(index, { ...pair, right: e.target.value })}>
        <option value="">Choose column</option>
        {right.map(c => <option key={c.name} value={c.name} disabled={
          pairs.some((p, i) => i !== index && p.right === c.name) || left.some(l => l.name === pair.left && l.type !== c.type)
        }>{c.name} · {c.type}</option>)}
      </select></label>
      <button className="link" type="button" aria-label={'Remove pair ' + (index + 1)}
        onClick={() => change({ ...operation, pairs: pairs.filter((_, i) => i !== index) })}>Remove</button>
    </div>)}
    <div className="actions">
      <button className="secondary" type="button" disabled={!canAdd}
        onClick={() => change({ ...operation, pairs: [...pairs, { left: '', right: '' }] })}>
        {union ? 'Add column mapping' : 'Add key pair'}
      </button>
      {union && !!left.length && !!right.length && <button className="secondary" type="button" onClick={() => change({
        ...operation, pairs: left.map(c => ({ left: c.name, right: right.some(r => r.name === c.name && r.type === c.type) ? c.name : '' })),
      })}>Match column names</button>}
    </div>
  </div>
}
