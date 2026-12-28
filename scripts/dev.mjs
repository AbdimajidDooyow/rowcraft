// Local orchestration only. Keep database URLs out of argv and frontend processes.
import { spawnSync } from 'node:child_process'
import { createHash, randomBytes } from 'node:crypto'
import { copyFileSync, existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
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

function duckdb() {
  if (process.arch !== 'x64' || !['linux', 'win32'].includes(process.platform)) throw new Error('Expected Linux or Windows x64')
  const [artifact, digest] = windows
    ? ['94/51/f57dd36c61da40877a54e2917c8c22b3c5822ea7efaa6f43f89a833b181e/duckdb_cli-1.5.4-py3-none-win_amd64.whl', '2c5ffd4e70fae8981cb2f4ed83d8c67ef449c29b04750f44323f88ddb64d07e4']
    : ['92/90/d406dae6bb67e6beb393bc87035656df66978f466bc9053fd71c234a823d/duckdb_cli-1.5.4-py3-none-manylinux_2_17_x86_64.manylinux2014_x86_64.whl', '31213347180af9928a81ec6de3c94c0b24453331ddb91ca9985896fa5019f16d']
  const archive = 'duckdb-1.5.4.zip'
  const cwd = resolve('backend/bin')
  mkdirSync(cwd, { recursive: true })
  if (!existsSync(join(cwd, archive))) run('curl', ['-fsSL', '--retry', '3', '-o', archive, 'https://files.pythonhosted.org/packages/' + artifact], { cwd })
  if (createHash('sha256').update(readFileSync(join(cwd, archive))).digest('hex') !== digest) {
    throw new Error('Invalid DuckDB archive. Remove backend/bin/' + archive + ' and retry.')
  }
  const binary = windows ? 'duckdb_cli/duckdb.exe' : 'duckdb_cli/duckdb'
  if (windows) run('tar', ['-xf', archive, binary], { cwd })
  else {
    run('unzip', ['-oq', archive, binary], { cwd })
    run('chmod', ['755', binary], { cwd })
  }
  return join(cwd, binary)
}

function database(user) {
  const password = read('.local/' + user.replace('rowcraft_', '') + '.password')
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
  const volumes = run('docker', ['volume', 'ls', '-q'], { capture: true }).split(/\r?\n/)
  const config = JSON.parse(compose(['config', '--format', 'json'], { capture: true }))
  if (volumes.includes(config.volumes.rabbit_data.name) && !existsSync('.local/rabbit.password')) {
    throw new Error('Restore the original RabbitMQ password before starting.')
  }
  for (const name of ['rabbit', 'redis', 'worker']) {
    const file = '.local/' + name + '.password'
    if (!existsSync(file)) save(file, random())
  }
  duckdb()
  compose(['up', '-d', '--wait', '--wait-timeout', '90', 'postgres', 'rabbit', 'redis'])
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
    test(['up', '-d', '--wait', '--wait-timeout', '90', 'postgres-test', 'rabbit-test', 'redis-test'])
    const address = test(['port', 'postgres-test', '5432'], true)
    if (!/^127\.0\.0\.1:\d+$/.test(address)) throw new Error('Unexpected test database address')
    const bash = windows ? join(process.env.ProgramFiles, 'Git', 'bin', 'bash.exe') : 'bash'
    run(bash, ['scripts/check.sh'], { env: {
      ROWCRAFT_DATABASE_URL: '',
      ROWCRAFT_DUCKDB: duckdb(),
      ROWCRAFT_TEST_AMQP_URL: 'amqp://rowcraft:' + password + '@' + test(['port', 'rabbit-test', '5672'], true),
      ROWCRAFT_TEST_REDIS_URL: 'redis://:' + password + '@' + test(['port', 'redis-test', '6379'], true),
      ROWCRAFT_TEST_DATABASE_URL: `postgres://postgres:${password}@${address}/rowcraft_test?sslmode=disable`,
    } })
  } finally {
    test(['down'])
  }
}

if (command === 'setup') setup()
else if (command === 'check') check()
else if (command === 'admin') admin(process.argv.slice(3))
else if (command === 'api' || command === 'worker') {
  process.loadEnvFile('.env')
  const env = database('rowcraft_' + command)
  env.ROWCRAFT_REDIS_URL = 'redis://:' + read('.local/redis.password') + '@' + compose(['port', 'redis', '6379'], { capture: true })
  if (command === 'worker') {
    env.ROWCRAFT_AMQP_URL = 'amqp://rowcraft:' + read('.local/rabbit.password') + '@' + compose(['port', 'rabbit', '5672'], { capture: true })
    env.ROWCRAFT_DUCKDB = resolve('backend/bin/duckdb_cli', windows ? 'duckdb.exe' : 'duckdb')
  }
  run('go', ['run', './cmd/' + command], { cwd: 'backend', env })
} else {
  console.error('Usage: node scripts/dev.mjs setup | api | worker | admin <args> | check')
  process.exitCode = 1
}
