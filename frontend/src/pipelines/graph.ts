import type { Column } from '../datasets/csv'
import { newStep, nextColumns, operations, type Step } from '../datasets/StepEditor'

export type Port = 'in' | 'right'
export type Pair = { left: string; right: string }
export type Combination = {
  op: 'join' | 'union' | 'compare'; mode?: 'inner' | 'left'; duplicates?: 'reject' | 'allow'; pairs: Pair[]
}
export type Block = {
  id: string; x: number; y: number
  kind: 'input' | 'secondary' | 'transform' | 'combine' | 'output'; step?: Step; combine?: Combination
}
type Link = { source: string; target: string; from: 'out'; to: Port }
export type Graph = {
  engine: 'clean-v1' | 'multi-v1'; slot: string; secondarySlot?: string; nodes: Block[]; edges: Link[]
}
export type Draft = { name: string; graph: Graph }
export type Pin = { dataset: string; version: number }
export type Ref = { pipeline: string; revision: number }
export type Info = Ref & { name: string; createdAt: string }
export type Run = Pin & { secondary?: Pin; id: string; createdAt: string; state: string }
export type Revision = Ref & Draft & {
  columns: Column[]; secondaryColumns?: Column[]; example: Pin; secondary?: Pin; runs: Run[]
}

export const empty: Draft = {
  name: '',
  graph: {
    engine: 'clean-v1', slot: 'Source', edges: [],
    nodes: [{ kind: 'input', id: 'input', x: 0, y: 0 }, { kind: 'output', id: 'output', x: 500, y: 0 }],
  },
}

export const combinationNames = { join: 'Join', union: 'Union', compare: 'Compare by key' }
export function isInput(n: Block) { return n.kind === 'input' || n.kind === 'secondary' }

export function title(n: Block) {
  return n.step ? operations[n.step.op] : n.combine ? combinationNames[n.combine.op]
    : n.kind === 'input' ? 'Input' : n.kind === 'secondary' ? 'Second input' : 'Output'
}

export function source(g: Graph, id: string, port: Port = 'in') {
  return g.edges.find(e => e.target === id && e.to === port)?.source
}

// The worker verifies both sources at index zero, then visits operations left to right.
export function order(g: Graph) {
  const primary = g.nodes.find(n => n.kind === 'input')!
  const path: Block[] = []
  if (g.engine === 'multi-v1') {
    path.push(primary)
    const seen = new Set(g.nodes.filter(isInput).map(n => n.id))
    function visit(id?: string) {
      const node = g.nodes.find(n => n.id === id)
      if (!node || seen.has(node.id)) return
      seen.add(node.id)
      visit(source(g, node.id))
      visit(source(g, node.id, 'right'))
      path.push(node)
    }
    visit(g.nodes.find(n => n.kind === 'output')?.id)
    return path
  }
  let n: Block | undefined = primary
  while (n && !path.includes(n)) {
    path.push(n)
    const next = g.edges.find(e => e.source === n!.id)?.target
    n = g.nodes.find(b => b.id === next)
  }
  return path
}

function link(source: string, target: string, to: Port = 'in'): Link {
  return { source, target, from: 'out', to }
}

export function connect(g: Graph, source: string, target: string, port: Port = 'in'): Graph | string {
  const edges = g.edges.filter(e => e.target !== target || e.to !== port)
  if (!source) return { ...g, edges }
  const from = g.nodes.find(n => n.id === source)
  const to = g.nodes.find(n => n.id === target)
  if (!from || !to || from.kind === 'output' || isInput(to) || (port === 'right' && to.kind !== 'combine')) {
    return 'Connect a table output to a table input.'
  }
  let id: string | undefined = target
  while (id) {
    if (id === source) return 'This connection would create a cycle.'
    id = edges.find(e => e.source === id)?.target
  }
  if (edges.some(e => e.source === source)) return 'That output is in use. Disconnect it first.'
  return { ...g, edges: [...edges, link(source, target, port)] }
}

