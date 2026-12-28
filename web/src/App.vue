<script setup lang="ts">
import {
  computed,
  ref,
  watch,
  onMounted,
  onUnmounted,
  type Component,
} from 'vue'
import {
  Copy,
  Users,
  LogOut,
  ScrollText,
  Swords,
  ShieldPlus,
  HeartPulse,
  PackageOpen,
  RefreshCw,
  Plus,
  ArrowRight,
  Check,
  Crown,
  X,
} from 'lucide-vue-next'
import { useRoom } from './room'
import Landscape from './Landscape.vue'
const client = useRoom()
const pack = ref('')
type Hero = {
  ID: string
  Name: string
  Role: string
  Skill: string
  Text: string
}
const handbook = ref<Hero[]>([])
const lookup = (name: string) => handbook.value.find((h) => h.Name === name)
const book = ref(false),
  search = ref('')
const filtered = computed(() =>
  handbook.value.filter((h) =>
    [h.Name, h.Role, h.Skill, h.Text].join(' ').includes(search.value.trim()),
  ),
)
const legend = computed(() => s.value?.Mode === 'H160')
onMounted(async () => {
  try {
    const data = await fetch('/api/heroes')
    handbook.value = await data.json()
  } catch {
    client.notify('图鉴加载失败，请刷新')
  }
})
watch(
  () => s.value?.View?.Prompt?.Window,
  () => {
    book.value = false
  },
)

const rank = (n: number) =>
  (({ 1: 'A', 11: 'J', 12: 'Q', 13: 'K' }) as Record<number, string>)[n] || n
function field(i: number) {
  const camp = v.value?.Seats[i]?.Camp
  if (!camp) return ''
  return [
    '令' + camp.Orders,
    camp.Linked ? '连营' : '',
    ...(camp.Gear || []).map((x) => x.Name),
    ...(camp.Delayed || []).map((x) => '待' + x.Name),
  ]
    .filter(Boolean)
    .join(' · ')
}
const hash = new URLSearchParams(location.hash.slice(1))
const code = ref(hash.get('room') || ''),
  invite = ref(hash.get('invite') || ''),
  pass = ref(''),
  nickname = ref('')
const joining = ref(!!code.value)
const s = computed(() => client.room),
  v = computed(() => s.value?.View),
  p = computed(() => v.value?.Prompt)
const clock = ref(performance.now()),
  log = ref(false)
const tick = setInterval(() => (clock.value = performance.now()), 200)
onUnmounted(() => clearInterval(tick))
const left = (n: number) =>
  Math.max(
    0,
    Math.ceil((n - Math.max(0, clock.value - client.received)) / 1000),
  )
const secs = computed(() => left(s.value?.Remaining || 0))
const mine = computed(() => s.value!.Seat - 1)
const me = computed(() => v.value!.Seats[mine.value])
const ready = computed(() => s.value?.Players[mine.value]?.Ready)
const seats = computed(() => [1, 2, 3, 4].map((n) => (mine.value + n) % 5))
const selected = ref<number[]>([]),
  target = ref(0)
