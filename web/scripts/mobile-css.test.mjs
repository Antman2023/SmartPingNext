import assert from 'node:assert/strict'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { build } from 'vite'

test('production CSS preserves Safari 15 breakpoints and the grid fallback', async () => {
  const result = await build({
    root: fileURLToPath(new URL('../', import.meta.url)),
    logLevel: 'silent',
    build: {
      write: false,
      rollupOptions: { input: fileURLToPath(new URL('../src/assets/styles/global.scss', import.meta.url)) }
    }
  })
  const css = result.output.find(file => file.fileName.endsWith('.css')).source.toString()
  assert.match(css, /@media\s*\(max-width:\s*900px\)/)
  assert.match(css, /repeat\(auto-fit,\s*minmax\(260px,\s*1fr\)\)/)
})
