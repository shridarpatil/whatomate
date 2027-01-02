import { describe, it, expect } from 'vitest'
import { indexAfterMove, moveItem } from './reorder'

describe('moveItem', () => {
  const list = ['A', 'B', 'C', 'D']

  it('moves an item down', () => {
    expect(moveItem(list, 0, 2)).toEqual(['B', 'C', 'A', 'D'])
  })

  it('moves an item up', () => {
    expect(moveItem(list, 3, 1)).toEqual(['A', 'D', 'B', 'C'])
  })

  it('does not change the original list', () => {
    moveItem(list, 0, 3)
    expect(list).toEqual(['A', 'B', 'C', 'D'])
  })

  it('returns an unchanged copy for the same or out-of-range indexes', () => {
    expect(moveItem(list, 1, 1)).toEqual(list)
    expect(moveItem(list, -1, 2)).toEqual(list)
    expect(moveItem(list, 0, 4)).toEqual(list)
    expect(moveItem(list, 0.5, 2)).toEqual(list)
  })
})

describe('indexAfterMove', () => {
  // Checks every (index, from, to) on a 4-item list against moveItem itself.
  it('follows the same item through every move', () => {
    const list = ['A', 'B', 'C', 'D']
    for (let from = 0; from < list.length; from++) {
      for (let to = 0; to < list.length; to++) {
        const moved = moveItem(list, from, to)
        for (let index = 0; index < list.length; index++) {
          expect(moved[indexAfterMove(index, from, to)]).toBe(list[index])
        }
      }
    }
  })
})
