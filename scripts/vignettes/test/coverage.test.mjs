import test from 'node:test'
import assert from 'node:assert/strict'
import { checkCoverage, checkRepo, listRoutes, parseMatrix } from '../check-coverage.mjs'

const md = (rows) => `<!-- screen-matrix:start -->
| Screen | Route or component | Beats | Status |
|---|---|---|---|
${rows.join('\n')}
<!-- screen-matrix:end -->`

test('parseMatrix reads targets, beats and status', () => {
  const [row] = parseMatrix(md(['| Landing | `/` `Home` | `first-visit#landing` | Shot |']))
  assert.deepEqual(row.targets, ['/', 'Home'])
  assert.deepEqual(row.beats, [{ vignette: 'first-visit', beat: 'landing' }])
  assert.equal(row.status, 'Shot')
})

test('checkCoverage flags unmapped routes, dialogs and missing beats', () => {
  const { errors } = checkCoverage({
    appSource: '<Home path="/" /><Why path="/why" />',
    dialogComponents: ['JoinShowModal'],
    beats: new Map([['first-visit', new Set(['landing'])]]),
    markdown: md([
      '| Landing | `/` | `first-visit#landing`, `first-visit#gone` | Shot |',
      '| Docs | `/docs` | | Walked |',
    ]),
  })
  assert.deepEqual(errors.sort(), [
    '"Docs": status Walked needs at least one vignette#beat',
    '"Landing": first-visit has no beat gone',
    'dialog JoinShowModal is not in the screen matrix',
    'route /why is not in the screen matrix',
  ])
  assert.deepEqual(listRoutes('<A path="/a" /><B path="/b/:id" />'), ['/a', '/b/:id'])
})

test('the repository screen matrix covers every route and dialog', () => {
  const { errors } = checkRepo()
  assert.deepEqual(errors, [])
})
