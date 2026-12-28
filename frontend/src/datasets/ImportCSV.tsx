import { useEffect, useRef, useState } from 'react'
import { ApiError, message } from '../api'
import { Cells } from './Explorer'
import { size, upload, type Inspection, type Version } from './csv'

type Props = {
  path: string; token: string; replace?: Version
  cancel: () => void; done: (v: Version) => void; expired: (e: unknown) => void
}

export function ImportCSV({ path, token, replace, cancel, done, expired }: Props) {
  const [file, setFile] = useState<File>()
  const [name, setName] = useState(replace?.name ?? '')
  const [dialect, setDialect] = useState('auto')
  const [literalNull, setLiteralNull] = useState(false)
  const [text, setText] = useState<number[]>([])
  const [review, setReview] = useState<Inspection>()
  const [error, setError] = useState('')
  const [progress, setProgress] = useState<number>()
  const [drag, setDrag] = useState(false)
  const xhr = useRef<XMLHttpRequest | null>(null)
  const key = useRef('')
  const picker = useRef<HTMLInputElement>(null)
  const busy = progress !== undefined

  function reset() {
    setError('')
    setText([])
    setReview(undefined)
    key.current = ''
  }

  function choose(files: FileList) {
    if (busy) return
    reset()
    const choice = files[0]
    setFile(undefined)
    if (files.length !== 1 || !choice || !/\.csv$/i.test(choice.name)) return setError('Choose one CSV file.')
    if (!choice.size || choice.size > 4194304) return setError('Choose a non-empty CSV file of 4 MiB or less.')
    setFile(choice)
    if (!replace) setName(choice.name.slice(0, -4).slice(0, 100))
  }

  useEffect(() => {
    return () => { xhr.current?.abort(); xhr.current = null }
  }, [])

  async function submit() {
    if (!file || xhr.current) return
    const req = new XMLHttpRequest()
    xhr.current = req
    setProgress(0)
    setError('')
    try {
      if (!review) {
        const result = await upload<Inspection>(req, path + '/inspect', token, file,
          { dialect, literalNull }, setProgress)
        if (xhr.current === req) setReview(result)
      } else {
        key.current ||= crypto.randomUUID()
        const version = await upload<Version>(req, path, token, file, {
          name, filename: file.name, dataset: replace?.dataset, text,
          dialect: review.dialect, literalNull, checksum: review.checksum,
        }, setProgress, key.current)
        if (xhr.current === req) done(version)
      }
    } catch (e) {
      if (xhr.current !== req) return
      if (e instanceof ApiError && e.status === 401) expired(e)
      else setError(e instanceof ApiError ? message(e) : e instanceof Error ? e.message : 'Import failed. Retry.')
    } finally {
      if (xhr.current === req) { xhr.current = null; setProgress(undefined) }
    }
  }

  return <form className="import-panel" onSubmit={e => { e.preventDefault(); void submit() }}>
    <div className="dataset-title">
      <h2>{replace ? 'Replace ' + replace.name : 'Import CSV'}</h2>
      <span className="step">{review ? '2 · Confirm' : '1 · Inspect'}</span>
    </div>
    {replace && <p>This creates a new version. Earlier versions stay available.</p>}
    <div className={'drop' + (drag ? ' dragging' : '')} onDragOver={e => { e.preventDefault(); setDrag(true) }}
      onDragLeave={() => setDrag(false)} onDrop={e => { e.preventDefault(); setDrag(false); choose(e.dataTransfer.files) }}>
      <svg aria-hidden="true" width="36" height="36" viewBox="0 0 32 32" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
        <path d="M5 20v5a2 2 0 0 0 2 2h18a2 2 0 0 0 2-2v-5M16 21V5m-7 7 7-7 7 7"/>
      </svg>
      <strong>{file ? file.name : 'Drop your CSV here'}</strong>
      <small>{file ? size(file.size) : 'UTF-8 with a header row · Up to 4 MiB'}</small>
      <input type="file" hidden ref={picker} accept=".csv,text/csv" aria-label="CSV file"
        onChange={e => { if (e.target.files?.length) choose(e.target.files); e.target.value = '' }} />
      <button type="button" autoFocus className="secondary" disabled={busy}
        onClick={() => picker.current?.click()}>{file ? 'Choose another file' : 'Choose file'}</button>
    </div>
    <fieldset disabled={busy}>
      <label>Dataset name<input value={name} required maxLength={100} readOnly={!!replace}
        onChange={e => { setName(e.target.value); key.current = '' }} /></label>
      <label>Delimiter<select value={dialect} onChange={e => { setDialect(e.target.value); reset() }}>
        <option value="auto">Detect automatically</option>
        <option value="comma">Comma</option><option value="semicolon">Semicolon</option><option value="tab">Tab</option>
      </select></label>
      <label>Null handling<select value={String(literalNull)} onChange={e => { setLiteralNull(e.target.value === 'true'); reset() }}>
        <option value="false">Treat \N as null</option><option value="true">Keep \N as text</option>
      </select></label>
    </fieldset>
    <p>Empty fields stay empty. Original bytes and leading zeros are preserved.</p>
    {review && <section className="sample">
      <h3 role="status">Preview · First {review.sample.length} of {review.count} rows</h3>
      <p>{review.columns.length} columns · UTF-8 · {review.dialect} delimiter. Types affect sorting only.</p>
      <div className="grid-scroll" tabIndex={0} role="region" aria-label="Sample and detected types">
        <table><thead><tr>{review.columns.map((col, i) => <th key={i} scope="col">
          {col.name}
          <select aria-label={'Type for ' + col.name} disabled={busy || col.type === 'text'}
            value={text.includes(i) ? 'text' : col.type} onChange={e => {
              key.current = ''
              setText(e.target.value === 'text' ? [...text, i] : text.filter(n => n !== i))
            }}>
            {col.type !== 'text' && <option>{col.type}</option>}<option>text</option>
          </select>
        </th>)}</tr></thead>
        <tbody>{review.sample.map((row, index) => <tr key={index}><Cells values={row} /></tr>)}</tbody></table>
      </div>
    </section>}
    {busy && <div role="status">
      {progress === 100 ? review ? 'Saving version…' : 'Validating records…' : 'Uploading ' + progress + '%'}
      <progress aria-label="Upload progress" value={progress} max={100} />
    </div>}
    {error && <p role="alert">{error}</p>}
    <div className="actions">
      {busy ? <button type="button" onClick={() => xhr.current?.abort()}>Stop transfer</button> : <>
        <button disabled={!file || !name.trim()}>{review ? replace ? 'Save new version' : 'Confirm import' : 'Inspect CSV'}</button>
        <button type="button" className="secondary" onClick={cancel}>Cancel</button>
      </>}
    </div>
  </form>
}
