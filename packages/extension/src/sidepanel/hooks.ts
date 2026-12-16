import { useEffect, useState } from 'react'
import * as account from '../lib/account'
import * as store from '../lib/store'
import { type AccountData, type DeviceStorage, accountDefaults, deviceDefaults } from '../lib/types'

/** A live value: what it is now, how to change it, and whether the first real read has landed. */
type Live<T> = [T, (v: T) => void, boolean]

/** The one read-follow-write pattern both hooks share. */
function useLive<T>(source: {
  initial: T
  read: () => Promise<T>
  follow: (cb: (v: T) => void) => () => void
  write: (v: T) => Promise<unknown>
}, deps: unknown[]): Live<T> {
  const [state, setState] = useState<{ value: T; loaded: boolean }>({ value: source.initial, loaded: false })

  useEffect(() => {
    let alive = true
    // A live notification can arrive while the initial read is in flight.
    // Never put that older value back, even across a sign-out.
    let changed = false
    const off = source.follow((value) => {
      changed = true
      setState({ value, loaded: true })
    })
    void source.read().then(
      (value) => { if (alive && !changed) setState({ value, loaded: true }) },
      () => { if (alive && !changed) setState({ value: source.initial, loaded: true }) },
    )
    return () => {
      alive = false
      off()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps)

  const save = (v: T) => {
    setState({ value: v, loaded: true })
    void source.write(v)
  }
  return [state.value, save, state.loaded]
}

// `loaded` is false until the first real read lands — render-gating on it
// avoids UI decisions made against the defaults (e.g. sections auto-opening).

/** One key of this browser's own storage (session, settings, working material). */
export function useStore<K extends keyof DeviceStorage>(key: K): Live<DeviceStorage[K]> {
  return useLive(
    {
      initial: deviceDefaults()[key],
      read: () => store.get(key),
      follow: (cb) => store.onChange(key, cb),
      write: (v) => store.set(key, v),
    },
    [key],
  )
}

/** One key of the person's account data (lives in the API). */
export function useAccount<K extends keyof AccountData>(key: K): Live<AccountData[K]> {
  return useLive(
    {
      initial: accountDefaults()[key],
      read: () => account.get(key),
      follow: (cb) => account.onChange(key, cb),
      write: (v) => account.update(key, () => v),
    },
    [key],
  )
}
