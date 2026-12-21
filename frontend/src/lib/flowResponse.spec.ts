import { describe, it, expect } from 'vitest'
import { flowResponseFields } from './flowResponse'

describe('flowResponseFields', () => {
  it('lists each answer and leaves out flow_token', () => {
    expect(flowResponseFields({ flow_token: 'tok', full_name: 'Asha Rao', email: 'asha@example.com' })).toEqual([
      { key: 'full_name', value: 'Asha Rao' },
      { key: 'email', value: 'asha@example.com' },
    ])
  })

  it('joins multi-select answers and keeps numbers and booleans', () => {
    expect(flowResponseFields({ interests: ['pricing', 'demo'], guests: 3, opt_in: false })).toEqual([
      { key: 'interests', value: 'pricing, demo' },
      { key: 'guests', value: '3' },
      { key: 'opt_in', value: 'false' },
    ])
  })

  it('shows nested values as JSON', () => {
    expect(flowResponseFields({ address: { city: 'Pune' } })).toEqual([{ key: 'address', value: '{"city":"Pune"}' }])
  })

  it('skips empty answers and handles a missing response', () => {
    expect(flowResponseFields({ note: '', other: null })).toEqual([])
    expect(flowResponseFields(undefined)).toEqual([])
    expect(flowResponseFields(null)).toEqual([])
  })

  it('skips multi-selects with nothing picked', () => {
    expect(flowResponseFields({ interests: [], extras: [null, null], size: ['', 'M'] })).toEqual([{ key: 'size', value: 'M' }])
  })
})
