import { describe, it, expect, beforeEach } from 'vitest'
import { ButtonEdgeTracker, buttonHandles, type ButtonChange } from './buttonEdges'

interface E { id: string; sourceHandle?: string | null; target: string }

const ids = (...list: string[]) => list.map((id) => ({ id }))

// A tiny canvas: applies each plan the way the flow builder does, so a test
// can type into a button id one keystroke at a time and read the result.
class Canvas {
  edges: E[] = []
  tracker = new ButtonEdgeTracker<E>()
  buttons: { id: string }[] = []

  constructor(buttons: string[], edges: Record<string, string>) {
    this.buttons = ids(...buttons)
    this.edges = Object.entries(edges).map(([id, target], i) => ({
      id: `e${i}`,
      sourceHandle: `button:${id}`,
      target,
    }))
  }

  apply(after: { id: string }[], change: ButtonChange) {
    const plan = this.tracker.update('menu', this.buttons, after, change, this.edges)
    this.edges = this.edges.filter((e) => !plan.remove.includes(e))
    for (const p of plan.place) this.edges.push({ ...p.edge, id: p.id, sourceHandle: p.handle })
    this.buttons = after
  }

  typeId(index: number, value: string) {
    const after = this.buttons.map((b, i) => (i === index ? { id: value } : b))
    this.apply(after, { op: 'edit', index })
  }

  removeButton(index: number) {
    this.apply(this.buttons.filter((_, i) => i !== index), { op: 'remove', index })
  }

  addButton(id: string) {
    this.apply([...this.buttons, { id }], { op: 'add' })
  }

  /** handle -> target, sorted, for readable assertions. */
  routes() {
    return Object.fromEntries(
      this.edges.map((e) => [e.sourceHandle, e.target]).sort(([a], [b]) => String(a).localeCompare(String(b))),
    )
  }
}

describe('buttonHandles', () => {
  it('gives each unique id its handle', () => {
    expect(buttonHandles(ids('a', 'b'))).toEqual(['button:a', 'button:b'])
  })

  it('gives no handle to empty or shared ids', () => {
    expect(buttonHandles(ids('a', 'a', '', 'b'))).toEqual([null, null, null, 'button:b'])
  })
})

