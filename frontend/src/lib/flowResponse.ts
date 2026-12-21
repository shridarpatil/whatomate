export interface FlowResponseField {
  key: string
  value: string
}

/**
 * The answers of a WhatsApp Flow submission, ready to list in a chat bubble.
 * flow_token is WhatsApp's correlation id, not an answer, so it is left out,
 * and so is any answer that formats to nothing (null, '', [], [null]).
 * Lists are joined with commas; anything else non-scalar is shown as JSON.
 */
export function flowResponseFields(response: Record<string, unknown> | null | undefined): FlowResponseField[] {
  if (!response) return []
  return Object.entries(response)
    .filter(([key]) => key !== 'flow_token')
    .map(([key, value]) => ({ key, value: formatValue(value) }))
    .filter(field => field.value !== '')
}

function formatValue(value: unknown): string {
  if (value === null || value === undefined) return ''
  if (Array.isArray(value) && value.every(v => typeof v !== 'object' || v === null)) {
    return value.filter(v => v !== null && v !== undefined && v !== '').join(', ')
  }
  if (typeof value === 'object') return JSON.stringify(value)
  return String(value)
}
