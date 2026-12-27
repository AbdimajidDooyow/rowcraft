// Local orchestration only. Keep database URLs out of argv and frontend processes.
import { spawnSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { copyFileSync, existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

process.chdir(fileURLToPath(new URL('..', import.meta.url)))
const command = process.argv[2]
const windows = process.platform === 'win32'
const random = () => randomBytes(32).toString('hex')
const read = file => readFileSync(file, 'utf8').trim()
const save = (file, value) => writeFileSync(file, value, { flag: 'wx', mode: 0o600 })

function run(program, args, { cwd, input, capture, env = {} } = {}) {
  const result = spawnSync(program, args, {
    cwd, input, encoding: 'utf8', windowsHide: true,
    env: { ...process.env, ...env },
    stdio: [input ? 'pipe' : 'inherit', capture ? 'pipe' : 'inherit', 'inherit'],
  })
  if (result.status !== 0) throw new Error(`${program} failed. Check prerequisites and diagnostics above.`)
  return result.stdout?.trim()
}

function compose(args, options) {
  return run('docker', ['compose', '-f', 'compose.yaml', ...args], options)
}

function database(user) {
  const password = read(user === 'postgres' ? '.local/postgres.password' : '.local/api.password')
  if (!/^[a-f0-9]{64}$/.test(password)) throw new Error('Invalid local password file')
  const port = compose(['port', 'postgres', '5432'], { capture: true })
  if (!/^127\.0\.0\.1:\d+$/.test(port)) throw new Error('Expected a loopback PostgreSQL binding')
  return { ROWCRAFT_DATABASE_URL: `postgres://${user}:${password}@${port}/rowcraft_dev?sslmode=disable` }
}

function admin(args, capture = false) {
  return run('go', ['run', './cmd/admin', ...args], { cwd: 'backend', env: database('postgres'), capture })
}

function setup() {
  const created = mkdirSync('.local', { recursive: true, mode: 0o700 })
  if (windows && created) {
    const identity = run('whoami', ['/user', '/fo', 'csv', '/nh'], { capture: true })
    const sid = identity.match(/S-1-[0-9-]+/)?.[0]
    if (!sid) throw new Error('Cannot identify the current Windows user')
    run('icacls', ['.local', '/inheritance:r', '/grant:r', `*${sid}:(OI)(CI)F`, '*S-1-5-18:(OI)(CI)F'])
  }
  if (!existsSync('.env')) copyFileSync('.env.example', '.env')
  const files = ['.local/postgres.password', '.local/api.password']
  if (files.some(file => !existsSync(file))) {
    const config = JSON.parse(compose(['config', '--format', 'json'], { capture: true }))
    const volumes = run('docker', ['volume', 'ls', '-q'], { capture: true }).split(/\r?\n/)
    if (volumes.includes(config.volumes.postgres_data.name) || files.some(existsSync)) {
      throw new Error('Missing database credentials. Restore the original .local files.')
    }
    for (const file of files) save(file, random())
  }
  compose(['up', '-d', '--wait', '--wait-timeout', '90', 'postgres'])
  admin(['migrate'])
  const sql = statement => compose(['exec', '-T', 'postgres', 'sh', '-ec',
    'export PGPASSWORD="$(cat /run/secrets/postgres_password)"; exec psql -X -qAt -v ON_ERROR_STOP=1 -U postgres -d rowcraft_dev'],
  { input: statement, capture: true })
  sql(read('scripts/dev-grants.sql'))
  const file = '.local/developer.key'
  const provisioned = sql("SELECT EXISTS (SELECT FROM principals WHERE username='developer')")
  if (provisioned === 'f' && !existsSync(file)) save(file, admin(['create', 'developer'], true))
  else if (provisioned !== 't' || !existsSync(file)) throw new Error('Developer key and account disagree. See the recovery notes in docs/DEPLOYMENT.md.')
  console.log('Development database ready. Sign in with the key in .local/developer.key.')
}

function check() {
  const project = ['-p', 'rowcraft-check-' + random().slice(0, 12), '--profile', 'test']
  const password = random()
  const test = (args, capture = false) => compose([...project, ...args], {
    capture, env: { ROWCRAFT_TEST_PASSWORD: password },
  })
  try {
    test(['up', '-d', '--wait', '--wait-timeout', '90', 'postgres-test'])
    const address = test(['port', 'postgres-test', '5432'], true)
    if (!/^127\.0\.0\.1:\d+$/.test(address)) throw new Error('Unexpected test database address')
    const bash = windows ? join(process.env.ProgramFiles, 'Git', 'bin', 'bash.exe') : 'bash'
    run(bash, ['scripts/check.sh'], { env: {
      ROWCRAFT_DATABASE_URL: '',
      ROWCRAFT_TEST_DATABASE_URL: `postgres://postgres:${password}@${address}/rowcraft_test?sslmode=disable`,
    } })
  } finally {
    test(['down'])
  }
}

if (command === 'setup') setup()
else if (command === 'check') check()
else if (command === 'admin') admin(process.argv.slice(3))
else if (command === 'api') {
  process.loadEnvFile('.env')
  run('go', ['run', './cmd/api'], { cwd: 'backend', env: database('rowcraft_api') })
} else {
  console.error('Usage: node scripts/dev.mjs setup | api | admin <args> | check')
  process.exitCode = 1
}
