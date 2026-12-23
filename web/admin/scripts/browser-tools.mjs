import { existsSync } from 'node:fs'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'

const require = createRequire(
  new URL('../../../.tools/browser/package.json', import.meta.url),
)
const browsers = fileURLToPath(
  new URL('../../../.tools/browser/browsers', import.meta.url),
)
if (existsSync(browsers)) process.env.PLAYWRIGHT_BROWSERS_PATH = browsers
function loadPlaywright() {
  try {
    return require('playwright/test')
  } catch (error) {
    if (error.code !== 'MODULE_NOT_FOUND') throw error
    throw new Error(
      'Install the isolated Chromium test tools with make browser-tools.',
    )
  }
}
export const { chromium, expect } = loadPlaywright()

export const role = (root, kind, name) =>
  root.getByRole(kind, { name, exact: true })
export const button = (root, name) => role(root, 'button', name)