describe('ButtonEdgeTracker', () => {
  let c: Canvas

  beforeEach(() => {
    c = new Canvas(['btn_service', 'btn_sales'], { btn_service: 'N1', btn_sales: 'N2' })
  })

  it('moves the edge when an id is edited', () => {
    c.typeId(0, 'btn_service_query')
    expect(c.routes()).toEqual({ 'button:btn_sales': 'N2', 'button:btn_service_query': 'N1' })
  })

  it('follows the edge through every keystroke', () => {
    for (const v of ['btn_servic', 'btn_servi', 'b', '', 'q', 'qu', 'query']) c.typeId(0, v)
    expect(c.routes()).toEqual({ 'button:btn_sales': 'N2', 'button:query': 'N1' })
  })

  it('ignores title-only edits', () => {
    c.apply(c.buttons.map((b) => ({ ...b })), { op: 'edit', index: 0 })
    expect(c.routes()).toEqual({ 'button:btn_sales': 'N2', 'button:btn_service': 'N1' })
  })

  // Review on #661: btn_a -> N1, btn_ab -> N2; backspace on btn_ab makes it
  // btn_a (a clash), then typing "c" used to move button A's edge.
  it('never moves another button\'s edge through a clash', () => {
    c = new Canvas(['btn_a', 'btn_ab'], { btn_a: 'N1', btn_ab: 'N2' })
    c.typeId(1, 'btn_a')
    expect(c.routes()).toEqual({ 'button:btn_a': 'N1' })
    c.typeId(1, 'btn_ac')
    expect(c.routes()).toEqual({ 'button:btn_a': 'N1', 'button:btn_ac': 'N2' })
  })

  it('gives the edge back to the right button when the clash is solved on the other side', () => {
    c = new Canvas(['btn_a', 'btn_ab'], { btn_a: 'N1', btn_ab: 'N2' })
    c.typeId(1, 'btn_a') // both are btn_a now
    c.typeId(0, 'btn_x') // button A moves away; B keeps btn_a
    expect(c.routes()).toEqual({ 'button:btn_a': 'N2', 'button:btn_x': 'N1' })
  })

  it('removes the edge of a deleted button', () => {
    c.removeButton(0)
    expect(c.routes()).toEqual({ 'button:btn_sales': 'N2' })
  })

  it('keeps edges with the right buttons after deleting one in the middle', () => {
    c = new Canvas(['a', 'b', 'c'], { a: 'N1', b: 'N2', c: 'N3' })
    c.removeButton(1)
    c.typeId(1, 'c2')
    expect(c.routes()).toEqual({ 'button:a': 'N1', 'button:c2': 'N3' })
  })

  // Review on #661: renaming onto a handle that still had an edge saved two
  // edges with the same condition.
  it('never leaves two edges on one handle', () => {
    c.edges.push({ id: 'orphan', sourceHandle: 'button:btn_old', target: 'N9' })
    c.typeId(0, 'btn_old')
    expect(c.edges.filter((e) => e.sourceHandle === 'button:btn_old')).toHaveLength(1)
    expect(c.routes()).toEqual({ 'button:btn_old': 'N1', 'button:btn_sales': 'N2' })
  })

  it('drops orphan edges when a button is deleted', () => {
    c.edges.push({ id: 'orphan', sourceHandle: 'button:btn_gone', target: 'N9' })
    c.removeButton(1)
    expect(c.routes()).toEqual({ 'button:btn_service': 'N1' })
  })

  it('leaves a new button unconnected', () => {
    c.addButton('btn_new')
    c.typeId(2, 'btn_new2')
    expect(c.routes()).toEqual({ 'button:btn_sales': 'N2', 'button:btn_service': 'N1' })
  })

  it('binds an edge drawn after the last update', () => {
    c.addButton('btn_new')
    c.edges.push({ id: 'drawn', sourceHandle: 'button:btn_new', target: 'N3' })
    c.typeId(2, 'btn_newer')
    expect(c.routes()).toEqual({ 'button:btn_newer': 'N3', 'button:btn_sales': 'N2', 'button:btn_service': 'N1' })
  })

  // Independent review of the rework: these used to delete a connection.
  it('keeps an edge drawn on a shared handle once the clash is solved', () => {
    c = new Canvas(['a', 'b'], { a: 'N1', b: 'N2' })
    c.typeId(1, 'a') // clash: b's edge held, a keeps N1
    // The user redraws button a to N3; onConnect replaces a's edge.
    c.edges = c.edges.filter((e) => e.sourceHandle !== 'button:a')
    c.edges.push({ id: 'drawn', sourceHandle: 'button:a', target: 'N3' })
    c.typeId(1, 'ab')
    expect(c.routes()).toEqual({ 'button:a': 'N3', 'button:ab': 'N2' })
  })

  it('keeps an edge on a shared handle when another button is deleted', () => {
    c = new Canvas(['a', 'b', 'c'], { a: 'N1', b: 'N2', c: 'N3' })
    c.typeId(1, 'a')
    c.edges = c.edges.filter((e) => e.sourceHandle !== 'button:a')
    c.edges.push({ id: 'drawn', sourceHandle: 'button:a', target: 'N4' })
    c.removeButton(2)
    expect(c.routes()).toEqual({ 'button:a': 'N4' })
  })

  it('keeps the edge of a flow saved with a repeated id when the repeat is fixed', () => {
    for (const fix of [0, 1]) {
      c = new Canvas(['a', 'a'], { a: 'N1' })
      c.typeId(fix, 'b')
      expect(c.routes()).toEqual({ 'button:a': 'N1' })
    }
  })

  it('reports held edges so a save can be refused', () => {
    c.typeId(0, '')
    expect(c.tracker.heldEdges('menu').map((e) => e.target)).toEqual(['N1'])
    c.typeId(0, 'x')
    expect(c.tracker.heldEdges('menu')).toEqual([])
  })

  it('brings a held edge back when the same id is typed again', () => {
    c = new Canvas(['a'], { a: 'N1' })
    c.typeId(0, '')
    c.typeId(0, 'a')
    expect(c.routes()).toEqual({ 'button:a': 'N1' })
    expect(c.tracker.heldEdges('menu')).toEqual([])
  })

  it('brings a held edge back when a clash is undone by retyping', () => {
    c = new Canvas(['btn_a', 'btn_ab'], { btn_a: 'N1', btn_ab: 'N2' })
    c.typeId(1, 'btn_a')
    c.typeId(1, 'btn_ab')
    expect(c.routes()).toEqual({ 'button:btn_a': 'N1', 'button:btn_ab': 'N2' })
  })

  it('gives a moved edge a new id, so an edge drawn on its old handle does not replace it', () => {
    c = new Canvas(['a', 'x'], { a: 'T' })
    const oldId = c.edges[0].id
    c.typeId(0, 'b')
    expect(c.edges[0].id).not.toBe(oldId)
    c.typeId(1, 'a')
    // Vue Flow names a drawn edge after its handle, so the new edge can get
    // the moved edge's old id; it replaces any edge with that id.
    c.edges = [...c.edges.filter((e) => e.id !== oldId), { id: oldId, sourceHandle: 'button:a', target: 'T' }]
    c.typeId(1, 'a')
    expect(c.routes()).toEqual({ 'button:a': 'T', 'button:b': 'T' })
  })

  it('does not hold an edge drawn with the id of a held edge', () => {
    c = new Canvas(['a', 'x'], { a: 'T' })
    const heldId = c.edges[0].id
    c.typeId(0, '') // a's edge is held
    c.typeId(1, 'a')
    c.edges.push({ id: heldId, sourceHandle: 'button:a', target: 'T' }) // drawn, same id
    c.apply(c.buttons.map((b) => ({ ...b })), { op: 'edit', index: 0 }) // a title edit
    expect(c.routes()).toEqual({ 'button:a': 'T' })
    c.typeId(0, 'z')
    expect(c.routes()).toEqual({ 'button:a': 'T', 'button:z': 'T' })
  })

  it('starts over after reset', () => {
    c.typeId(0, '')
    c.tracker.reset()
    c.typeId(1, 'btn_sales2')
    expect(c.routes()).toEqual({ 'button:btn_sales2': 'N2' })
  })
})
