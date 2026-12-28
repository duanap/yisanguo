import { defineStore } from 'pinia'
import { ref, shallowRef } from 'vue'

type Player = { Name: string; Online: boolean; Ready: boolean }
type Face = {
  Name: string
  Suit: string
  Rank: number
  Hint: string
  Group: string
}
type Seat = {
  Camp?: {
    Orders: number
    Linked: boolean
    Gear: Face[] | null
    Delayed: Face[] | null
  }
  Role: string
  Avatar: string
  HP: number
  Max: number
  Dead: boolean
  Count: number
}
type Prompt = {
  Skills?: { Label: string; Target: number }[]
  Peek?: Face[]
  Options?: Record<number, number[]>
  Buttons?: string[]
  Window: number
  Remaining: number
  Choices: string[] | null
  Allowed: number[] | null
  Targets: number[] | null
  Required: number
}
type View = {
  Faces?: Face[]
  Pool?: Face[]
  Focus?: string
  Phase: string
  Current: number
  Victim: number
  Deck: number
  Discard: number
  Result: string
  Reason: string
  Turn: number
  Hand: string[] | null
  Seats: Seat[]
  Prompt: Prompt | null
}
type Event = {
  Seq: number
  What: string
  Seat: number
  Target: number
  Detail: string
}
type Snapshot = {
  Mode: string
  Roster: number
  Name: string
  Seat: number
  Code: string
  Host: number
  Players: Player[]
  Match: string
  LobbyMS: number
  InviteMS: number
  Pass: string
  Invite: string
  View: View | null
  Events: Event[] | null
  Error: string
  Ack: string
  Remaining: number
}

async function api(path: string, data = {}) {
  const res = await fetch('/api/' + path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(data),
  })
  if (res.status === 401) throw new ExpiredSession()
  if (!res.ok) throw Error(await res.text())
  return res.json() as Promise<{ Name: string; Code: string; Ticket: string }>
}
class ExpiredSession extends Error {}
export const useRoom = defineStore('room', () => {
  const room = shallowRef<Snapshot>(),
    name = ref(''),
    status = ref('加载中'),
    error = ref(''),
    received = ref(0),
    pending = ref(false)
  let ws: WebSocket | undefined,
    retry: number | undefined,
    epoch = 0,
    flight: string | undefined
  let warning: number | undefined
  function notify(msg: string) {
    error.value = msg
    clearTimeout(warning)
    warning = window.setTimeout(() => (error.value = ''), 4000)
  }
  function home() {
    epoch++
    clearTimeout(retry)
    ws?.close()
    room.value = undefined
    status.value = ''
    pending.value = false
    flight = undefined
  }
  function reconnect() {
    status.value = '正在恢复对局'
    clearTimeout(retry)
    retry = window.setTimeout(connect, 800)
  }
  async function connect() {
    const e = ++epoch
    try {
      const info = await api('ticket')
      if (e !== epoch) return
      if (!info.Ticket) {
        home()
        return
      }
      const sock = new WebSocket(location.origin.replace(/^http/, 'ws') + '/ws')
      ws = sock
      sock.onopen = () => sock.send(info.Ticket)
      sock.onmessage = (msg) => {
        if (epoch !== e) return
        const data: Snapshot = JSON.parse(msg.data)
        if (data.Error) notify(data.Error)
        if (!data.Code) {
          status.value = '房间已暂停'
          return
        }
        received.value = performance.now()
        room.value = data
        status.value = ''
        if (flight) {
          const last = JSON.parse(flight)
          if (
            data.Ack === last.ID ||
            data.Error ||
            last.Match !== data.Match ||
            last.Window !== data.View?.Prompt?.Window
          ) {
            flight = undefined
            pending.value = false
          } else if (!pending.value) {
            pending.value = true
            sock.send(flight)
          }
        }
      }
      sock.onclose = (ev) => {
        if (e !== epoch) return
        pending.value = false
        if (ev.code === 4001) {
          home()
          status.value = '此席位已在另一页面打开'
          return
        }
        if (ev.code === 4002) {
          home()
          return
        }
        reconnect()
      }
    } catch (err) {
      if (e !== epoch) return
      if (err instanceof ExpiredSession) {
        home()
        name.value = ''
        notify('访客会话已失效，请重新入席')
      } else reconnect()
    }
  }
  async function open(mode = 'me', data = {}) {
    status.value = '正在连接'
    try {
      const info = await api(mode, data)
      name.value = info.Name
      if (info.Code) {
        history.replaceState(null, '', '/')
        await connect()
      } else status.value = ''
    } catch (e) {
      status.value = ''
      if (e instanceof ExpiredSession) {
        home()
        name.value = ''
        notify('访客会话已失效，请重新入席')
      } else notify((e as Error).message)
    }
  }
  function send(Type: string, extra = {}) {
    const s = room.value
    if (
      !s ||
      status.value ||
      pending.value ||
      !ws ||
      ws.readyState !== WebSocket.OPEN
    )
      return
    const message = JSON.stringify({
      Type,
      Match: s.Match,
      Roster: s.Roster,
      ...extra,
    })
    if (Type === 'act') {
      flight = message
      pending.value = true
    }
    ws.send(message)
  }
  function act(extra = {}) {
    const p = room.value?.View?.Prompt
    if (p)
      send('act', {
        Window: p.Window,
        ID: Array.from(crypto.getRandomValues(new Uint32Array(4))).join('-'),
        ...extra,
      })
  }
  window.addEventListener('pageshow', (ev) => {
    if (ev.persisted) location.reload()
  })
  window.addEventListener('pagehide', () => ws?.close())
  return {
    room,
    name,
    status,
    error,
    received,
    pending,
    notify,
    open,
    send,
    act,
  }
})
