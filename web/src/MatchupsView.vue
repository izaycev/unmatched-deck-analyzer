<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { getJSON } from './api'

const props = defineProps({
  refreshKey: { type: Number, default: 0 },
  hero: { type: String, default: '' },
  minGames: { type: Number, default: 10 },
  mode: { type: String, default: 'list' },
})
const emit = defineEmits(['update:hero', 'update:minGames', 'update:mode', 'open-deck'])

const minOptions = [
  { title: 'Все партии', value: 0 },
  { title: 'От 5 партий', value: 5 },
  { title: 'От 10 партий', value: 10 },
  { title: 'От 30 партий', value: 30 },
  { title: 'От 50 партий', value: 50 },
]
const sortOptions = [
  { title: 'По винрейту', value: 'winrate' },
  { title: 'По числу партий', value: 'games' },
  { title: 'По имени', value: 'name' },
]

const data = ref(null)
const loading = ref(false)
const error = ref('')
const sortBy = ref('winrate')
const detailEl = ref(null)
let controller

const numberFormat = new Intl.NumberFormat('ru-RU')
const percentFormat = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 1 })
const num = (value) => value == null ? '—' : numberFormat.format(value)
const pct = (value) => value == null ? '—' : percentFormat.format(value * 100) + '%'
const plural = (value, one, few, many) => {
  const mod10 = value % 10
  const mod100 = value % 100
  if (mod10 === 1 && mod100 !== 11) return one
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return few
  return many
}

const heroes = computed(() => data.value?.heroes || [])
const cells = computed(() => data.value?.cells || [])
const statsHeroes = computed(() => heroes.value.filter((hero) => hero.games > 0))
const noStatsCount = computed(() => heroes.value.length - statsHeroes.value.length)
const nameBySlug = computed(() => new Map(heroes.value.map((hero) => [hero.slug, hero.name])))
const cellMap = computed(() => {
  const map = new Map()
  for (const cell of cells.value) map.set(cell.hero + '|' + cell.opponent, cell)
  return map
})

const sortedHeroes = computed(() => {
  const list = [...heroes.value]
  if (sortBy.value === 'games') {
    return list.sort((a, b) => b.games - a.games || a.name.localeCompare(b.name, 'ru'))
  }
  if (sortBy.value === 'name') {
    return list.sort((a, b) => a.name.localeCompare(b.name, 'ru'))
  }
  const rate = (hero) => hero.win_rate ?? -1
  return list.sort((a, b) => rate(b) - rate(a) || b.games - a.games || a.name.localeCompare(b.name, 'ru'))
})
const rankedHeroes = computed(() => statsHeroes.value
  .slice()
  .sort((a, b) => b.win_rate - a.win_rate || b.games - a.games))
const leaders = computed(() => rankedHeroes.value.slice(0, 5))
const trailers = computed(() => [...rankedHeroes.value].reverse().slice(0, 5))

const selected = computed(() => heroes.value.find((hero) => hero.slug === props.hero) || null)
const selectedUnknown = computed(() => Boolean(props.hero) && !selected.value && heroes.value.length > 0)
const selectedMatchups = computed(() => {
  if (!selected.value) return []
  return cells.value
    .filter((cell) => cell.hero === selected.value.slug)
    .map((cell) => ({ ...cell, name: nameBySlug.value.get(cell.opponent) || cell.opponent }))
})
const bestMatchups = computed(() => [...selectedMatchups.value]
  .sort((a, b) => b.win_rate - a.win_rate || b.games - a.games)
  .slice(0, 5))
const worstMatchups = computed(() => [...selectedMatchups.value]
  .sort((a, b) => a.win_rate - b.win_rate || b.games - a.games)
  .slice(0, 5))
const allMatchups = computed(() => [...selectedMatchups.value]
  .sort((a, b) => b.win_rate - a.win_rate || b.games - a.games))

const matrixHeroes = computed(() => statsHeroes.value
  .slice()
  .sort((a, b) => a.name.localeCompare(b.name, 'ru')))
