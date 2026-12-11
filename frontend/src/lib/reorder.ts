/**
 * Returns a copy of `list` with the item at `from` moved to `to`. Out-of-range
 * or equal indexes return an unchanged copy.
 */
export function moveItem<T>(list: readonly T[], from: number, to: number): T[] {
  const copy = [...list]
  const inRange = (i: number) => Number.isInteger(i) && i >= 0 && i < copy.length
  if (!inRange(from) || !inRange(to) || from === to) return copy
  const [moved] = copy.splice(from, 1)
  copy.splice(to, 0, moved)
  return copy
}

/**
 * Where the item at `index` ends up after moveItem(list, from, to), so a
 * selection can stay on the same item.
 */
export function indexAfterMove(index: number, from: number, to: number): number {
  if (index === from) return to
  if (from < index && index <= to) return index - 1
  if (to <= index && index < from) return index + 1
  return index
}
