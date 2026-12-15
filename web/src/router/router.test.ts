import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { runInNewContext } from 'node:vm'
import ts from 'typescript'
import * as vueRouter from 'vue-router'
import { pageTitle } from './pageTitle.js'

const source = readFileSync(new URL('../../src/router/index.ts', import.meta.url), 'utf8')

test('router navigation and fallback retain the configured deployment prefix', async () => {
  for (const base of ['/', '/smartping/', '/nested/app/']) {
    const compiled = ts.transpileModule(source.replace('import.meta.env.BASE_URL', JSON.stringify(base)), {
      compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2020 }
    }).outputText
    const exports = {} as { default: vueRouter.Router }
    runInNewContext(compiled, {
      exports,
      require: (name: string) => {
        // Run the actual route matcher and navigation guards without a browser DOM.
        if (name === 'vue-router') return { ...vueRouter, createWebHistory: vueRouter.createMemoryHistory }
        if (name.startsWith('@/views/') && name.endsWith('.vue')) return { default: {} }
        throw new Error(`Unexpected dependency: ${name}`)
      }
    })
    const router = exports.default
    for (const path of ['/config', '/tools', '/alerts', '/mapping', '/topology', '/reverse', '/']) {
      await router.push(path)
      assert.equal(router.currentRoute.value.path, path)
      assert.equal(router.resolve(path).href, base.replace(/\/$/, '') + path)
      const key = router.currentRoute.value.meta.titleKey
      assert.ok(typeof key === 'string' && key.length > 0)
      assert.equal(pageTitle(key), `${key} - SmartPingNext`)
    }
    await router.push('/unknown/page')
    assert.equal(router.currentRoute.value.path, '/')
    assert.equal(router.resolve(router.currentRoute.value).href, base)
  }
})

test('tab titles identify the local server and fall back to the product name', () => {
  for (const name of [undefined, '', '  ', ' 本机 ']) {
    assert.equal(pageTitle('Dashboard', name), 'Dashboard - SmartPingNext')
  }
  assert.equal(pageTitle('正向监控', ' 阿里云-香港 '), '正向监控 - 阿里云-香港')
  assert.equal(pageTitle('Reverse Monitor', 'Tokyo'), 'Reverse Monitor - Tokyo')
  assert.equal(pageTitle(''), 'SmartPingNext')
})
