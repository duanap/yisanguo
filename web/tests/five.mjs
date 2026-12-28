import { chromium } from 'playwright'
import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { mkdirSync } from 'node:fs'
import { once } from 'node:events'
import { setTimeout as sleep } from 'node:timers/promises'

const legends = process.env.H160 === '1'
const expanded = legends || process.env.Y160 === '1'
let skills = 0
const addr = '127.0.0.1:18973',
  url = 'http://' + addr
assert(
  process.env.ROOM_BIN && process.env.DATABASE_URL,
  'use isolated local test database and ROOM_BIN',
)
assert(
  ['127.0.0.1', 'localhost'].includes(
    new URL(process.env.DATABASE_URL).hostname,
  ),
)
mkdirSync('test-results', { recursive: true })
let proc, browser
const seats = [],
  errors = []
async function until(test, label) {
  const start = Date.now()
  while (!(await test())) {
    if (Date.now() - start > 10000) throw Error('timeout ' + label)
    await sleep(25)
  }
}
async function start() {
  proc = spawn(process.env.ROOM_BIN, ['-addr', addr, '-web', 'dist'], {
    windowsHide: true,
    stdio: 'inherit',
  })
  await until(async () => {
    assert.equal(proc.exitCode, null)
    return fetch(url)
      .then((r) => r.ok)
      .catch(() => false)
  }, 'startup')
}
async function stop() {
  if (proc && proc.exitCode === null && proc.signalCode === null) {
    const exit = once(proc, 'exit')
    proc.kill()
    await exit
  }
}
function listen(page, i) {
  const seat = { page, connections: 0, frames: 0, acks: 0 }
  page.on('pageerror', (err) => errors.push(err.message))
  page.on('websocket', (ws) => {
    seat.connections++
    ws.on('framereceived', (e) => {
      const data = JSON.parse(e.payload)
      seat.frames++
      seat.data = data
      if (data.Ack) seat.acks++
      if (data.Error) errors.push(data.Error)
      if (data.Seat !== i + 1) errors.push('wrong seat')
      if (data.Seat !== data.Host && (data.Pass || data.Invite))
        errors.push('invite leak')
      if (data.View) {
        if (
          legends &&
          data.View.Prompt?.Peek &&
          data.View.Seats[i].Avatar !== '诸葛亮'
        )
          errors.push('private deck leak')
        if (
          legends &&
          data.View.Phase === '选头像' &&
          data.View.Seats.some((x, j) => j !== i && x.Avatar)
        )
          errors.push('pick leak')
        const v = data.View
        if (expanded) {
          if ((v.Faces?.length ?? 0) !== (v.Hand?.length ?? 0))
            errors.push('hand/face mismatch')
          if (v.Seats.some((s) => 'Faces' in s || 'Locked' in s || !s.Camp))
            errors.push('bad camp projection')
        }
        if (
          /"Seed"|"Key"|"Inputs"|"State"|"Choices":\[.*\].*"Choices":\[/.test(
            e.payload,
          )
        )
          errors.push('private fields')
        for (const [j, s] of v.Seats.entries()) {
          if ('Hand' in s || 'Choices' in s) errors.push('other hand')
          if (j !== i && s.Role && s.Role !== '主公' && !s.Dead && !v.Result)
            errors.push('identity leak')
        }
        if (
          v.Phase !== '选头像' &&
          !v.Seats[i].Dead &&
          (v.Hand?.length || 0) !== v.Seats[i].Count
        )
          errors.push('hand count')
      }
    })
  })
  return seat
}
const btn = (page, k) => page.locator('[data-test="' + k + '"]')
async function shot(page, name) {
  await page.screenshot({ path: 'test-results/' + name + '.png' })
}
async function checkAll() {
  for (const { page } of seats) {
    const bad = await page.evaluate(() =>
      [...document.querySelectorAll('.other,.controls,.card,.center')].some(
        (el) => {
          const b = el.getBoundingClientRect()
          return b.bottom > innerHeight + 2 || b.top < 0
        },
      ),
    )
    assert(!bad, 'vertical overflow')
  }
}
try {
  await start()
  browser = await chromium.launch({
    executablePath: process.env.CHROME_BIN || undefined,
  })
  const sizes = [
    [1440, 900],
    [844, 390],
    [667, 375],
    [1280, 720],
    [1024, 768],
  ]
  for (const [i, [width, height]] of sizes.entries()) {
    const ctx = await browser.newContext({
      viewport: { width, height },
      reducedMotion: 'reduce',
      permissions: ['clipboard-read', 'clipboard-write'],
    })
    // Duplicate the first player command before receiving its acknowledgement.
    await ctx.addInitScript(() => {
      const send = WebSocket.prototype.send
      let replay = true
      WebSocket.prototype.send = function (data) {
        send.call(this, data)
        if (
          replay &&
          typeof data === 'string' &&
          data.startsWith('{') &&
          JSON.parse(data).Type === 'act'
        ) {
          replay = false
          send.call(this, data)
        }
      }
    })
    const page = await ctx.newPage()
    page.setDefaultTimeout(5000)
    seats.push(listen(page, i))
  }
  const host = seats[0].page
  await host.goto(url)
  await host.locator('.mask').waitFor({ state: 'hidden' })
  await shot(host, 'home')
  await host.locator('input').first().fill('长风')
  if (legends) {
    await btn(host, 'guide').click()
    await until(
      async () => (await host.locator('[data-test=entry]').count()) === 10,
      'codex',
    )
    await host.getByPlaceholder('搜索武将、技能或职责').fill('续脉')
    assert.equal(await host.locator('[data-test=entry]').count(), 1)
    await btn(host, 'close-guide').click()
    await btn(host, 'legends').click()
  } else if (expanded) await btn(host, 'beacon').click()
  await btn(host, 'enter').click()
  await btn(host, 'copy').waitFor()
  const first = seats[0].data
  await btn(host, 'rotate').click()
  await until(() => seats[0].data.Invite !== first.Invite, 'rotate')
  await btn(host, 'copy').click()
  const link = await host.evaluate(() => navigator.clipboard.readText())
  const code = seats[0].data.Code
  assert(link.includes(seats[0].data.Invite))
  for (let i = 1; i < 5; i++) {
    const page = seats[i].page
    await page.goto(i === 1 ? url : link)
    await page.locator('.mask').waitFor({ state: 'hidden' })
    await page
      .locator('input')
      .first()
      .fill(['', '青崖', '星河', '知秋', '小满'][i])
    if (i === 1) {
      await page.getByText('输入房间号加入').click()
      await page.locator('input[placeholder="六位房间号"]').fill(code)
      await page.locator('input[placeholder="六位口令"]').fill(first.Pass)
      await btn(page, 'enter').click()
      await page.locator('.toast').waitFor()
      await page
        .locator('input[placeholder="六位口令"]')
        .fill(seats[0].data.Pass)
    }
    await btn(page, 'enter').click()
    await btn(page, 'ready').waitFor()
    assert(!page.url().includes('invite='))
  }
  assert.equal(
    new Set(
      await Promise.all(
        seats.map(async (s) => (await s.page.context().cookies())[0].value),
      ),
    ).size,
    5,
  )
  await until(
    () => seats.every((s) => s.data?.Players.every((x) => x.Online)),
    'all online',
  )
  assert(!seats[0].data.Invite)
  assert(
    seats.every(
      (s) => s.data.Mode === (legends ? 'H160' : expanded ? 'Y160' : ''),
    ),
  )
  await shot(host, 'lobby')
  await btn(host, 'ready').click()
  await until(() => seats[0].data.Players[0].Ready, 'ready')
  await seats[2].page.reload()
  await until(
    () => seats.every((s) => s.data.Players.every((x) => x.Online && !x.Ready)),
    'reset ready',
  )
  await Promise.all(seats.map((s) => btn(s.page, 'ready').click()))
  await until(() => seats.every((s) => s.data.View?.Phase === '选头像'), 'pick')
  assert.equal(
    new Set(seats.flatMap((s) => s.data.View.Prompt.Choices)).size,
    10,
  )
  if (legends) {
    await shot(host, 'draft')
    await shot(seats[2].page, 'draft-small')
  }
  const selectedNames = seats.map(
    (s, i) => s.data.View.Prompt.Choices[i === 0 ? 0 : (i - 1) % 2],
  )
  await btn(host, 'choice').first().click()
  await until(() => seats[0].acks === 2, 'duplicate private choice receipt')
  assert(seats.slice(1).every((s) => s.data.View.Seats[0].Avatar === ''))
  await Promise.all(
    seats.slice(1).map((s, i) =>
      btn(s.page, 'choice')
        .nth(i % 2)
        .click(),
    ),
  )
  await until(() => seats.every((s) => s.data.View?.Phase === '出牌'), 'dealt')
  console.log(
    '5 isolated cookies, rotated invite, join, ready reset, pick, deal OK',
  )
  if (legends) {
    const chosen = seats[0].data.View.Seats.map((x) => x.Avatar)
    assert.equal(new Set(chosen).size, 5)
    assert.deepEqual(chosen, selectedNames)
    assert(chosen.every((x) => x.length > 1))
    console.log('heroes', chosen)
  }
  await shot(host, 'table')
  await shot(seats[2].page, 'small')
  await checkAll()
  const old = seats[4]
  const replacement = listen(await old.page.context().newPage(), 4)
  await replacement.page.goto(url)
  await until(() => replacement.data?.View, 'takeover')
  await old.page.getByText('重新接管').waitFor()
  await old.page.close()
  seats[4] = replacement
  const refreshed = seats[3]
  const before = refreshed.frames
  await refreshed.page.reload()
  await until(
    () => refreshed.frames > before && refreshed.data?.View,
    'refresh',
  )
  // A closed tab simulates a client losing its transport while retaining cookies.
  const ctx = refreshed.page.context()
  await refreshed.page.close()
  await until(() => !seats[0].data.Players[3].Online, 'disconnect')
  seats[3] = listen(await ctx.newPage(), 3)
  await seats[3].page.goto(url)
  await until(
    () => seats.every((s) => s.data?.Players.every((x) => x.Online)),
    'return',
  )
  console.log('takeover, refresh, disconnected seat recovery OK')
  const observed = new Set(),
    used = new Set()
  let sealedReload = false
  let restarted = false,
    guarded = false,
    discarded = false,
    rescued = false,
    steps = 0
  while (!seats[0].data.View.Result) {
    await until(
      () => seats.some((s) => s.data.View.Prompt) || seats[0].data.View.Result,
      'turn',
    )
    if (seats[0].data.View.Result) break
    assert(++steps < 1300)
    const actor = seats.find((s) => s.data.View.Prompt)
    const { page, data } = actor
    const v = data.View,
      w = v.Prompt
    observed.add(v.Phase)
    if (
      v.Phase === '防御' &&
      !restarted &&
      (!expanded ||
        !v.Seats[data.Seat - 1].Camp.Gear?.some((x) => x.Group === '护具'))
    ) {
      await sleep(2900) // allow a durable clock checkpoint
      const versions = seats.map((s) => s.frames)
      await stop()
      await sleep(1100)
      await start()
      await until(
        () =>
          seats.every(
            (s, i) =>
              s.frames > versions[i] && s.data.Players.every((p) => p.Online),
          ),
        'restart',
      )
      assert.equal(actor.data.View.Prompt.Window, w.Window)
      assert.deepEqual(actor.data.View.Hand, v.Hand)
      assert.equal(actor.data.Match, data.Match)
      assert.deepEqual(
        actor.data.View.Seats.map((x) => x.Avatar),
        v.Seats.map((x) => x.Avatar),
      )
      assert(actor.data.View.Prompt.Remaining <= 8000)
      await until(
        () => actor.data.View.Prompt?.Window !== w.Window,
        'real defense timeout',
      )
      const hp = v.Seats[data.Seat - 1].HP
      assert(actor.data.View.Seats[data.Seat - 1].HP < hp)
      console.log('checkpointed clock and automatic defense timeout OK')
      restarted = true
      continue
    }
    const click = async (sel) => page.locator(sel).click()
    const slot = (n) => click('[data-slot="' + n + '"]')
    const send = () => click('[data-test=confirm]')
    if (legends && w.Skills?.length) {
      await click('[data-skill="1"]')
      skills++
    } else if (expanded && ['争印', '改令'].includes(v.Phase)) {
      await slot(w.Allowed[0])
      await send()
      if (v.Phase === '争印' && !sealedReload) {
        await until(() => actor.data.View.Prompt === null, 'private lock')
        await until(
          () => seats.some((s) => s.data.View.Prompt?.Window === w.Window),
          'other bidder',
        )
        const frames = actor.frames
        await page.reload()
        await until(
          () =>
            actor.frames > frames && actor.data.Players.every((x) => x.Online),
          'reload locked seat',
        )
        assert(!actor.data.View.Prompt)
        assert.equal(actor.data.View.Hand?.length || 0, v.Hand.length - 1)
        assert(seats.some((s) => s.data.View.Prompt?.Window === w.Window))
        sealedReload = true
      }
    } else if (
      expanded &&
      ['援防', '援攻'].includes(v.Phase) &&
      w.Allowed?.length
    ) {
      await slot(w.Allowed[0])
      await send()
    } else if (
      expanded &&
      ['援防', '防御'].includes(v.Phase) &&
      w.Buttons?.length
    ) {
      await click('[data-option="1"]')
    } else if (expanded && v.Phase === '分粮') {
      await click('[data-option="1"]')
    } else if (expanded && v.Phase === '出牌' && w.Allowed?.length) {
      const idx =
        w.Allowed.find((k) =>
          ['开仓', '夺印', '夹击', '连烽'].includes(v.Hand[k - 1]),
        ) ||
        w.Allowed.find((k) =>
          ['进袭', '烽矢', '鸣镝'].includes(v.Hand[k - 1]),
        ) ||
        w.Allowed.find((k) => v.Hand[k - 1] !== '军医')
      if (idx) {
        used.add(v.Hand[idx - 1])
        await slot(idx)
        const options = w.Options?.[idx]
        if (options?.length) {
          const target = options.toSorted(
            (a, b) => v.Seats[a - 1].HP - v.Seats[b - 1].HP || a - b,
          )[0]
          await click('[data-target="' + target + '"]')
        }
        await send()
      } else await click('[data-test=pass]')
    } else if (v.Phase === '弃牌') {
      for (const k of w.Allowed.slice(0, w.Required)) await slot(k)
      await send()
      discarded = true
    } else if (v.Phase === '防御' && !guarded && w.Allowed?.length) {
      await slot(w.Allowed[0])
      await send()
      guarded = true
    } else if (v.Phase === '求救' && !rescued && w.Allowed?.length) {
      await slot(w.Allowed[0])
      await send()
      rescued = true
    } else if (v.Phase === '出牌' && w.Targets?.length) {
      await slot(w.Allowed.find((k) => v.Hand[k - 1] === '进袭'))
      const target = w.Targets.toSorted(
        (a, b) => v.Seats[a - 1].HP - v.Seats[b - 1].HP || a - b,
      )[0]
      await click('[data-target="' + target + '"]')
      await send()
    } else await click('[data-test=pass]')
    await until(
      () => actor.data.View.Prompt?.Window !== w.Window,
      'ack ' + w.Window,
    )
    if (v.Phase !== '争印')
      await until(
        () =>
          seats.every(
            (s) =>
              s.data.View.Result || s.data.View.Prompt?.Window !== w.Window,
          ),
        'sync',
      )
    assert.deepEqual(errors, [])
  }
  await until(() => seats.every((s) => s.data.View.Result), 'settlement')
  const result = seats[0].data.View.Result
  for (const s of seats) {
    assert.equal(s.data.View.Result, result)
    assert.deepEqual(s.data.View.Seats, seats[0].data.View.Seats)
    assert(s.data.View.Seats.every((x) => x.Role))
  }
  assert(restarted && (expanded || discarded))
  console.log({ sealedReload, phases: [...observed], played: [...used] })
  await shot(host, 'result')
  await host.reload()
  await btn(host, 'return').waitFor()
  await Promise.all(seats.map((s) => btn(s.page, 'return').click()))
  await until(
    async () =>
      (
        await Promise.all(seats.map((s) => btn(s.page, 'enter').isVisible()))
      ).every(Boolean),
    'return',
  )
  assert.deepEqual(errors, [])
  console.log({
    skills,
    steps,
    result,
    guarded,
    rescued,
    discarded,
    restarted,
    frames: seats.map((s) => s.frames),
  })
} catch (err) {
  console.error(
    err,
    errors.slice(-3),
    seats.map((s) => [
      s.data?.Seat,
      s.data?.View?.Phase,
      s.data?.View?.Prompt?.Window,
    ]),
  )
  for (const s of seats) {
    if (!s.page.isClosed())
      await shot(s.page, 'fail-' + seats.indexOf(s)).catch(() => {})
  }
  process.exitCode = 1
} finally {
  await browser?.close()
  await stop()
}
