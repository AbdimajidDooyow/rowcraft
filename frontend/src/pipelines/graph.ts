import type { Column } from '../datasets/csv'
import { newStep, nextColumns, operations, type Step } from '../datasets/StepEditor'

export type Block = {
  id: string; x: number; y: number
  kind: 'input' | 'transform' | 'output'; step?: Step
}
type Link = { source: string; target: string; from: 'out'; to: 'in' }
export type Graph = { engine: 'clean-v1'; slot: string; nodes: Block[]; edges: Link[] }
export type Draft = { name: string; graph: Graph }
export type Pin = { dataset: string; version: number }
export type Ref = { pipeline: string; revision: number }
export type Info = Ref & { name: string; createdAt: string }
export type Run = Pin & { id: string; createdAt: string; state: string }
export type Revision = Ref & Draft & { columns: Column[]; example: Pin; runs: Run[] }

export const empty: Draft = {
  name: '',
  graph: {
    engine: 'clean-v1', slot: 'Source', edges: [],
    nodes: [{ kind: 'input', id: 'input', x: 0, y: 0 }, { kind: 'output', id: 'output', x: 500, y: 0 }],
  },
}

export function title(n: Block) {
  return n.step ? operations[n.step.op] : n.kind === 'input' ? 'Input' : 'Output'
}

export function order(g: Graph) {
  const path: Block[] = []
  let n = g.nodes.find(n => n.kind === 'input')
  while (n && !path.includes(n)) {
    path.push(n)
    const next = g.edges.find(e => e.source === n!.id)?.target
    n = g.nodes.find(n => n.id === next)
  }
  return path
}

function link(source: string, target: string): Link {
  return { source, target, from: 'out', to: 'in' }
}

// Both the port picker and canvas use replacement of one incoming connection.
export function connect(g: Graph, source: string, target: string): Graph | string {
  const edges = g.edges.filter(e => e.target !== target)
  if (!source) return { ...g, edges }
  if (g.nodes.find(n => n.id === source)?.kind === 'output' ||
    g.nodes.find(n => n.id === target)?.kind === 'input') return 'Connect a table output to a table input.'
  let id: string | undefined = target
  while (id) {
    if (id === source) return 'This connection would create a cycle.'
    id = edges.find(e => e.source === id)?.target
  }
  if (edges.some(e => e.source === source)) return 'That output is in use. Disconnect it first.'
  return { ...g, edges: [...edges, link(source, target)] }
}

export function arrange(g: Graph): Graph {
  const path = order(g)
  return { ...g, nodes: [...path, ...g.nodes.filter(n => !path.includes(n))].map((n, i) =>
    ({ ...n, x: i * 254, y: 0 })) }
}

export function columnsAt(g: Graph, schema: Column[], id: string) {
  for (const n of order(g)) {
    if (n.id === id) break
    if (n.step) schema = nextColumns(schema, n.step)
  }
  return schema
}

export function insert(g: Graph, selected: Block, schema: Column[], id: string): Graph {
  const path = order(g)
  const output = g.nodes.find(n => n.kind === 'output')!
  const after = selected === output ? path.filter(n => n !== output).at(-1)! : selected
  const next = g.edges.find(e => e.source === after.id)?.target ??
    (!g.edges.some(e => e.target === output.id) ? output.id : undefined)
  const cols = columnsAt(g, schema, after.id)
  const step = newStep(after.step ? nextColumns(cols, after.step) : cols)
  const edges = [...g.edges.filter(e => e.source !== after.id), link(after.id, id)]
  if (next) edges.push(link(id, next))
  return arrange({ ...g, edges, nodes: [...g.nodes, { id, kind: 'transform', step, x: 0, y: 0 }] })
}

export function remove(g: Graph, id: string): Graph {
  const before = g.edges.find(e => e.target === id)
  const after = g.edges.find(e => e.source === id)
  const edges = g.edges.filter(e => e.source !== id && e.target !== id)
  if (before && after) edges.push(link(before.source, after.target))
  return { ...g, edges, nodes: g.nodes.filter(n => n.id !== id) }
}