const icons: Record<string, Component> = {
  进袭: Swords,
  守势: ShieldPlus,
  军医: HeartPulse,
  整备: PackageOpen,
}
const goals: Record<string, string> = {
  主公: '消灭反贼与内奸，活到最后',
  忠臣: '保护主公，消灭反贼与内奸',
  反贼: '击败主公，避免内奸独存',
  内奸: '清除其他角色，最后击败主公',
}
const hints: Record<string, string> = {
  进袭: '相邻 · 伤害 1',
  守势: '抵消进袭',
  军医: '回复 1',
  整备: '摸 2 张',
}
const targets = computed(() => {
  const slot = selected.value[0]
  if (!slot) return []
  if (s.value?.Mode) return p.value?.Options?.[slot] || []
  return v.value?.Phase === '出牌' && v.value.Hand?.[slot - 1] === '进袭'
    ? p.value?.Targets || []
    : []
})
const attack = computed(() => targets.value.length > 0)
const info = computed(() => v.value?.Faces?.[selected.value[0] - 1]?.Hint)
const canConfirm = computed(
  () =>
    selected.value.length === (p.value?.Required || 1) &&
    (!attack.value || target.value > 0),
)
const title = computed(() => {
  if (!v.value) return ''
  if (!p.value)
    return me.value.Dead
      ? '已阵亡 · 观战中'
      : v.value.Phase === '出牌'
        ? s.value!.Players[v.value.Current - 1].Name + ' 正在出牌'
        : '等待' + v.value.Phase
  if (attack.value)
    return target.value
      ? '目标 · ' + s.value!.Players[target.value - 1].Name
      : '选择高亮目标'
  return (
    {
      出牌: '轮到你出牌',
      争印: '暗扣一张手牌',
      改令: '可耗 1 令以手牌改判',
      援防: '为 ' + v.value.Victim + ' 号援防',
      援攻: '援攻 ' + v.value.Victim + ' 号',
      分粮: '选一张公共牌或用拒征',
      弃牌: '请弃 ' + p.value.Required + ' 张牌',
      防御: '受到进攻 · 选择响应',
      求救:
        '救援 ' + s.value!.Players[v.value.Victim - 1]?.Name + ' · 可用军医',
    } as Record<string, string>
  )[v.value.Phase]
})
const help = computed(
  () =>
    (
      ({
        出牌: '超时结束出牌',
        争印: '超时扣最早手牌',
        改令: '超时保留原判',
        分粮: '超时取第一张',
        援防: '超时放弃',
        援攻: '超时放弃',
        防御: '超时放弃防御',
        求救: '超时转下一席',
        弃牌: '超时弃最早获得的牌',
      }) as Record<string, string>
    )[v.value?.Phase || ''],
)
watch(
  () => [p.value?.Window, s.value?.Match].join('-'),
  () => {
    selected.value = []
    target.value = 0
    log.value = false
  },
)
function select(slot: number) {
  if (selected.value.includes(slot))
    selected.value = selected.value.filter((i) => i !== slot)
  else if (v.value?.Phase !== '弃牌') selected.value = [slot]
  else if (selected.value.length < p.value!.Required) selected.value.push(slot)
  target.value = 0
}
function confirm() {
  if (canConfirm.value)
    client.act({ Slots: selected.value, Target: target.value })
}
async function enter(mode: 'join' | 'create') {
  if (!client.name) {
    if (!nickname.value.trim()) {
      client.notify('请先输入昵称')
      return
    }
    await client.open('guest', { Name: nickname.value })
    if (!client.name || client.room) return
  }
  await client.open(mode, {
    Mode: pack.value,
    Code: code.value,
    Pass: pass.value,
    Invite: invite.value,
  })
  if (client.room || !client.error) {
    invite.value = ''
    pass.value = ''
    joining.value = false
    code.value = ''
  }
}
const url = computed(
  () =>
    location.origin + '/#room=' + s.value?.Code + '&invite=' + s.value?.Invite,
)
const manualLink = ref(false)
watch(
  () => s.value?.Match,
  () => {
    log.value = false
    manualLink.value = false
    client.error = ''
  },
)
async function copy() {
  try {
    await navigator.clipboard.writeText(url.value)
    client.notify('邀请链接已复制')
  } catch {
    manualLink.value = true
  }
}
function openBook() {
  search.value = ''
  book.value = true
}
function reload() {
  location.reload()
}
function switchMode() {
  joining.value = !joining.value
  invite.value = code.value = pass.value = ''
  history.replaceState(null, '', '/')
}
onMounted(() => client.open())
</script>

