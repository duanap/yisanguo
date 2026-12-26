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
const attack = computed(
  () =>
    v.value?.Phase === '出牌' &&
    v.value.Hand?.[selected.value[0] - 1] === '进袭',
)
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
      ? '进袭 · ' + s.value!.Players[target.value - 1].Name
      : '选择一名相邻目标'
  return (
    {
      出牌: '轮到你出牌',
      弃牌: '请弃 ' + p.value.Required + ' 张牌',
      防御: '受到进袭 · 可用守势',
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
      <div v-if="s" class="roomno">房间 {{ s.Code }}　·　T40</div>
      <span v-else class="pill">五人身份局　/　演练</span>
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
        <button
          type="button"
          class="wide outline"
          @click="switchMode"
        >
          {{ joining ? '返回创建' : '输入房间号加入' }}
        </button>
        <div class="fine">五人满席开局　·　40 张训练牌</div>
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
    <section v-else-if="v.Phase === '选头像'" class="paper overlay">
      <div class="eyebrow">身份已分配 · {{ secs }} 秒</div>
      <h2>你的身份 · {{ me.Role }}</h2>
      <b>{{ goals[me.Role] }}</b>
      <p>主公在 {{ v.Current }} 号席　｜　演练头像无技能</p>
      <div class="pick" v-if="p">
        <button
          v-for="(name, i) in p.Choices"
          :key="name"
          data-test="choice"
          :disabled="client.pending"
          @click="client.act({ Choice: i + 1 })"
        >
          {{ name }}
        </button>
      </div>
      <p>
        {{
          p ? '选择头像，超时默认第一项' : '已选 ' + me.Avatar + '，等待其他人'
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
        ><span>{{ x.Role }}</span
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
    <section v-else class="table">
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
        :disabled="!attack || !p?.Targets?.includes(i + 1)"
        @click="target = i + 1"
      >
        <span class="portrait">{{ v.Seats[i].Avatar }}</span>
        <div>
          <b>{{ i + 1 }} · {{ s.Players[i].Name }}</b>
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
        </div>
      </button>
      <div class="center">
        <small
          >第 {{ v.Turn }} 回合　/　牌堆 {{ v.Deck }}　弃牌
          {{ v.Discard }}</small
        >
        <h2>{{ title }}</h2>
        <span v-if="p">{{ help }} · {{ secs }} 秒</span
        ><span v-else
          >{{ v.Current }} 号回合 · {{ v.Phase }} · {{ secs }} 秒</span
        >
        <div class="recent" v-if="s.Events?.length">
          {{ s.Events.at(-1)?.Seat || '系统' }} · {{ s.Events.at(-1)?.What }}
          {{ s.Events.at(-1)?.Detail }}
        </div>
      </div>
      <div class="controls" v-if="p">
        <button
          v-if="v.Phase !== '弃牌'"
          class="ghost"
          data-test="pass"
          :disabled="client.pending"
          @click="client.act()"
        >
          {{ v.Phase === '出牌' ? '结束出牌' : '放弃' }}
        </button>
        <button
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
          <div class="portrait">{{ me.Avatar }}</div>
          <div>
            <b>{{ s.Seat }} · {{ s.Name }}</b
            ><small
              >{{ me.Role }} ·
              {{ me.Dead ? '阵亡' : '♥ ' + me.HP + '/' + me.Max }}</small
            >
          </div>
        </div>
        <div class="hand">
          <button
            v-for="(card, i) in v.Hand"
            :key="i"
            :data-slot="i + 1"
            :class="['card', { raised: selected.includes(i + 1) }]"
            :disabled="!p?.Allowed?.includes(i + 1) || client.pending"
            @click="select(i + 1)"
          >
            <component :is="icons[card]" /><strong>{{ card }}</strong
            ><small>{{ hints[card] }}</small>
          </button>
          <span v-if="!v.Hand?.length">暂无手牌</span>
        </div>
      </footer>
    </section>
    <aside v-if="log && s && v" class="paper">
      <button class="text" @click="log = false"><X />关闭</button>
      <h3>{{ me.Role }} · 对局目标</h3>
      <p>{{ goals[me.Role] }}</p>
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
  </main>
</template>
