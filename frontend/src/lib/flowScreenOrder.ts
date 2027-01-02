interface OrderScreen {
  id: string
  layout?: { children?: unknown[] }
}

interface ClickAction {
  name?: string
  next?: { name?: string }
}

export interface ScreenOrderProblems {
  /** Indexes of screens with a "Complete Flow" action that are not last. */
  completeNotLast: number[]
  /** Navigate actions that point at a screen earlier in the list. */
  backwardNavigation: { from: number; to: number }[]
}

/**
 * Checks a WhatsApp Flow's screen list against what the backend expects when
 * saving to Meta. The backend treats list order as the order customers move
 * through the screens: only the last screen may complete the flow, and each
 * screen receives the fields of the screens listed before it.
 */
export function screenOrderProblems(screens: OrderScreen[]): ScreenOrderProblems {
  const problems: ScreenOrderProblems = { completeNotLast: [], backwardNavigation: [] }
  if (screens.length < 2) return problems

  const indexById = new Map(screens.map((s, i) => [s.id, i]))
  screens.forEach((screen, i) => {
    for (const action of clickActions(screen.layout?.children ?? [])) {
      if (action.name === 'complete' && i !== screens.length - 1 && !problems.completeNotLast.includes(i)) {
        problems.completeNotLast.push(i)
      }
      if (action.name === 'navigate') {
        const to = indexById.get(action.next?.name ?? '')
        if (to !== undefined && to < i) problems.backwardNavigation.push({ from: i, to })
      }
    }
  })
  return problems
}

function clickActions(children: unknown[]): ClickAction[] {
  const actions: ClickAction[] = []
  for (const child of children) {
    if (!child || typeof child !== 'object') continue
    const c = child as { 'on-click-action'?: ClickAction; children?: unknown[] }
    if (c['on-click-action']) actions.push(c['on-click-action'])
    if (Array.isArray(c.children)) actions.push(...clickActions(c.children))
  }
  return actions
}

/** The next SCREEN_<letters> id and title number not already used. */
export function nextScreenNumber(existingIds: string[], toId: (n: number) => string): number {
  const used = new Set(existingIds)
  let n = existingIds.length + 1
  while (used.has(toId(n))) n++
  return n
}