<template>
  <main
    :class="{ playing: !!v }"
    :data-phase="v?.Phase || (s ? '等待' : '首页')"
    :data-seat="s?.Seat"
  >
    <Landscape v-if="!v" />
    <header>
      <div class="logo"><b>弈</b> 弈三国 <small>YI SAN GUO</small></div>
      <div v-if="s" class="roomno">
        房间 {{ s.Code }}　·　{{
          legend ? '烽营 · 列传' : s.Mode ? '烽营 160' : 'T40'
        }}
      </div>
      <span v-else class="pill">五人身份局　/　演练</span>
      <button
        v-if="!s || legend"
        class="guideBtn"
        data-test="guide"
        @click="openBook"
      >
        武将图鉴
      </button>
      <button v-if="v" class="ghost" @click="log = !log">
        <ScrollText />战报
      </button>
    </header>
    <section v-if="!s" class="home">
      <div class="hero">
        <div class="overline">五人同席　·　暗藏身份</div>
        <h1>弈三国</h1>
        <p>一方牌桌，三国风云。</p>
      </div>
      <form class="paper" @submit.prevent="enter(joining ? 'join' : 'create')">
        <div class="eyebrow"><Users /> 好友对局</div>
        <h2>{{ joining ? '加入房间' : '邀友入席' }}</h2>
        <p v-if="client.name" class="welcome">{{ client.name }}，欢迎入席</p>
        <label v-else
          >你的昵称<input
            v-model="nickname"
            maxlength="12"
            placeholder="输入昵称"
            autocomplete="nickname"
            required
        /></label>
        <div v-if="!joining" class="packs">
          <button type="button" :class="{ picked: !pack }" @click="pack = ''">
            演练
          </button>
          <button
            type="button"
            data-test="beacon"
            :class="{ picked: pack === 'Y160' }"
            @click="pack = 'Y160'"
          >
            烽营
          </button>
          <button
            type="button"
            data-test="legends"
            :class="{ picked: pack === 'H160' }"
            @click="pack = 'H160'"
          >
            列传
          </button>
        </div>
        <div v-if="joining">
          <p v-if="invite">已收到房间 {{ code }} 的邀请</p>
          <template v-else
            ><label
              >房间号<input
                v-model="code"
                inputmode="numeric"
                pattern="[0-9]{6}"
                placeholder="六位房间号"
                required /></label
            ><label
              >入场口令<input
                v-model="pass"
                inputmode="numeric"
                pattern="[0-9]{6}"
                placeholder="六位口令"
                required /></label
          ></template>
        </div>
        <button
          class="primary wide"
          :disabled="!!client.status"
          data-test="enter"
        >
          <component :is="joining ? ArrowRight : Plus" />{{
            joining ? '确认加入' : '创建好友房'
          }}
        </button>
        <button type="button" class="wide outline" @click="switchMode">
          {{ joining ? '返回创建' : '输入房间号加入' }}
        </button>
        <div class="fine">
          五人满席开局　·　{{
            joining
              ? '跟随房主牌组'
              : pack === 'H160'
                ? '十将随机分组 · 每人二选一'
                : pack
                  ? '43 种牌 · 连营与军令'
                  : '40 张训练牌'
          }}
        </div>
      </form>
    </section>
    <section v-else-if="!v" class="paper lobby">
      <div class="row">
        <div class="eyebrow">
          <Users /> 等待入席 · {{ s.Players.filter((x) => x.Name).length }} / 5
        </div>
        <button data-test="leave" class="text" @click="client.send('leave')">
          <LogOut />离开房间
        </button>
      </div>
      <h2>房间 {{ s.Code }}</h2>
      <div
        class="invite"
        v-if="s.Host === s.Seat && s.Players.some((x) => !x.Name)"
      >
        <template v-if="s.Invite && left(s.InviteMS)">
          <span
            >口令 <strong data-test="pass">{{ s.Pass }}</strong> ·
            {{ left(s.InviteMS) }} 秒</span
          >
          <button class="outline" data-test="copy" @click="copy">
            <Copy />复制邀请
          </button>
        </template>
        <button class="text" data-test="rotate" @click="client.send('invite')">
          <RefreshCw />重发邀请
        </button>
        <input
          v-if="manualLink && s.Invite"
          readonly
          :value="url"
          @focus="($event.target as HTMLInputElement).select()"
        />
      </div>
      <div class="chairs">
        <article
          v-for="(player, i) in s.Players"
          :key="i"
          :class="{ empty: !player.Name }"
        >
          <div class="medal">
            {{ player.Name ? Array.from(player.Name)[0] : '＋' }}
          </div>
          <strong>{{ player.Name || '虚位以待' }}</strong>
          <small
            >{{ i + 1 }} 号{{ s.Host === i + 1 ? ' · 房主' : ''
            }}{{ i === mine ? ' · 我' : '' }}</small
          >
          <span :class="{ ok: player.Ready }">{{
            !player.Name
              ? '待入座'
              : !player.Online
                ? '离线保座'
                : player.Ready
                  ? '已准备'
                  : '未准备'
          }}</span>
        </article>
      </div>
      <p>主公 1 · 忠臣 1 · 反贼 2 · 内奸 1　｜　出牌 45 秒</p>
      <button
        class="primary"
        data-test="ready"
        @click="client.send('ready', { Ready: !ready })"
      >
        <Check />{{ ready ? '取消准备' : '准备开局' }}
      </button>
      <div class="fine">
        全员在线并准备后自动开始 · 等待室剩余 {{ left(s.LobbyMS) }} 秒
      </div>
    </section>
    <section
      v-else-if="v.Phase === '选头像'"
      class="paper overlay"
      :class="{ draft: legend }"
    >
      <div class="eyebrow">身份已分配 · {{ secs }} 秒</div>
      <h2>你的身份 · {{ me.Role }}</h2>
      <b>{{ goals[me.Role] }}</b>
      <p>
        主公在 {{ v.Current }} 号席 ·
        {{ legend ? '选定后不可更改' : '演练头像无技能' }}
      </p>
      <div class="pick" v-if="p">
        <button
          v-for="(name, i) in p.Choices"
          :key="name"
          data-test="choice"
          :disabled="client.pending"
          @click="client.act({ Choice: i + 1 })"
        >
          <template v-if="legend"
            ><b>{{ name }}</b
            ><em>{{ lookup(name)?.Skill }} · {{ lookup(name)?.Role }}</em
            ><small>{{ lookup(name)?.Text }}</small></template
          ><template v-else>{{ name }}</template>
        </button>
      </div>
      <p>
        {{
          p
            ? legend
              ? '点击武将锁定，超时默认第一位'
              : '选择头像，超时默认第一项'
            : '已选 ' + me.Avatar + '，等待其他人'
        }}
      </p>
    </section>
    <section v-else-if="v.Result" class="paper overlay result">
      <div class="eyebrow">战局已定 · {{ v.Turn }} 回合</div>
      <h2>{{ v.Result }}</h2>
      <p>{{ v.Reason.split(' / ')[1] }}</p>
      <div v-for="(x, i) in v.Seats" :key="i" class="standing">
        <b
          >{{ i + 1 }}　{{ s.Players[i].Name
          }}{{ i === mine ? '（我）' : '' }}</b
        ><span>{{ legend ? x.Avatar + ' · ' : '' }}{{ x.Role }}</span
        ><span>{{ x.Dead ? '阵亡' : '存活' }}</span>
      </div>
      <button
        class="primary wide"
        data-test="return"
        @click="client.send('leave')"
      >
        返回大厅
      </button>
    </section>
    <section v-else class="table" :class="{ beacon: !!s.Mode }">
      <div class="felt"></div>
      <button
        v-for="(i, j) in seats"
        :key="i"
        :data-target="i + 1"
        class="other"
        :class="[
          'pos' + j,
          {
            active: v.Current === i + 1,
            dead: v.Seats[i].Dead,
            chosen: target === i + 1,
          },
        ]"
        :disabled="!attack || !targets.includes(i + 1)"
        @click="target = i + 1"
      >
        <span class="portrait">{{ v.Seats[i].Avatar[0] }}</span>
        <div>
          <b
            >{{ i + 1 }} · {{ legend ? v.Seats[i].Avatar + ' · ' : ''
            }}{{ s.Players[i].Name }}</b
          >
          <small
            ><Crown v-if="v.Seats[i].Role === '主公'" />{{
              v.Seats[i].Role || '身份未明'
            }}　{{ !s.Players[i].Online ? '离线' : '' }}</small
          >
          <small>{{
            v.Seats[i].Dead
              ? '阵亡'
              : '♥ ' + v.Seats[i].HP + '　手牌 ' + v.Seats[i].Count
          }}</small>
          <small v-if="v.Seats[i].Camp" class="camp" :title="field(i)">{{
            field(i)
          }}</small>
        </div>
      </button>
      <div class="center">
        <small
          >第 {{ v.Turn }} 回合　/　牌堆 {{ v.Deck }}　弃牌
          {{ v.Discard }}</small
        >
        <h2>{{ title }}</h2>
        <div v-if="p?.Peek" class="peek">
          仅你可见 · 牌顶
          {{ p.Peek.map((x) => x.Name + x.Suit + rank(x.Rank)).join(' / ') }}
        </div>
        <div v-if="v.Pool?.length && !p" class="hint">
          {{ v.Pool.map((f) => f.Name + f.Suit + rank(f.Rank)).join(' · ') }}
        </div>
        <div class="hint" v-else-if="info || v.Focus">
          {{ v.Phase === '改令' ? v.Focus : info || v.Focus }}
        </div>
        <span v-if="p">{{ help }} · {{ secs }} 秒</span
        ><span v-else
          >{{ v.Current }} 号回合 · {{ v.Phase }} · {{ secs }} 秒</span
        >
        <div class="recent" v-if="s.Events?.length">
          {{ s.Events.at(-1)?.Seat || '系统' }} · {{ s.Events.at(-1)?.What }}
          {{ s.Events.at(-1)?.Detail }}
        </div>
      </div>
      <div
        class="controls"
        v-if="p"
        :class="{ choices: p.Buttons?.length || p.Skills?.length }"
      >
        <button
          v-for="(skill, index) in p.Skills"
          :key="'skill' + index"
          :data-skill="index + 1"
          :disabled="client.pending"
          class="skill"
          @click="client.act({ Skill: index + 1 })"
        >
          {{ skill.Target ? lookup(me.Avatar)?.Skill + ' → ' : ''
          }}{{ skill.Label }}
        </button>
        <button
          v-for="(choice, i) in p.Buttons"
          :key="i"
          class="ghost"
          :data-option="i + 1"
          :disabled="client.pending"
          @click="client.act({ Choice: i + 1 })"
        >
          {{ choice }}
        </button>
        <button
          v-if="!['弃牌', '争印', '分粮'].includes(v.Phase)"
          class="ghost"
          data-test="pass"
          :disabled="client.pending"
          @click="client.act()"
        >
          {{ v.Phase === '出牌' ? '结束出牌' : '放弃' }}
        </button>
        <button
          v-if="v.Phase !== '分粮' || p.Allowed?.length"
          data-test="confirm"
          :disabled="!canConfirm || client.pending"
          class="primary"
          @click="confirm"
        >
          {{
            client.pending
              ? '提交中'
              : v.Phase === '弃牌'
                ? '确认弃牌'
                : '确认使用'
          }}
        </button>
      </div>
      <footer>
        <div class="self">
          <div class="portrait">{{ me.Avatar[0] }}</div>
          <div>
            <b
              >{{ s.Seat }} · {{ legend ? me.Avatar + ' · ' : ''
              }}{{ s.Name }}</b
            ><small
              >{{ me.Role }} ·
              {{ me.Dead ? '阵亡' : '♥ ' + me.HP + '/' + me.Max }}</small
            >
            <small v-if="me.Camp" class="camp">{{ field(mine) }}</small>
          </div>
        </div>
        <div class="hand">
          <button
            v-for="(card, i) in v.Hand"
            :key="i"
            :data-slot="i + 1"
            :title="v.Faces?.[i]?.Hint"
            :class="['card', { raised: selected.includes(i + 1) }]"
            :disabled="!p?.Allowed?.includes(i + 1) || client.pending"
            @click="select(i + 1)"
          >
            <span
              v-if="v.Faces"
              class="suit"
              :class="{ red: ['♥', '♦'].includes(v.Faces[i].Suit) }"
              >{{ v.Faces[i].Suit }}{{ rank(v.Faces[i].Rank) }}</span
            >
            <component v-else :is="icons[card]" /><strong>{{ card }}</strong
            ><small>{{ v.Faces?.[i]?.Group || hints[card] }}</small>
          </button>
          <span v-if="!v.Hand?.length">暂无手牌</span>
        </div>
      </footer>
    </section>
    <aside v-if="log && s && v" class="paper">
      <button class="text" @click="log = false"><X />关闭</button>
      <h3>{{ me.Role }} · 对局目标</h3>
      <p>{{ goals[me.Role] }}</p>
      <p v-if="legend">
        {{ lookup(me.Avatar)?.Skill }} · {{ lookup(me.Avatar)?.Text }}
      </p>
      <template v-if="me.Camp"
        ><h3>营地</h3>
        <p>
          军令上限 3。营令判定时可耗 1
          令用手牌替判，每席一次。满令直接受伤时可自动耗尽军令夺走对方兵器。火雷伤害可在连营者间传导。
        </p>
        <p v-for="(x, i) in v.Seats" :key="i">
          {{ i + 1 }} 号 · {{ field(i) }}
        </p>
        <h3>本人手牌</h3>
        <p v-for="(f, i) in v.Faces" :key="i">
          {{ f.Suit }}{{ rank(f.Rank) }} {{ f.Name }} · {{ f.Hint }}
        </p></template
      >
      <h3>最近战报</h3>
      <p v-for="item in s.Events" :key="item.Seq">
        {{ item.Seat || '系统' }} {{ item.What }}
        {{ item.Target ? '→ ' + item.Target : '' }} {{ item.Detail }}
      </p>
    </aside>
    <div v-if="client.status" class="mask">
      {{ client.status
      }}<button
        class="ghost"
        v-if="client.status.includes('页面')"
        @click="reload"
      >
        重新接管
      </button>
    </div>
    <div v-if="client.error" class="toast" role="alert">{{ client.error }}</div>
    <div
      class="guideShade"
      v-if="book"
      @click.self="book = false"
      @keydown.esc="book = false"
    >
      <section class="paper guide" role="dialog" aria-label="武将图鉴">
        <div class="row">
          <h2>武将图鉴</h2>
          <button class="text" @click="book = false" data-test="close-guide">
            <X />关闭
          </button>
        </div>
        <p>
          烽营 · 列传 01　｜　五席私选，主公 5 体力，其余 4
          体力。查阅不暂停计时。
        </p>
        <input v-model="search" placeholder="搜索武将、技能或职责" />
        <div class="entries">
          <article v-for="h in filtered" :key="h.ID" data-test="entry">
            <b>{{ h.Name }} · {{ h.Skill }}</b
            ><small>{{ h.Role }} / {{ h.ID }}</small>
            <p>{{ h.Text }}</p>
          </article>
        </div>
        <p v-if="!filtered.length">没有匹配的武将</p>
      </section>
    </div>
  </main>
</template>