const matrixRows = computed(() => matrixHeroes.value.map((row) => ({
  ...row,
  cells: matrixHeroes.value.map((column) => row.slug === column.slug ? null : cellMap.value.get(row.slug + '|' + column.slug) || null),
})))

async function load() {
  controller?.abort()
  const request = new AbortController()
  controller = request
  loading.value = true
  error.value = ''
  try {
    const query = new URLSearchParams({ min_games: props.minGames })
    const payload = await getJSON('/matchups?' + query, request.signal)
    if (!request.signal.aborted) data.value = payload
  } catch (err) {
    if (!request.signal.aborted) error.value = err.message
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}

onMounted(load)
onUnmounted(() => controller?.abort())
watch(() => [props.refreshKey, props.minGames], load)

function selectHero(slug) {
  emit('update:hero', slug || '')
  if (window.matchMedia('(max-width: 980px)').matches) {
    requestAnimationFrame(() => {
      const el = detailEl.value?.$el || detailEl.value
      el?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    })
  }
}

function setMode(mode) {
  emit('update:mode', mode)
}

function tune(value) {
  if (value == null) return 'none'
  return value >= 0.55 ? 'good' : value >= 0.45 ? 'even' : 'bad'
}

function barWidth(value) {
  return Math.max(0, Math.min(100, Number(value) * 100 || 0))
}

function cellStyle(cell) {
  if (!cell) return {}
  const base = cell.win_rate >= 0.5 ? '94, 163, 111' : '190, 92, 92'
  const alpha = Math.min(0.85, 0.16 + Math.log10(cell.games + 1) / 3)
  return { backgroundColor: `rgba(${base}, ${alpha})` }
}

function cellTitle(row, column, cell) {
  if (row.slug === column.slug) return row.name + ': зеркальный матчап не учитывается'
  if (!cell) return column.name + ': нет партий с выбранным порогом'
  return `${row.name} против ${column.name}: ${num(cell.games)} партий, ${num(cell.wins)} побед (${pct(cell.win_rate)})`
}
</script>

<template>
  <section class="shell heroes">
    <div class="catalog-heading">
      <div>
        <h1>Герои</h1>
        <p class="heroes-subtitle">
          Матчапы официальных героев по партиям unmatched.cards.
          <span v-if="data" class="muted">
            {{ heroes.length }} {{ plural(heroes.length, 'герой', 'героя', 'героев') }},
            {{ statsHeroes.length }} с партиями · {{ num(cells.length) }} матчапов
          </span>
        </p>
      </div>
      <v-btn variant="text" :loading="loading" @click="load">Обновить</v-btn>
    </div>

    <div class="heroes-controls">
      <div class="segmented" role="group" aria-label="Вид">
        <button type="button" :class="{ active: mode === 'list' }" :aria-pressed="mode === 'list'" @click="setMode('list')">
          Список
        </button>
        <button type="button" :class="{ active: mode === 'matrix' }" :aria-pressed="mode === 'matrix'" @click="setMode('matrix')">
          Матрица
        </button>
      </div>
      <v-select
        v-if="mode === 'list'" v-model="sortBy" :items="sortOptions"
        label="Сортировка" variant="outlined" density="compact" hide-details
      />
      <v-select
        :model-value="minGames" :items="minOptions" label="Минимум партий"
        variant="outlined" density="compact" hide-details
        @update:model-value="$emit('update:minGames', Number($event))"
      />
      <span class="muted heroes-hint">Порог убирает матчапы с малым числом партий.</span>
    </div>

    <v-alert v-if="error" class="state" type="error" variant="tonal">
      {{ error }}
      <v-btn class="ms-2" variant="text" @click="load">Повторить</v-btn>
    </v-alert>
    <p v-else-if="!data && loading" class="state" role="status">Загрузка матчапов…</p>
    <p v-else-if="data && !heroes.length" class="state" role="status">
      Нет статистики партий. Её можно загрузить командой official.
    </p>

    <template v-else-if="data">
      <div v-if="mode === 'list'" class="heroes-layout">
        <v-card class="panel hero-board" variant="flat">
          <header class="panel-head">
            <h2>Рейтинг героев</h2>
            <span class="muted">{{ heroes.length }} {{ plural(heroes.length, 'герой', 'героя', 'героев') }}</span>
          </header>
          <v-table density="compact" class="heroes-table" aria-label="Официальные герои по винрейту">
            <thead>
              <tr>
                <th scope="col" class="numeric">#</th>
                <th scope="col">Герой</th>
                <th scope="col" class="win-col">Винрейт</th>
                <th scope="col" class="numeric">Партий</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="(item, index) in sortedHeroes" :key="item.slug" :class="{ active: item.slug === hero, 'no-stats': !item.games }">
                <td class="numeric">{{ item.games ? index + 1 : '—' }}</td>
                <td>
                  <button class="hero-link" type="button" @click="selectHero(item.slug)">{{ item.name }}</button>
                </td>
                <td>
                  <span v-if="item.games" class="win-cell">
                    <span class="win-bar" :class="tune(item.win_rate)">
                      <span :style="{ width: barWidth(item.win_rate) + '%' }"></span>
                    </span>
                    <strong :class="['win-text', tune(item.win_rate)]">{{ pct(item.win_rate) }}</strong>
                  </span>
                  <span v-else class="muted">нет партий</span>
                </td>
                <td class="numeric">{{ num(item.games) }}</td>
              </tr>
            </tbody>
          </v-table>
        </v-card>

        <v-card v-if="selected" ref="detailEl" class="panel hero-detail" variant="flat">
          <header class="panel-head">
            <div>
              <h2>{{ selected.name }}</h2>
              <span class="muted">
                <template v-if="selected.games">
                  {{ num(selected.games) }} {{ plural(selected.games, 'партия', 'партии', 'партий') }} ·
                  {{ selected.opponents }} {{ plural(selected.opponents, 'соперник', 'соперника', 'соперников') }}
                </template>
                <template v-else>нет записанных партий</template>
              </span>
            </div>
            <v-btn size="small" variant="outlined" color="primary" @click="$emit('open-deck', selected.deck_id)">
              Открыть колоду
            </v-btn>
          </header>

          <div v-if="!selected.games" class="detail-empty">
            <p class="muted">
              У unmatched.cards пока нет записанных партий этого героя, поэтому винрейта и матчапов нет.
              Они появятся после первых учтённых игр.
            </p>
          </div>

          <div v-if="selected.games" class="detail-stats">
            <div class="stat">
              <span class="stat-label">Винрейт</span>
              <strong :class="['stat-value', tune(selected.win_rate)]">{{ pct(selected.win_rate) }}</strong>
            </div>
            <div class="stat">
              <span class="stat-label">Побед / партий</span>
              <strong class="stat-value">{{ num(selected.wins) }} / {{ num(selected.games) }}</strong>
            </div>
            <div class="stat">
              <span class="stat-label">Сильнейший матчап</span>
              <button v-if="bestMatchups.length" class="hero-link" type="button" @click="selectHero(bestMatchups[0].opponent)">
                {{ bestMatchups[0].name }} · {{ pct(bestMatchups[0].win_rate) }}
              </button>
              <span v-else class="muted">—</span>
            </div>
            <div class="stat">
              <span class="stat-label">Худший матчап</span>
              <button v-if="worstMatchups.length" class="hero-link" type="button" @click="selectHero(worstMatchups[0].opponent)">
                {{ worstMatchups[0].name }} · {{ pct(worstMatchups[0].win_rate) }}
              </button>
              <span v-else class="muted">—</span>
            </div>
          </div>

          <div v-if="selected.games" class="matchup-lists">
            <section>
              <h3>Лучшие матчапы</h3>
              <ul>
                <li v-for="cell in bestMatchups" :key="'best-' + cell.opponent">
                  <button class="hero-link" type="button" @click="selectHero(cell.opponent)">{{ cell.name }}</button>
                  <span class="matchup-numbers">
                    <span class="win-text" :class="tune(cell.win_rate)">{{ pct(cell.win_rate) }}</span>
                    <span class="muted">{{ num(cell.games) }}</span>
                  </span>
                </li>
              </ul>
            </section>
            <section>
              <h3>Худшие матчапы</h3>
              <ul>
                <li v-for="cell in worstMatchups" :key="'worst-' + cell.opponent">
                  <button class="hero-link" type="button" @click="selectHero(cell.opponent)">{{ cell.name }}</button>
                  <span class="matchup-numbers">
                    <span class="win-text" :class="tune(cell.win_rate)">{{ pct(cell.win_rate) }}</span>
                    <span class="muted">{{ num(cell.games) }}</span>
                  </span>
                </li>
              </ul>
            </section>
          </div>

          <div v-if="selected.games" class="matchup-all">
            <h3>Все матчапы</h3>
            <v-table density="compact" aria-label="Все матчапы героя">
              <thead>
                <tr>
                  <th scope="col">Соперник</th>
                  <th scope="col" class="numeric">Партий</th>
                  <th scope="col" class="numeric">Побед</th>
                  <th scope="col" class="win-col">Винрейт</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="cell in allMatchups" :key="cell.opponent">
                  <td>
                    <button class="hero-link" type="button" @click="selectHero(cell.opponent)">{{ cell.name }}</button>
                  </td>
                  <td class="numeric">{{ num(cell.games) }}</td>
                  <td class="numeric">{{ num(cell.wins) }}</td>
                  <td>
                    <span class="win-cell">
                      <span class="win-bar" :class="tune(cell.win_rate)">
                        <span :style="{ width: barWidth(cell.win_rate) + '%' }"></span>
                      </span>
                      <strong :class="['win-text', tune(cell.win_rate)]">{{ pct(cell.win_rate) }}</strong>
                    </span>
                  </td>
                </tr>
              </tbody>
            </v-table>
            <p v-if="!allMatchups.length" class="muted state">
              Для этого героя нет матчапов с выбранным порогом партий.
            </p>
          </div>
        </v-card>

        <v-card v-else ref="detailEl" class="panel hero-detail" variant="flat">
          <header class="panel-head">
            <h2>{{ selectedUnknown ? 'Герой не найден' : 'Выберите героя' }}</h2>
          </header>
          <div class="detail-empty">
            <p v-if="selectedUnknown" class="muted">
              Героя с таким кодом нет среди официальных колод с историей партий.
            </p>
            <template v-else>
              <p class="muted">Нажмите на героя в рейтинге, чтобы увидеть его матчапы.</p>
              <div class="overview-lists">
                <section>
                  <h3>Лидеры</h3>
                  <ul>
                    <li v-for="hero in leaders" :key="'leader-' + hero.slug">
                      <button class="hero-link" type="button" @click="selectHero(hero.slug)">{{ hero.name }}</button>
                      <span class="win-text" :class="tune(hero.win_rate)">{{ pct(hero.win_rate) }}</span>
                    </li>
                  </ul>
                </section>
                <section>
                  <h3>Аутсайдеры</h3>
                  <ul>
                    <li v-for="hero in trailers" :key="'trailer-' + hero.slug">
                      <button class="hero-link" type="button" @click="selectHero(hero.slug)">{{ hero.name }}</button>
                      <span class="win-text" :class="tune(hero.win_rate)">{{ pct(hero.win_rate) }}</span>
                    </li>
                  </ul>
                </section>
              </div>
            </template>
          </div>
        </v-card>
      </div>

      <div v-else class="matrix-wrap">
        <table class="matrix-table" aria-label="Матрица матчапов героев">
          <thead>
            <tr>
              <th scope="col" class="matrix-corner">Герой</th>
              <th v-for="hero in matrixHeroes" :key="'col-' + hero.slug" scope="col" class="matrix-head-cell">
                <button class="matrix-head" type="button" @click="selectHero(hero.slug)">{{ hero.name }}</button>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in matrixRows" :key="row.slug" :class="{ active: row.slug === hero }">
              <th scope="row" class="matrix-row-head">
                <button class="matrix-head" type="button" @click="selectHero(row.slug)">{{ row.name }}</button>
              </th>
              <td
                v-for="(cell, columnIndex) in row.cells" :key="matrixHeroes[columnIndex].slug"
                :class="['matrix-cell', { empty: !cell }]"
                :style="cellStyle(cell)"
                :title="cellTitle(row, matrixHeroes[columnIndex], cell)"
              >
                <span v-if="cell">{{ Math.round(cell.win_rate * 100) }}%</span>
                <span v-else class="matrix-self">—</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div v-if="mode === 'matrix'" class="matrix-legend">
        <span><i class="legend-swatch good"></i>выше 55%</span>
        <span><i class="legend-swatch even"></i>45–55%</span>
        <span><i class="legend-swatch bad"></i>ниже 45%</span>
        <span class="muted">Яркость зависит от числа партий. Нажмите на имя героя, чтобы открыть его матчапы.</span>
        <span v-if="noStatsCount" class="muted">{{ noStatsCount }} героев без партий в матрицу не входят.</span>
      </div>
    </template>
  </section>
</template>

<style scoped>
.heroes {
  padding-block: clamp(32px, 6vw, 72px);
}

.heroes-subtitle {
  margin: 8px 0 0;
  color: var(--muted);
}

.heroes-controls {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  margin-bottom: 18px;
}

.heroes-controls .v-select {
  max-width: 210px;
}

.heroes-hint {
  font-size: .8rem;
}

.segmented {
  display: inline-flex;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: 10px;
}

.segmented button {
  appearance: none;
  border: 0;
  background: transparent;
  color: var(--muted);
  cursor: pointer;
  font: inherit;
  padding: 8px 14px;
}

.segmented button.active {
  background: rgba(211, 235, 134, .14);
  color: var(--accent);
}

.panel.v-card {
  border: 1px solid var(--line);
  border-radius: 14px;
  background: #1b201d;
  overflow: hidden;
}

.heroes-layout {
  display: grid;
  grid-template-columns: minmax(0, 1.05fr) minmax(0, 1.35fr);
  gap: 16px;
  align-items: start;
}

.panel-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 14px 16px;
  border-bottom: 1px solid var(--line);
}

