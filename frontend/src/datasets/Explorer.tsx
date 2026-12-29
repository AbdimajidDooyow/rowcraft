import { useEffect, useState } from 'react'
import { ApiError, message, request } from '../api'
import { size, type Page, type Version } from './csv'
import { Profile } from './Profile'
import { Cells } from './Cells'
import { Lineage, Transform, type Job } from './Transform'

type Props = {
  inspect: (job: Job) => void; path: string; token: string; versions: Version[]; version: Version; canWrite: boolean
  catalog: Version[]; openParent: (pin: { dataset: string; version: number }) => void
  open: (version: number) => void; select: (version: Version) => void; expired: (e: unknown) => void
}

export function Explorer({ catalog, openParent, inspect, path, token, version, versions, select, open, expired, canWrite }: Props) {
  const [view, setView] = useState('rows')
  const [started, setStarted] = useState(false)
  const quality = view === 'quality'
  const [query, setQuery] = useState({ offset: 0, limit: 10, sort: null as number | null, desc: false, search: '' })
  const [filter, setFilter] = useState('')
  const [page, setPage] = useState<Page>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(true)
  const base = path + '/' + version.dataset + '/versions/' + version.version
  const url = base + '/preview'
  const { offset, limit, sort, desc, search } = query
  useEffect(() => {
    let current = true
    setBusy(true)
    setError('')
    request<Page>(url, token, 'POST', query).then(result => {
      if (current) setPage(result)
    }).catch(e => {
      if (!current) return
      setPage(undefined)
      if (e instanceof ApiError && e.status === 401) expired(e)
      else setError(message(e))
    }).finally(() => { if (current) setBusy(false) })
    return () => { current = false }
  }, [url, token, query])

  function update(change: Partial<typeof query>) {
    setQuery({ ...query, offset: 0, ...change })
  }

  return <section className="explorer" aria-label="Dataset explorer">
    <div className="dataset-title">
      <h2>{version.name}</h2>
      <select aria-label="Dataset version" value={version.version}
        onChange={e => select(versions.find(v => v.version === Number(e.target.value))!)}>
        {versions.map((v, i) => <option key={v.version} value={v.version}>
          Version {v.version}{i === 0 && ' · Latest'}
        </option>)}
      </select>
    </div>
    <p className="facts">{version.count.toLocaleString()} rows · {version.width} columns · {size(version.bytes)}</p>
    <details className="source">
      <summary>{version.secondary ? 'Two inputs · Run and source details' : version.parent ? 'Derived from v' + version.parent + ' · Run and source details' : 'Source details'}</summary>
      <p>{version.filename} · {new Date(version.createdAt).toLocaleString()}</p>
      {version.parent ? <>
        <button className="link" onClick={() => open(version.parent!)}>Open input v{version.parent}</button>
        {version.secondary && <button className="link" onClick={() => openParent(version.secondary!)}>
          Open second input {catalog.find(v => v.dataset === version.secondary?.dataset)?.name} v{version.secondary.version}
        </button>}
        <Lineage inspect={inspect} url={path + '/' + version.dataset + '/versions/' + version.parent + '/transforms/' + version.producer}
          token={token} expired={expired} />
      </> : <p>UTF-8 · {version.dialect} · {version.literalNull ? 'No null marker' : 'Null marker: \\N'}</p>}
      <p>SHA-256 <code>{version.checksum}</code></p>
    </details>
    <div className="views" role="group" aria-label="Dataset view">
      <button aria-pressed={view === 'rows'} onClick={() => setView('rows')}>Rows</button>
      <button aria-pressed={quality} onClick={() => setView('quality')}>Quality profile</button>
      <button aria-pressed={view === 'transform'} onClick={() => { setStarted(true); setView('transform') }}>Transform</button>
    </div>
    {quality && <Profile url={base + '/profiles'} token={token} canWrite={canWrite} expired={expired} />}
    {started && page && <div hidden={view !== 'transform'}>
      <Transform base={base} columns={page.columns} token={token} canWrite={canWrite} version={version} expired={expired} open={open} />
    </div>}
    <div hidden={view !== 'rows' && !!page}>
    <form className="filter" role="search" onSubmit={e => { e.preventDefault(); update({ search: filter }) }}>
      <input type="search" aria-label="Filter rows" placeholder="Find text in any column" maxLength={128}
        value={filter} onChange={e => setFilter(e.target.value)} />
      <button className="secondary">Filter</button>
      {(search || sort !== null) && <button type="button" className="link"
        onClick={() => { setFilter(''); update({ search: '', sort: null, desc: false }) }}>Reset</button>}
    </form>
    {error && <p role="alert">{error} <button className="secondary" onClick={() => update({ offset })}>Retry</button></p>}
    {busy && <p role="status" className="loading">Loading rows…</p>}
    {page && <div aria-busy={busy}>
      <div className="grid-scroll" tabIndex={0} role="region" aria-label="Scrollable data table">
        <table aria-label={version.name + ' version ' + version.version}>
          <thead><tr><th scope="col">Row</th>
            {page.columns.map((column, i) => <th scope="col" key={i}
              aria-sort={sort === i ? desc ? 'descending' : 'ascending' : 'none'}>
              <button className="sort" onClick={() => update({ sort: i, desc: sort === i && !desc })}>
                {column.name} <span aria-hidden="true">{sort !== i ? '↕' : desc ? '↓' : '↑'}</span>
                <small>{column.type}</small>
              </button>
            </th>)}
          </tr></thead>
          <tbody>{page.rows.map(row => <tr key={row.number}>
            <th scope="row">{row.number}</th><Cells values={row.values} />
          </tr>)}</tbody>
        </table>
      </div>
      {!page.total && <p className="no-match">No matching rows. Try another filter.</p>}
      <footer className="pager">
        <span aria-live="polite">{page.total ? offset + 1 : 0}–{Math.min(offset + limit, page.total)} of {page.total} rows</span>
        <label>Per page <select value={limit} onChange={e => update({ limit: Number(e.target.value) })}>
          {[10, 25, 50].map(n => <option key={n}>{n}</option>)}
        </select></label>
        <div className="actions">
          <button className="secondary" disabled={busy || !offset} onClick={() => update({ offset: offset - limit })}>Previous</button>
          <button className="secondary" disabled={busy || offset + limit >= page.total}
            onClick={() => update({ offset: offset + limit })}>Next</button>
        </div>
      </footer>
    </div>}
    </div>
  </section>
}
