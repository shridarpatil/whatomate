/** A sample value as the template editor stores it in `sample_values`. */
export interface TemplateSampleValue {
  component: string
  index: number
  value: string
  param_name?: string
}

/**
 * Replace {{1}} / {{name}} placeholders with their sample values for the
 * template preview. Positional variables match on their number. Named
 * variables match on `param_name` when present, otherwise on their position
 * in the text: the editor stores the n-th variable of a component as
 * `index: n`. A variable without a sample value is shown as `[name]`.
 */
export function replaceVariablesWithSamples(
  text: string,
  component: string,
  samples: TemplateSampleValue[] = [],
): string {
  if (!text) return text
  let position = 0
  return text.replace(/\{\{([^}]+)\}\}/g, (_match, varName: string) => {
    position++
    const trimmed = varName.trim()
    const inComponent = samples.filter(s => s.component === component)
    const sv = /^\d+$/.test(trimmed)
      ? inComponent.find(s => s.index === parseInt(trimmed))
      : inComponent.find(s => s.param_name === trimmed)
        ?? inComponent.find(s => !s.param_name && s.index === position)
    return sv?.value || `[${trimmed}]`
  })
}
