// Runs a Python script inside the repo .venv. Creates the venv and installs requirements.txt when missing or stale.
import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync, writeFileSync, statSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..')
const venv = join(root, '.venv')
const py = join(venv, process.platform === 'win32' ? 'Scripts/python.exe' : 'bin/python')
const req = join(root, 'requirements.txt')
const stamp = join(venv, '.requirements-stamp')

function run(cmd, args, opts = {}) {
  const r = spawnSync(cmd, args, { stdio: 'inherit', ...opts })
  if (r.error) {
    console.error(`Cannot run ${cmd}: ${r.error.message}`)
    process.exit(1)
  }
  if (r.status !== 0) process.exit(r.status ?? 1)
}

// A system Python that already has every requirement (a Docker image, a prepared CI host) runs the script directly:
// no venv, no network. Otherwise the repo .venv is used.
const names = readFileSync(req, 'utf8').split('\n').map((l) => l.trim().split(/[=<>~! ;]/)[0].toLowerCase()).filter(Boolean)
const modules = names.map((n) => (n === 'pillow' ? 'PIL' : n.replace(/-/g, '_')))
const system = process.env.PYTHON || 'python3'
if (spawnSync(system, ['-c', `import ${modules.join(', ')}`], { stdio: 'ignore' }).status === 0) {
  const [script, ...args] = process.argv.slice(2)
  run(system, [script, ...args])
  process.exit(0)
}

if (!existsSync(py)) {
  console.log('Creating Python venv at .venv')
  run(process.env.PYTHON || 'python3', ['-m', 'venv', venv])
}
const current = readFileSync(req, 'utf8')
const installed = existsSync(stamp) ? readFileSync(stamp, 'utf8') : ''
if (current !== installed) {
  console.log('Installing Python requirements')
  run(py, ['-m', 'pip', 'install', '--quiet', '-r', req])
  writeFileSync(stamp, current)
}

const [script, ...args] = process.argv.slice(2)
run(py, [script, ...args])
