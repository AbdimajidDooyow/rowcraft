import { useEffect, useState } from 'react'
import { Background, Controls, Handle, MarkerType, Position, ReactFlow, type Node, type NodeProps } from '@xyflow/react'
import '@xyflow/react/style.css'
import { isInput, title, type Block, type Graph, type Port } from './graph'

type Card = Node<{ block: Block; detail: string; status?: string; selected: boolean; vertical: boolean }, 'card'>

function CardNode({ data }: NodeProps<Card>) {
  const { block, detail, status, selected } = data
  return <div className={'block ' + block.kind + (selected ? ' chosen' : '')}>
    {!isInput(block) && <Handle type="target" position={data.vertical ? Position.Top : Position.Left} id="in"
      style={block.kind === 'combine' ? (data.vertical ? { left: '32%' } : { top: '32%' }) : undefined} />}
    {block.kind === 'combine' && <Handle type="target" position={data.vertical ? Position.Top : Position.Left} id="right"
      style={data.vertical ? { left: '68%' } : { top: '68%' }} />}
    <span className="symbol" aria-hidden="true">{block.step ? 'ƒx' : block.kind === 'input' ? '↳' : '↗'}</span>
    <div><strong>{title(block)}</strong><small>{detail}</small></div>
    {status && <span className="node-state">{status}</span>}
    {block.kind !== 'output' && <Handle type="source" position={data.vertical ? Position.Bottom : Position.Right} id="out" />}
  </div>
}
const nodeTypes = { card: CardNode }

type Props = {
  graph: Graph; selected: string; locked: boolean; status: Map<string, string>
  select: (id: string) => void; change: (graph: Graph) => void
  wire: (source: string, target: string, port?: Port) => void
}

export function Canvas({ graph, selected, locked, select, change, wire, status }: Props) {
  const [vertical, setVertical] = useState(() => window.matchMedia('(max-width: 600px)').matches)
  useEffect(() => {
    const media = window.matchMedia('(max-width: 600px)')
    const resize = () => setVertical(media.matches)
    media.addEventListener('change', resize)
    return () => media.removeEventListener('change', resize)
  }, [])
  // This mapping is its own inverse, so dragging persists in desktop coordinates.
  function position({ x, y }: { x: number; y: number }) {
    return vertical ? { x: y * 2, y: x / 2 } : { x, y }
  }
  const [moving, setMoving] = useState<{ id: string; x: number; y: number }>()
  const [measurements, setMeasurements] = useState<Record<string, Card['measured']>>({})
  const nodes: Card[] = graph.nodes.map(n => ({
    id: n.id, type: 'card', position: moving?.id === n.id ? moving : position(n),
    measured: measurements[n.id],
    data: { block: n, vertical, status: status.get(n.id), selected: n.id === selected,
      detail: n.step ? n.step.column ?? n.step.columns?.join(', ') ?? 'Select columns'
        : n.kind === 'input' ? graph.slot : n.kind === 'secondary' ? graph.secondarySlot ?? '' : n.kind === 'combine' ? 'Two tables' : 'New version' },
  }))
  return <div className="canvas">
    <ReactFlow<Card> key={String(vertical)} nodes={nodes} nodeTypes={nodeTypes}
      onNodesChange={changes => {
        // Keep layout measurements when rebuilding controlled nodes during polling or selection.
        for (const change of changes.toArray()) {
          if (change.type !== 'dimensions' || !change.dimensions) continue
          const { id, dimensions } = change
          setMeasurements(previous => {
            const current = previous[id]
            return current?.width === dimensions.width && current?.height === dimensions.height
              ? previous : { ...previous, [id]: dimensions }
          })
        }
      }}
      edges={graph.edges.map(e => ({ id: e.target + '/' + e.to, source: e.source, target: e.target,
        sourceHandle: e.from, targetHandle: e.to, markerEnd: { type: MarkerType.ArrowClosed, color: '#5473c0' } }))}
      onNodeClick={(_, n) => select(n.id)}
      onNodeDrag={(_, n) => setMoving({ id: n.id, ...n.position })}
      onNodeDragStop={(_, n) => {
        setMoving(undefined)
        if (!locked) change({ ...graph, nodes: graph.nodes.map(b => b.id === n.id ? { ...b, ...position(n.position) } : b) })
      }}
      onConnect={c => wire(c.source, c.target, c.targetHandle === 'right' ? 'right' : 'in')}
      nodesDraggable={!locked} nodesConnectable={!locked} elementsSelectable={false}
      nodesFocusable={false} edgesFocusable={false} deleteKeyCode={null}
      nodeExtent={vertical ? [[-19000, -4750], [19000, 4750]] : [[-9500, -9500], [9500, 9500]]}
      fitView minZoom={0.07} fitViewOptions={{ maxZoom: 1, padding: vertical ? { top: '24px', bottom: '64px', x: '20px' } : '24px' }}>
      <Background gap={20} size={1.2} color="#ced8ed" />
      <Controls orientation="horizontal" showInteractive={false} />
    </ReactFlow>
  </div>
}
