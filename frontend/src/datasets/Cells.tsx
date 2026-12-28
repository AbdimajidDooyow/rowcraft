import type { Values } from './csv'

export function Cells({ values }: { values: Values }) {
  return values.map((value, i) => <td key={i}>{value === null
    ? <span className="marker">Null</span> : value === ''
      ? <span className="marker blank">Empty</span> : value}</td>)
}
