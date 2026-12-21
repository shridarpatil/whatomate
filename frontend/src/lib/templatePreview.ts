/**
 * A sample value as the template editor stores it in `sample_values`: either
 * `{component, index, value}` for {{n}} or `{component, param_name, value}`
 * for a named variable, never both.
 */
export interface TemplateSampleValue {
  component: string
  index?: number
  param_name?: string
  value: string
}

const isPositional = (name: string) => /^\d+$/.test(name)

/**
 * Replace {{1}} / {{name}} placeholders with their sample values for the
 * template preview. {{n}} matches the sample with `index: n`; {{name}} matches
 * the sample with `param_name: name`, and every occurrence of a repeated name
 * gets the same value. A variable without a sample value is shown as `[name]`.
 */
export function replaceVariablesWithSamples(
  text: string,
  component: string,
  samples?: TemplateSampleValue[] | null,
): string {
  if (!text) return text
  const inComponent = (samples ?? []).filter(s => s.component === component && s.value)
  return text.replace(/\{\{([^}]+)\}\}/g, (_match, varName: string) => {
    const trimmed = varName.trim()
    const sv = isPositional(trimmed)
      ? inComponent.find(s => !s.param_name && s.index === parseInt(trimmed))
      : inComponent.find(s => s.param_name === trimmed)
    return sv?.value || `[${trimmed}]`
  })
}
