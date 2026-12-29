import { ApiError } from '../api'

export type Column = { name: string; type: string }
export type Values = (string | null)[]
export type Page = { columns: Column[]; rows: { number: number; values: Values }[]; total: number }
export type Inspection = {
  columns: Column[]; sample: Values[]; checksum: string; count: number; dialect: string
}
export type Version = {
  parent?: number; producer?: string; secondary?: { dataset: string; version: number }
  dataset: string; version: number; name: string; filename: string; count: number
  width: number; bytes: number; checksum: string; dialect: string; literalNull: boolean; createdAt: string
}

const errors: Record<string, string> = {
  invalid_encoding: 'Save as UTF-8 CSV without binary data.',
  invalid_header: 'Use unique, non-empty column names without control characters, up to 256 bytes each.',
  no_records: 'Include a header and at least one data row.',
  invalid_quotes: 'Check quotation marks. Escape a quote inside a field with two quotes.',
  wrong_width: 'The number of fields differs from the header. Check the delimiter and quoting.',
  too_many_rows: 'Split the file into fewer than 50,001 records and at most 400,000 cells.',
  too_many_columns: 'Reduce the file to 128 columns or fewer.',
  field_too_long: 'A field exceeds 16 KiB.',
  too_large: 'Choose a file of 4 MiB or less.',
  duplicate_name: 'This dataset name is taken. Use a different name or replace the existing dataset.',
  invalid_filename: 'Choose a .csv file with a valid filename.',
  invalid_import: 'Enter a dataset name of up to 100 characters.',
  checksum_mismatch: 'The file changed after inspection. Choose the file again.',
  key_conflict: 'This retry does not match its original request. Check the version history first.',
  interrupted: 'The upload was interrupted. Retry with the same file.',
}

export function size(bytes: number) {
  return bytes < 1024 ? bytes + ' B' : bytes < 1048576 ? (bytes / 1024).toFixed(1) + ' KiB' :
    (bytes / 1048576).toFixed(2) + ' MiB'
}

// XHR reports actual bytes sent. A successful transfer still needs server validation.
export function upload<T>(xhr: XMLHttpRequest, path: string, token: string, file: File,
  options: object, progress: (percent: number) => void, key?: string) {
  return new Promise<T>((resolve, reject) => {
    xhr.open('POST', '/api/v1' + path)
    xhr.setRequestHeader('Content-Type', 'text/csv')
    xhr.setRequestHeader('Authorization', 'Bearer ' + token)
    xhr.setRequestHeader('X-Import-Options', encodeURIComponent(JSON.stringify(options)))
    if (key) xhr.setRequestHeader('Idempotency-Key', key)
    xhr.timeout = 30000
    xhr.responseType = 'json'
    xhr.upload.onprogress = e => { if (e.lengthComputable) progress(Math.floor(e.loaded * 100 / e.total)) }
    xhr.onerror = xhr.ontimeout = () => reject(new Error('Connection interrupted. Retry to check the same import.'))
    xhr.onabort = () => reject(new Error('Transfer stopped. Retry to check the same import.'))
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300 && xhr.response) return resolve(xhr.response)
      const line = Number(xhr.getResponseHeader('X-CSV-Line'))
      const reason = errors[xhr.response?.code]
      if (reason) reject(new Error((line ? 'Line ' + line + ' · ' : '') + reason))
      else reject(new ApiError(xhr.status))
    }
    xhr.send(file)
  })
}
