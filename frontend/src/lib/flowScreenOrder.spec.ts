import { describe, expect, it } from 'vitest'
import { nextScreenNumber, screenOrderProblems } from './flowScreenOrder'

const footer = (action: object) => ({ type: 'Footer', label: 'Next', 'on-click-action': action })
const screen = (id: string, ...children: object[]) => ({ id, layout: { children } })
const navigate = (to: string) => footer({ name: 'navigate', next: { type: 'screen', name: to } })
const complete = footer({ name: 'complete', payload: {} })

describe('screenOrderProblems', () => {
  it('accepts screens in the order customers go through them', () => {
    expect(screenOrderProblems([screen('FORM', navigate('CONFIRM')), screen('CONFIRM', complete)])).toEqual({
      completeNotLast: [],
      backwardNavigation: [],
    })
  })

  it('flags a completing screen that is no longer last', () => {
    const problems = screenOrderProblems([screen('CONFIRM', complete), screen('FORM', navigate('CONFIRM'))])
    expect(problems.completeNotLast).toEqual([0])
    expect(problems.backwardNavigation).toEqual([{ from: 1, to: 0 }])
  })

  it('finds actions nested inside other components', () => {
    const nested = { type: 'Form', name: 'form', children: [navigate('A')] }
    expect(screenOrderProblems([screen('A', complete), screen('B', nested), screen('C', complete)]).backwardNavigation).toEqual([
      { from: 1, to: 0 },
    ])
  })

  it('ignores a single screen and navigate targets that do not exist', () => {
    expect(screenOrderProblems([screen('ONLY', complete)]).completeNotLast).toEqual([])
    expect(screenOrderProblems([screen('A', navigate('GONE')), screen('B', complete)]).backwardNavigation).toEqual([])
  })
})

describe('nextScreenNumber', () => {
  const toId = (n: number) => `SCREEN_${String.fromCharCode(64 + n)}`

  it('uses the next number when nothing was deleted', () => {
    expect(nextScreenNumber(['SCREEN_A', 'SCREEN_B'], toId)).toBe(3)
  })

  it('skips ids still in use after a screen was deleted', () => {
    // [SCREEN_A, SCREEN_B] with SCREEN_A deleted must not add a second SCREEN_B.
    expect(nextScreenNumber(['SCREEN_B'], toId)).toBe(3)
  })
})