export function arrange(g: Graph): Graph {
  const path = order(g)
  if (g.engine === 'multi-v1') {
    const positions = new Map(g.nodes.filter(isInput).map(n =>
      [n.id, { x: 0, y: n.kind === 'secondary' ? 140 : 0 }]))
    for (const n of [...path, ...g.nodes.filter(n => !path.includes(n))]) {
      if (isInput(n)) continue
      const left = positions.get(source(g, n.id) ?? '')
      const right = positions.get(source(g, n.id, 'right') ?? '')
      positions.set(n.id, { x: Math.max(left?.x ?? 0, right?.x ?? 0) + 254, y: right ? 0 : left?.y ?? 0 })
    }
    return { ...g, nodes: g.nodes.map(n => ({ ...n, ...positions.get(n.id) })) }
  }
  return { ...g, nodes: [...path, ...g.nodes.filter(n => !path.includes(n))].map((n, i) =>
    ({ ...n, x: i * 254, y: 0 })) }
}

export function incomingColumns(g: Graph, primary: Column[], secondary: Column[], id: string, port: Port = 'in'): Column[] {
  const seen = new Set<string>()
  function output(node?: string): Column[] {
    if (!node || seen.has(node)) return []
    seen.add(node)
    const n = g.nodes.find(b => b.id === node)
    if (n?.kind === 'input') return primary
    if (n?.kind === 'secondary') return secondary
    const left = output(source(g, node))
    if (n?.step) return nextColumns(left, n.step)
    if (!n?.combine) return left
    const right = output(source(g, node, 'right'))
    const selected = n.combine.pairs.flatMap(p => left.find(c => c.name === p.left) ?? [])
    switch (n.combine.op) {
      case 'union': return selected
      case 'join': return [...left, ...right.map(c => ({ ...c, name: 'right.' + c.name }))]
      case 'compare': return [{ name: 'change', type: 'text' }, ...selected, ...left
        .filter(c => !selected.includes(c)).flatMap(c => [
          { ...c, name: 'before.' + c.name }, { ...c, name: 'after.' + c.name },
        ])]
    }
  }
  const node = g.nodes.find(n => n.id === id)
  if (node?.kind === 'input') return primary
  if (node?.kind === 'secondary') return secondary
  return output(source(g, id, port))
}

export function addCombination(g: Graph, secondary: string, id: string): Graph {
  const output = g.nodes.find(n => n.kind === 'output')!
  const upstream = source(g, output.id) ?? order(g).at(-1)!.id
  const slot = g.slot === 'Reference' ? 'Second source' : 'Reference'
  return arrange({ ...g, engine: 'multi-v1', secondarySlot: slot,
    nodes: [...g.nodes, { kind: 'secondary', id: secondary, x: 0, y: 0 },
      { kind: 'combine', id, x: 0, y: 0, combine: { op: 'join', mode: 'inner', duplicates: 'reject', pairs: [] } }],
    edges: [...g.edges.filter(e => e.target !== output.id), link(upstream, id), link(secondary, id, 'right'), link(id, output.id)],
  })
}

export function insert(g: Graph, selected: Block, schema: Column[], secondary: Column[], id: string): Graph {
  const path = order(g)
  const output = g.nodes.find(n => n.kind === 'output')!
  const after = selected === output ? path.filter(n => n !== output).at(-1)! : selected
  const following = g.edges.find(e => e.source === after.id)
  const next = following?.target ?? (!source(g, output.id) ? output.id : undefined)
  const cols = next ? incomingColumns(g, schema, secondary, next, following?.to) : incomingColumns(g, schema, secondary, after.id)
  const step = newStep(cols.length ? cols : schema)
  const edges = [...g.edges.filter(e => e.source !== after.id), link(after.id, id)]
  if (next) edges.push(link(id, next, following?.to))
  return arrange({ ...g, edges, nodes: [...g.nodes, { id, kind: 'transform', step, x: 0, y: 0 }] })
}

export function remove(g: Graph, id: string): Graph {
  const before = g.edges.find(e => e.target === id)
  const after = g.edges.find(e => e.source === id)
  const edges = g.edges.filter(e => e.source !== id && e.target !== id)
  if (before && after) edges.push(link(before.source, after.target, after.to))
  return { ...g, edges, nodes: g.nodes.filter(n => n.id !== id) }
}
