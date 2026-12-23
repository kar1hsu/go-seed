import assert from 'node:assert/strict'
import {
  copyFile,
  mkdir,
  mkdtemp,
  realpath,
  rm,
  writeFile,
} from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { pathToFileURL } from 'node:url'

test('the checkout browser directory wins before Playwright loads', async (t) => {
  const root = await mkdtemp(join(await realpath(tmpdir()), 'browser-tools-'))
  const old = process.env.PLAYWRIGHT_BROWSERS_PATH
  t.after(async () => {
    if (old === undefined) delete process.env.PLAYWRIGHT_BROWSERS_PATH
    else process.env.PLAYWRIGHT_BROWSERS_PATH = old
    await rm(root, { recursive: true, force: true })
  })
  const tools = join(root, '.tools/browser')
  const stub = join(tools, 'node_modules/playwright')
  const scripts = join(root, 'web/admin/scripts')
  const browsers = join(tools, 'browsers')
  await mkdir(stub, { recursive: true })
  await mkdir(scripts, { recursive: true })
  await mkdir(browsers)
  await writeFile(
    join(stub, 'test.js'),
    'exports.chromium = process.env.PLAYWRIGHT_BROWSERS_PATH',
  )
  const entry = join(scripts, 'browser-tools.mjs')
  await copyFile(new URL('./browser-tools.mjs', import.meta.url), entry)
  process.env.PLAYWRIGHT_BROWSERS_PATH = join(root, 'other-checkout')
  const { chromium } = await import(pathToFileURL(entry))
  assert.equal(chromium, browsers)
})
