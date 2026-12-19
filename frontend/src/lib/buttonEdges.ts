import type { ButtonConfig } from '@/types/flow-preview'

/** What the properties panel just did to a buttons node's button list. */
export type ButtonChange =
  | { op: 'add' }
  | { op: 'edit'; index: number }
  | { op: 'remove'; index: number }

export interface ButtonEdgeLike {
  id: string
  sourceHandle?: string | null
}

export interface ButtonEdgePlan<E extends ButtonEdgeLike> {
  /** Edges to take off the canvas. */
  remove: E[]
  /** Edges to put (back) on the canvas on the given handle. */
  place: { edge: E; handle: string }[]
}

/**
 * The handle each button's edges belong on, by position: `button:<id>`, or
 * null while the id is empty or shared with another button of the node.
 * WhatsApp sends the id back, so a shared id cannot pick one route.
 */
export function buttonHandles(buttons: Pick<ButtonConfig, 'id'>[]): (string | null)[] {
  const counts = new Map<string, number>()
  for (const b of buttons) {
    const id = b?.id ?? ''
    counts.set(id, (counts.get(id) ?? 0) + 1)
  }
  return buttons.map((b) => {
    const id = b?.id ?? ''
    return id && counts.get(id) === 1 ? `button:${id}` : null
  })
}

/**
 * Keeps each button of a buttons node attached to its outgoing edge while
 * its id is edited (#441).
 *
 * An edge's handle and saved route are `button:<id>`, but the id is the
 * field being edited, so it cannot identify the button. Each button gets a
 * key that survives id edits, and each edge is owned by a key. After every
 * change the owned edge is moved onto the button's current handle. While
 * the id is empty or shared with another button, the edge is held aside
 * (off the canvas) and comes back once the id is unique again, so typing an
 * id one character at a time never moves another button's edge.
 */
export class ButtonEdgeTracker<E extends ButtonEdgeLike> {
  private keys = new Map<string, string[]>() // node id -> key per button position
  private owner = new Map<string, string>() // edge id -> button key
  private held = new Map<string, E[]>() // button key -> edges held off the canvas
  private seq = 0

  reset() {
    this.keys.clear()
    this.owner.clear()
    this.held.clear()
  }

  forgetNode(nodeId: string) {
    for (const k of this.keys.get(nodeId) ?? []) this.held.delete(k)
    this.keys.delete(nodeId)
  }

  /**
   * Plan the edge changes for one update of a buttons node.
   *
   * `edges` are the node's outgoing edges currently on the canvas, `before`
   * and `after` its buttons around the change.
   */
  update(
    nodeId: string,
    before: Pick<ButtonConfig, 'id'>[],
    after: Pick<ButtonConfig, 'id'>[],
    change: ButtonChange | undefined,
    edges: E[],
  ): ButtonEdgePlan<E> {
    let keys = this.keys.get(nodeId)
    if (!keys || keys.length !== before.length) {
      for (const k of keys ?? []) this.held.delete(k)
      keys = before.map(() => this.newKey())
      for (const e of edges) this.owner.delete(e.id)
    }

    // Edges drawn or loaded since the last update have no owner yet: give
    // them to the button whose (unique) id their handle names.
    const known = new Set(keys)
    const beforeHandles = buttonHandles(before)
    for (const e of edges) {
      const k = this.owner.get(e.id)
      if (k && known.has(k)) continue
      const i = beforeHandles.indexOf(e.sourceHandle ?? null)
      if (i >= 0 && e.sourceHandle) this.owner.set(e.id, keys[i])
      else this.owner.delete(e.id)
    }

    const remove = new Set<E>()
    if (change?.op === 'remove' && change.index >= 0 && change.index < keys.length) {
      const [gone] = keys.splice(change.index, 1)
      this.held.delete(gone)
      for (const e of edges) if (this.owner.get(e.id) === gone) remove.add(e)
    }
    // Panel always says what it did; this only guards a stray update.
    while (keys.length < after.length) keys.push(this.newKey())
    if (keys.length > after.length) {
      for (const k of keys.splice(after.length)) {
        this.held.delete(k)
        for (const e of edges) if (this.owner.get(e.id) === k) remove.add(e)
      }
    }
    this.keys.set(nodeId, keys)

    const handles = buttonHandles(after)
    if (change?.op === 'remove') {
      // Edges no button owns and whose handle no button has are left over
      // from an earlier delete or a hand-edited graph: drop them too.
      const live = new Set(handles.filter(Boolean))
      for (const e of edges) {
        if (this.owner.has(e.id)) continue
        if (e.sourceHandle?.startsWith('button:') && !live.has(e.sourceHandle)) remove.add(e)
      }
    }

    const place: { edge: E; handle: string }[] = []
    const settled = new Map<string, string>() // handle -> owning key
    keys.forEach((k, i) => {
      const handle = handles[i]
      const owned = edges.filter((e) => this.owner.get(e.id) === k && !remove.has(e))
      if (!handle) {
        // On a clash the button already sitting on that handle keeps its
        // edge; only the one that typed its way into the clash is held.
        const id = after[i]?.id ?? ''
        const shared = id ? `button:${id}` : null
        const sitting = shared && !settled.has(shared)
          ? owned.find((e) => e.sourceHandle === shared)
          : undefined
        if (sitting) settled.set(shared!, k)
        const hold = owned.filter((e) => e !== sitting)
        if (hold.length) {
          for (const e of hold) remove.add(e)
          this.held.set(k, [...(this.held.get(k) ?? []), ...hold])
        }
        return
      }
      settled.set(handle, k)
      // One edge per button handle, as onConnect enforces: keep an edge
      // already in place, else the first one moved or brought back.
      const candidates = [...owned, ...(this.held.get(k) ?? [])]
      this.held.delete(k)
      const keep = candidates.find((e) => e.sourceHandle === handle) ?? candidates[0]
      for (const e of candidates) {
        if (e === keep) continue
        if (owned.includes(e)) remove.add(e)
        this.owner.delete(e.id)
      }
      if (keep && keep.sourceHandle !== handle) {
        if (owned.includes(keep)) remove.add(keep)
        place.push({ edge: keep, handle })
      }
    })

    // An edge left on a handle that now belongs to another button (an
    // orphan, or one the user drew while ids clashed) would give that
    // button two routes: drop it.
    for (const e of edges) {
      if (remove.has(e) || !e.sourceHandle) continue
      const k = settled.get(e.sourceHandle)
      if (k && this.owner.get(e.id) !== k) {
        remove.add(e)
        this.owner.delete(e.id)
      }
    }
    for (const p of place) this.owner.set(p.edge.id, settled.get(p.handle)!)

    return { remove: [...remove], place }
  }

  private newKey() {
    this.seq += 1
    return `k${this.seq}`
  }
}
