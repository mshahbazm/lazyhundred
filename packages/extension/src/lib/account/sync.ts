// The one way a list of account records is written to the API: compare the
// list before and after a change, and call create / update / remove for just
// the records that changed. Each kind of record (answers, CVs, applications…)
// supplies its own CollectionOps; this file knows nothing about any of them.

/** How one kind of record is written to the API. Each call returns the record as the server now has it. */
export type CollectionOps<T extends { id: string }> = {
  create(item: T): Promise<T>
  update(before: T, after: T): Promise<T>
  remove(item: T): Promise<void>
  /** True when nothing the server stores differs between the two. */
  same(a: T, b: T): boolean
}

/**
 * Writes the difference between two versions of a list and returns the list as
 * the server now has it, in `after`'s order. Calls run one at a time, so the
 * server sees changes in the order the person made them.
 */
export async function syncCollection<T extends { id: string }>(before: T[], after: T[], ops: CollectionOps<T>): Promise<T[]> {
  const previous = new Map(before.map((item) => [item.id, item]))
  const kept = new Set(after.map((item) => item.id))

  for (const item of before) if (!kept.has(item.id)) await ops.remove(item)

  const result: T[] = []
  for (const item of after) {
    const prev = previous.get(item.id)
    if (!prev) result.push(await ops.create(item))
    else if (ops.same(prev, item)) result.push(prev)
    else result.push(await ops.update(prev, item))
  }
  return result
}

/** Field-by-field equality for the plain JSON values records are made of. */
export function sameJson(a: unknown, b: unknown): boolean {
  return JSON.stringify(a) === JSON.stringify(b)
}
