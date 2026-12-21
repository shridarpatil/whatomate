import { describe, it, expect } from 'vitest'
import { replaceVariablesWithSamples } from './templatePreview'

describe('replaceVariablesWithSamples', () => {
  it('replaces positional variables by number', () => {
    const samples = [
      { component: 'body', index: 1, value: 'Alex' },
      { component: 'body', index: 2, value: 'A-100' },
    ]
    expect(replaceVariablesWithSamples('Hi {{1}}, order {{2}}', 'body', samples))
      .toBe('Hi Alex, order A-100')
  })

  it('matches out-of-order positional variables on their number', () => {
    const samples = [
      { component: 'body', index: 1, value: 'Y' },
      { component: 'body', index: 2, value: 'X' },
    ]
    expect(replaceVariablesWithSamples('Code {{2}} for {{1}}', 'body', samples)).toBe('Code X for Y')
  })

  it('replaces named variables by param_name', () => {
    const samples = [
      { component: 'body', param_name: 'order_id', value: 'A-100' },
      { component: 'body', param_name: 'customer_name', value: 'Alex' },
    ]
    expect(replaceVariablesWithSamples('Hi {{ customer_name }}, order {{order_id}}', 'body', samples))
      .toBe('Hi Alex, order A-100')
  })

  it('uses one sample for every occurrence of a repeated name', () => {
    const samples = [{ component: 'body', param_name: 'name', value: 'Alex' }]
    expect(replaceVariablesWithSamples('Hi {{name}}, bye {{name}}', 'body', samples)).toBe('Hi Alex, bye Alex')
  })

  it('does not mix index and name lookups', () => {
    const samples = [
      { component: 'body', index: 1, value: 'By index' },
      { component: 'body', param_name: 'name', value: 'By name' },
    ]
    expect(replaceVariablesWithSamples('Hi {{customer_name}}', 'body', samples)).toBe('Hi [customer_name]')
    expect(replaceVariablesWithSamples('Hi {{name}}', 'body', samples)).toBe('Hi By name')
    expect(replaceVariablesWithSamples('Hi {{1}}', 'body', [samples[1]])).toBe('Hi [1]')
  })

  it('keeps samples of other components apart', () => {
    const samples = [
      { component: 'header', param_name: 'name', value: 'Header value' },
      { component: 'body', param_name: 'name', value: 'Body value' },
    ]
    expect(replaceVariablesWithSamples('{{name}}', 'header', samples)).toBe('Header value')
    expect(replaceVariablesWithSamples('Hi {{name}}!', 'body', samples)).toBe('Hi Body value!')
  })

  it('shows the variable name when no sample is set', () => {
    expect(replaceVariablesWithSamples('Hi {{customer_name}} and {{1}}', 'body', [])).toBe('Hi [customer_name] and [1]')
  })

  it('treats null samples as empty', () => {
    expect(replaceVariablesWithSamples('Hi {{1}}', 'body', null)).toBe('Hi [1]')
  })
})
