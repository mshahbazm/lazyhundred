// This browser's own storage (chrome.storage.local): the session token, device
// settings and working material (DeviceStorage). The person's account data is
// not here: it lives in the API, through lib/account/. Plus a small session
// area (chrome.storage.session, memory only) for caches: see SessionStorage.

import {
  type DeviceStorage,
  type SessionStorage,
  deviceDefaults,
  normalizeJobFilters,
  normalizeSettings,
  sessionDefaults,
} from './types'

type Key = keyof DeviceStorage

// chrome.storage has no atomic read-modify-write, so two update() calls on the
// same key can each read the old value and then clobber the other's field.
// Serialize every WRITE to a key through a per-key promise chain: a queued
// task runs only after the previous one has committed, so update()'s read
// always sees the latest value.
const writeChains = new Map<Key, Promise<unknown>>()

function enqueue<R>(key: Key, task: () => Promise<R>): Promise<R> {
  const prev = writeChains.get(key) ?? Promise.resolve()
  const run = prev.then(task, task) // run even if the previous task rejected
  writeChains.set(key, run.catch(() => undefined)) // a failure must not wedge the queue
  return run
}

export async function get<K extends Key>(key: K): Promise<DeviceStorage[K]> {
  const res = await chrome.storage.local.get(key)
  const value = (res[key] ?? deviceDefaults()[key]) as DeviceStorage[K]
  // Settings saved by older versions are migrated transparently on read.
  if (key === 'settings') return normalizeSettings(value) as DeviceStorage[K]
  if (key === 'jobFilters') return normalizeJobFilters(value) as DeviceStorage[K]
  return value
}

export function set<K extends Key>(key: K, value: DeviceStorage[K]): Promise<void> {
  return enqueue(key, () => chrome.storage.local.set({ [key]: value }))
}

export function update<K extends Key>(
  key: K,
  fn: (current: DeviceStorage[K]) => DeviceStorage[K],
): Promise<DeviceStorage[K]> {
  // Read and write inside one queued task — and via the raw API, not set(),
  // which would re-enqueue on this key and deadlock — so the pair is atomic.
  return enqueue(key, async () => {
    const next = fn(await get(key))
    await chrome.storage.local.set({ [key]: next })
    return next
  })
}

export function onChange<K extends Key>(key: K, cb: (value: DeviceStorage[K]) => void): () => void {
  const listener = (changes: { [k: string]: chrome.storage.StorageChange }, area: string) => {
    if (area !== 'local' || !changes[key]) return
    const value = changes[key].newValue ?? deviceDefaults()[key]
    cb((key === 'jobFilters' ? normalizeJobFilters(value) : value) as DeviceStorage[K])
  }
  chrome.storage.onChanged.addListener(listener)
  return () => chrome.storage.onChanged.removeListener(listener)
}

/** Keys earlier versions kept here that nothing reads any more: removed when
 *  the extension is installed or updated. */
const LEGACY_KEYS = [
  'fitScores', // the on-page fit cache: fits live on the account now (POST /v1/page-fit)
  'intake', // the AI-guided profile builder's transcript: the extension holds no AI now
]

export async function dropLegacyKeys(): Promise<void> {
  await chrome.storage.local.remove(LEGACY_KEYS)
  // Settings strip their removed keys on read (LEGACY_SETTINGS_KEYS); writing
  // them back once takes those keys (an old AI key among them) off the disk too.
  await update('settings', (s) => s)
}

// ---------- Session area: caches that last while the browser is open ----------
// Keys are prefixed so they never meet the account layer's session copy, which
// shares chrome.storage.session.

type SessionKey = keyof SessionStorage
const SESSION_PREFIX = 'device.'

export async function getSession<K extends SessionKey>(key: K): Promise<SessionStorage[K]> {
  const name = SESSION_PREFIX + key
  const res = await chrome.storage.session.get(name)
  return (res[name] ?? sessionDefaults()[key]) as SessionStorage[K]
}

export function setSession<K extends SessionKey>(key: K, value: SessionStorage[K]): Promise<void> {
  return chrome.storage.session.set({ [SESSION_PREFIX + key]: value })
}

// Read the session hint locally. Detecting a job page must never make a
// network request. The server still enforces actual access on every action.
export async function proAccessUntil(): Promise<number> {
  const [auth, pro] = await Promise.all([get('auth'), getSession('overlayPro')])
  if (!auth || !pro || pro.userId !== auth.userId) return 0
  return pro.expiresAt ? Date.parse(pro.expiresAt) : Infinity
}

export function onSessionChange<K extends SessionKey>(key: K, cb: () => void): () => void {
  const listener = (changes: Record<string, chrome.storage.StorageChange>, area: string) => {
    if (area === 'session' && changes[SESSION_PREFIX + key]) cb()
  }
  chrome.storage.onChanged.addListener(listener)
  return () => chrome.storage.onChanged.removeListener(listener)
}

/** Forgets every session cache (sign-out, plan change). */
export function clearSession(): Promise<void> {
  return chrome.storage.session.remove(Object.keys(sessionDefaults()).map((k) => SESSION_PREFIX + k))
}
