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

  it('replaces named variables with the samples entered in the editor', () => {
    // The editor stores the n-th variable of a component as index n.
    const samples = [
      { component: 'body', index: 1, value: 'Alex' },
      { component: 'body', index: 2, value: 'A-100' },
    ]
    expect(replaceVariablesWithSamples('Hi {{customer_name}}, order {{order_id}}', 'body', samples))
      .toBe('Hi Alex, order A-100')
  })

  it('prefers param_name for named variables', () => {
    const samples = [{ component: 'body', index: 2, value: 'Alex', param_name: 'customer_name' }]
    expect(replaceVariablesWithSamples('Hi {{ customer_name }}', 'body', samples)).toBe('Hi Alex')
  })

  it('keeps samples of other components apart', () => {
    const samples = [
      { component: 'header', index: 1, value: 'Header value' },
      { component: 'body', index: 1, value: 'Body value' },
    ]
    expect(replaceVariablesWithSamples('{{title}}', 'header', samples)).toBe('Header value')
    expect(replaceVariablesWithSamples('Hi {{name}}!', 'body', samples)).toBe('Hi Body value!')
  })

  it('shows the variable name when no sample is set', () => {
    expect(replaceVariablesWithSamples('Hi {{customer_name}} and {{1}}', 'body', [])).toBe('Hi [customer_name] and [1]')
  })
})
