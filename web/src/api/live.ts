import { BASE, getCampaign, pathOf } from '.'
import { ApiError } from './error'
import type { Campaign, DeliveryEvent } from './types'

export interface LiveHandlers {
  state: (campaign: Campaign) => void
  delivery: (event: DeliveryEvent) => void
  /** Why nothing arrives any more, and null when it works again. */
  interrupted: (error: ApiError | null) => void
  /** There is no such campaign. Nothing follows. */
  gone: (error: ApiError) => void
}

/** Seconds before each try. One lost connection is normal, for example at a restart. */
const PAUSES = [0, 1, 2, 4, 8, 16, 30]
const STABLE = 10_000

/**
 * Loads a campaign and then follows its changes until it is finished.
 *
 * EventSource would connect again by itself, but it cannot say why it failed: an
 * unknown campaign and a server that is not running look the same. So every error
 * closes it, and a normal request finds the reason first.
 */
export function follow(id: string, on: LiveHandlers): { stop: () => void; retry: () => void } {
  let source: EventSource | undefined
  let timer: ReturnType<typeof setTimeout> | undefined
  let stable: ReturnType<typeof setTimeout> | undefined
  let failures = 0
  let interrupted = false
  let run = 0 // answers and events of an earlier connection are ignored

  function close() {
    run++
    clearTimeout(timer)
    clearTimeout(stable)
    stable = undefined
    source?.close()
    source = undefined
  }

  function works() {
    if (interrupted) on.interrupted(null)
    interrupted = false
  }

  function failed(error: ApiError) {
    close()
    const pause = PAUSES[Math.min(failures, PAUSES.length - 1)]!
    failures++
    if (failures > 1) {
      interrupted = true
      on.interrupted(error)
    }
    timer = setTimeout(connect, pause * 1000)
  }

  async function connect() {
    close()
    const mine = run
    let campaign: Campaign
    try {
      campaign = await getCampaign(id)
    } catch (e) {
      if (mine !== run) return
      const error = e instanceof ApiError ? e : new ApiError(0, { code: 'unexpected_response' })
      if (error.status === 404) on.gone(error)
      else failed(error)
      return
    }
    if (mine !== run) return
    on.state(campaign)
    if (campaign.status === 'completed') works()
    else open()
  }

  function open() {
    const mine = run
    const stream = new EventSource(BASE + pathOf(id) + '/events')
    source = stream
    const lost = () => mine === run && failed(new ApiError(0, { code: 'stream_lost' }))
    stream.onerror = lost
    function listen<T>(name: string, handle: (data: T) => void) {
      stream.addEventListener(name, (event) => {
        if (mine !== run) return
        let data: T
        try {
          data = JSON.parse((event as MessageEvent<string>).data) as T
        } catch {
          lost()
          return
        }
        handle(data)
      })
    }
    listen<Campaign>('state', (campaign) => {
      works()
      stable ??= setTimeout(() => (failures = 0), STABLE)
      if (campaign.status === 'completed') close() // EventSource would connect forever
      on.state(campaign)
    })
    listen<DeliveryEvent>('delivery', on.delivery)
  }

  void connect()
  return { stop: close, retry: () => void connect() }
}