.panel-head h2 {
  margin: 0;
  font-size: 1.05rem;
}

.heroes-table tbody tr.active {
  background: rgba(211, 235, 134, .09);
}

.heroes-table td {
  padding-block: 6px;
}

.hero-link {
  appearance: none;
  border: 0;
  background: none;
  color: var(--accent);
  cursor: pointer;
  font: inherit;
  padding: 0;
  text-align: left;
}

.hero-link:hover {
  text-decoration: underline;
}

.win-col {
  min-width: 150px;
}

.win-cell {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.win-bar {
  display: inline-block;
  width: 70px;
  height: 6px;
  overflow: hidden;
  border-radius: 999px;
  background: #2a322a;
}

.win-bar > span {
  display: block;
  height: 100%;
}

.win-bar.good > span,
.legend-swatch.good {
  background: #6fb583;
}

.win-bar.even > span,
.legend-swatch.even {
  background: #c9c37a;
}

.win-bar.bad > span,
.legend-swatch.bad {
  background: #bf7070;
}

.win-text {
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.win-text.good {
  color: #9ed6ac;
}

.win-text.even {
  color: #e0da98;
}

.win-text.bad {
  color: #e09a9a;
}

.win-text.none,
.heroes-table tbody tr.no-stats .hero-link {
  color: var(--muted);
}

.detail-stats {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
  padding: 16px;
}

.stat {
  padding: 10px 12px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: #171c18;
}

.stat-label {
  display: block;
  color: var(--muted);
  font-size: .8rem;
}

.stat-value {
  display: block;
  margin-top: 4px;
  font-size: 1.1rem;
  font-variant-numeric: tabular-nums;
}

.stat-value.good {
  color: #9ed6ac;
}

.stat-value.even {
  color: #e0da98;
}

.stat-value.bad {
  color: #e09a9a;
}

.matchup-lists,
.overview-lists {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
  padding: 0 16px 16px;
}

.matchup-lists h3,
.overview-lists h3,
.matchup-all h3 {
  margin: 0 0 8px;
  font-size: .9rem;
}

.matchup-lists ul,
.overview-lists ul {
  margin: 0;
  padding: 0;
  list-style: none;
}

.matchup-lists li,
.overview-lists li {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
  padding-block: 4px;
  border-bottom: 1px solid rgba(53, 61, 54, .5);
}

.matchup-numbers {
  display: inline-flex;
  align-items: baseline;
  gap: 8px;
  white-space: nowrap;
}

.matchup-lists li:last-child,
.overview-lists li:last-child {
  border-bottom: 0;
}

.matchup-all {
  padding: 0 16px 16px;
}

.detail-empty {
  padding: 16px;
}

.matrix-wrap {
  max-height: 72vh;
  overflow: auto;
  border: 1px solid var(--line);
  border-radius: 14px;
  background: #1b201d;
}

.matrix-table {
  border-collapse: separate;
  border-spacing: 0;
  font-size: .72rem;
}

.matrix-table th,
.matrix-table td {
  padding: 0;
  border-right: 1px solid #2a322a;
  border-bottom: 1px solid #2a322a;
  text-align: center;
}

.matrix-table thead th {
  position: sticky;
  top: 0;
  z-index: 2;
  height: 150px;
  vertical-align: bottom;
  background: #242a24;
}

.matrix-corner {
  left: 0;
  z-index: 3 !important;
  width: 150px;
  padding: 8px !important;
  text-align: left !important;
  vertical-align: bottom !important;
}

.matrix-row-head {
  position: sticky;
  left: 0;
  z-index: 1;
  min-width: 150px;
  padding: 6px 10px !important;
  background: #1b201d;
  text-align: left !important;
}

.matrix-head {
  appearance: none;
  border: 0;
  background: none;
  color: var(--accent);
  cursor: pointer;
  font: inherit;
  padding: 0 6px 6px;
}

.matrix-table thead .matrix-head {
  writing-mode: vertical-rl;
  transform: rotate(180deg);
  padding: 6px 0;
}

.matrix-head:hover {
  text-decoration: underline;
}

.matrix-cell {
  width: 42px;
  height: 30px;
  min-width: 42px;
  color: #f2f6ee;
  font-variant-numeric: tabular-nums;
}

.matrix-cell.empty {
  background: #171c18;
}

.matrix-cell.empty .matrix-self {
  color: #3a433b;
}

.matrix-table tbody tr.active .matrix-row-head,
.matrix-table tbody tr.active .matrix-cell {
  outline: 1px solid rgba(211, 235, 134, .45);
}

.matrix-legend {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 18px;
  margin-top: 12px;
  color: var(--muted);
  font-size: .8rem;
}

.legend-swatch {
  display: inline-block;
  width: 10px;
  height: 10px;
  margin-inline-end: 5px;
  border-radius: 2px;
}

@media (max-width: 980px) {
  .heroes-layout {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 640px) {
  .detail-stats,
  .matchup-lists,
  .overview-lists {
    grid-template-columns: 1fr;
  }

  .heroes-controls .v-select {
    max-width: none;
    width: 100%;
  }

  .win-bar {
    width: 34px;
  }

  .win-col {
    min-width: 96px;
  }

  .heroes-table :deep(th),
  .heroes-table :deep(td),
  .matchup-all :deep(th),
  .matchup-all :deep(td) {
    padding-inline: 6px;
  }

  .matrix-row-head {
    min-width: 112px;
  }

  .matrix-corner {
    width: 112px;
  }

  .matrix-table thead th {
    height: 116px;
  }
}
</style>
