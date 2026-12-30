<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { getJSON } from './api'
import JobsPanel from './JobsPanel.vue'
import Statistics from './Statistics.vue'
import MatchupsView from './MatchupsView.vue'
import CompareDialog from './CompareDialog.vue'

const sources = [
  { title: 'Все источники', value: '' },
  { title: 'Фанатские', value: 'fan' },
  { title: 'Официальные', value: 'official' },
]
const languageNames = new Intl.DisplayNames('ru', { type: 'language', fallback: 'none' })
const supportedLanguages = ['de', 'el', 'en', 'es', 'fr', 'hu', 'it', 'ja', 'ko', 'nl', 'pl', 'pt', 'ru', 'uk', 'zh']
const languages = [
  { title: 'Все языки', value: '' },
  ...supportedLanguages.map((value) => ({ title: languageNames.of(value), value }))
    .sort((a, b) => a.title.localeCompare(b.title, 'ru')),
  { title: 'Не определён', value: 'und' },
]
const sorts = [
  { title: 'По лайкам', value: 'likes' },
  { title: 'По названию', value: 'name' },
  { title: 'По рейтингу', value: 'rating' },
  { title: 'По оценке силы', value: 'strength' },
  { title: 'По обновлению', value: 'updated' },
]
const rankSorts = [
  { title: 'По рейтингу', value: 'rating' },
  { title: 'По оценке силы', value: 'strength' },
  { title: 'По лайкам', value: 'likes' },
]
const views = ['catalog', 'rankings', 'heroes', 'stats']

const query = new URLSearchParams(window.location.search)
const initialView = views.includes(query.get('view'))
  ? query.get('view')
  : (window.location.hash === '#stats' ? 'stats' : 'catalog')
const initialLanguage = languages.some((option) => option.value === query.get('language'))
  ? query.get('language')
  : ''

const view = ref(initialView)
const search = ref(query.get('search') || '')
const submittedSearch = ref(search.value)
const source = ref(['fan', 'official'].includes(query.get('source')) ? query.get('source') : '')
const language = ref(initialLanguage)
const sort = ref(sorts.some((option) => option.value === query.get('sort')) ? query.get('sort') : 'likes')
const page = ref(Math.max(1, Number.parseInt(query.get('page') || '1', 10) || 1))
const pageSize = 25

const items = ref([])
const pagination = ref(null)
const loading = ref(false)
const listError = ref('')
const reload = ref(0)

const rankBy = ref(rankSorts.some((option) => option.value === query.get('by')) ? query.get('by') : 'rating')
const rankPage = ref(Math.max(1, Number.parseInt(query.get('rpage') || '1', 10) || 1))
const rankPageSize = 25
const rankItems = ref([])
const rankPagination = ref(null)
const rankLoading = ref(false)
const rankError = ref('')

const heroMinValues = [0, 5, 10, 30, 50]
const initialHeroMin = Number.parseInt(query.get('mg') || '', 10)
const heroSlug = ref(query.get('hero') || '')
const heroMin = ref(heroMinValues.includes(initialHeroMin) ? initialHeroMin : 10)
const heroMode = ref(query.get('hm') === 'matrix' ? 'matrix' : 'list')

function showView(next) {
  view.value = next
}

function applySearch() {
  submittedSearch.value = search.value?.trim() || ''
  page.value = 1
}

const hasFilters = computed(() => Boolean(
  submittedSearch.value || source.value || language.value || sort.value !== 'likes' || page.value > 1,
))

function resetFilters() {
  search.value = ''
  submittedSearch.value = ''
  source.value = ''
  language.value = ''
  sort.value = 'likes'
  page.value = 1
}

watch([source, language, sort], () => { page.value = 1 }, { flush: 'sync' })
watch(rankBy, () => { rankPage.value = 1 }, { flush: 'sync' })

watch([view, submittedSearch, source, language, sort, page, reload], async (_, __, onCleanup) => {
  if (view.value !== 'catalog') return
  const request = new AbortController()
  onCleanup(() => request.abort())
  const params = new URLSearchParams({
    page: page.value,
    page_size: pageSize,
    search: submittedSearch.value,
    source: source.value,
    language: language.value,
    sort: sort.value,
    order: sort.value === 'name' ? 'asc' : 'desc',
  })
  loading.value = true
  listError.value = ''
  try {
    const data = await getJSON('/decks?' + params, request.signal)
    if (request.signal.aborted) return
    const lastPage = Math.max(1, data.pagination.total_pages)
    if (page.value > lastPage) {
      page.value = lastPage
      return
    }
    items.value = data.items
    pagination.value = data.pagination
  } catch (error) {
    if (!request.signal.aborted) listError.value = error.message
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}, { immediate: true })

watch([view, rankBy, rankPage, reload], async (_, __, onCleanup) => {
  if (view.value !== 'rankings') return
  const request = new AbortController()
  onCleanup(() => request.abort())
  const params = new URLSearchParams({ page: rankPage.value, page_size: rankPageSize, by: rankBy.value })
  rankLoading.value = true
  rankError.value = ''
  try {
    const data = await getJSON('/rankings?' + params, request.signal)
    if (request.signal.aborted) return
    const lastPage = Math.max(1, data.pagination.total_pages)
    if (rankPage.value > lastPage) {
      rankPage.value = lastPage
      return
    }
    rankItems.value = data.items
    rankPagination.value = data.pagination
  } catch (error) {
    if (!request.signal.aborted) rankError.value = error.message
  } finally {
    if (!request.signal.aborted) rankLoading.value = false
  }
}, { immediate: true })

const selected = ref(query.get('deck') || null)
const deck = ref(null)
const metrics = ref([])
const composition = ref(null)
const tab = ref('overview')
const cardFilter = ref('')
const detailLoading = ref(false)
const detailError = ref('')
let detailTrigger

const tabs = [
  { value: 'overview', title: 'Обзор' },
  { value: 'cards', title: 'Карты' },
  { value: 'metrics', title: 'Метрики' },
]
const cardTypes = { attack: 'Атака', defense: 'Защита', versatile: 'Универсальная', scheme: 'Схема', unknown: 'Другая' }
const availabilityLabels = { any: 'Любой боец', hero: 'Герой', sidekick: 'Помощник', unknown: '—' }
const issueLabels = {
  guessed_fighter: 'Боец определён предположительно',
  unrecognized_fighter: 'Боец не распознан',
  not_30_cards: 'Не 30 карт',
  extra_fighters: 'Лишние бойцы',
  language_unsupported: 'Неподдерживаемый язык',
  parse_warning: 'Предупреждение разбора',
  duplicate_name: 'Дубликат названия',
  no_cards: 'Нет карт',
  duplicate_content: 'Дубликат содержимого',
  official_rework: 'Официальная переработка',
  missing_hero: 'Нет героя',
  incomplete_official: 'Неполная официальная колода',
  official_copy: 'Копия официальной колоды',
  missing_field: 'Пустое поле',
  no_texts: 'Нет текстов карт',
  unreleased: 'Не выпущена',
  missing: 'Колода пропала',
  unknown_type: 'Неизвестный тип карты',
}

function showDeck(id, event) {
  if (event) detailTrigger = event.currentTarget
  selected.value = id
}

function showHeroMatchups() {
  const id = deck.value?.id
  if (!id?.startsWith('umdb:')) return
  selected.value = null
  heroSlug.value = id.slice('umdb:'.length)
  view.value = 'heroes'
}

function restoreDetailFocus() {
  detailTrigger?.focus()
  detailTrigger = null
}

const dialogOpen = computed({
  get: () => selected.value !== null,
  set: (open) => { if (!open) selected.value = null },
})

watch(selected, async (id, _, onCleanup) => {
  deck.value = null
  metrics.value = []
  composition.value = null
  tab.value = 'overview'
  cardFilter.value = ''
  detailError.value = ''
  detailLoading.value = id !== null
  if (id === null) return

  const request = new AbortController()
  onCleanup(() => request.abort())
  const path = '/decks/' + encodeURIComponent(id)
  try {
    const [details, analysis, extra] = await Promise.all([
      getJSON(path, request.signal),
      getJSON(path + '/metrics', request.signal),
      getJSON(path + '/composition', request.signal).catch(() => null),
    ])
    if (request.signal.aborted) return
    deck.value = details
    metrics.value = analysis.metrics
    composition.value = extra
  } catch (error) {
    if (!request.signal.aborted) detailError.value = error.message
  } finally {
    if (!request.signal.aborted) detailLoading.value = false
  }
}, { immediate: true })

const initialCompare = (query.get('compare') || '').split(',').filter(Boolean).slice(0, 4)
const compareSelection = ref(initialCompare.map((id) => ({ id })))
const compareOpen = ref(initialCompare.length >= 2)

function isCompared(id) {
  return compareSelection.value.some((item) => item.id === id)
}

function toggleCompare(item) {
  if (isCompared(item.id)) {
    compareSelection.value = compareSelection.value.filter((entry) => entry.id !== item.id)
  } else if (compareSelection.value.length < 4) {
    compareSelection.value = [...compareSelection.value, item]
  }
}

function compareFromRanking(item) {
  toggleCompare({ ...item, source: 'fan' })
}

function removeCompare(id) {
  compareSelection.value = compareSelection.value.filter((entry) => entry.id !== id)
}

function compareWithNearest() {
  if (!deck.value?.nearest_id) return
  const merged = [...compareSelection.value]
  for (const item of [
    { id: deck.value.id, name: deck.value.name },
    { id: deck.value.nearest_id, name: deck.value.nearest_name },
  ]) {
    if (!item.id || merged.some((entry) => entry.id === item.id)) continue
    if (merged.length < 4) merged.push(item)
  }
  compareSelection.value = merged
  if (merged.length >= 2) compareOpen.value = true
}

const cardTypeOptions = computed(() => {
  const present = new Set((composition.value?.cards || []).map((card) => card.type))
  return [
    { title: 'Все карты', value: '' },
    ...[...present].map((type) => ({ title: cardTypes[type] || type, value: type })),
  ]
})
const filteredCards = computed(() => {
  const cards = composition.value?.cards || []
  return cardFilter.value ? cards.filter((card) => card.type === cardFilter.value) : cards
})

function cardEffectParts(card) {
  return [
    { label: '', text: card.basic_text },
    { label: 'Сразу', text: card.immediate_text },
    { label: 'Во время боя', text: card.during_text },
    { label: 'После боя', text: card.after_text },
  ].filter((part) => part.text)
}

function percentWidth(value) {
  return Math.max(0, Math.min(100, Number(value) || 0))
}

function formatPercent(value) {
  return value == null ? '—' : new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 1 }).format(value * 100) + '%'
}

const issueLabel = (kind) => issueLabels[kind] || kind

let applyingPopState = false

function buildURL() {
  const params = new URLSearchParams()
  if (view.value !== 'catalog') params.set('view', view.value)
  if (submittedSearch.value) params.set('search', submittedSearch.value)
  if (source.value) params.set('source', source.value)
  if (language.value) params.set('language', language.value)
  if (sort.value !== 'likes') params.set('sort', sort.value)
  if (page.value > 1) params.set('page', String(page.value))
  if (view.value === 'rankings') {
    if (rankBy.value !== 'rating') params.set('by', rankBy.value)
    if (rankPage.value > 1) params.set('rpage', String(rankPage.value))
  }
  if (view.value === 'heroes') {
    if (heroSlug.value) params.set('hero', heroSlug.value)
    if (heroMin.value !== 10) params.set('mg', String(heroMin.value))
    if (heroMode.value === 'matrix') params.set('hm', 'matrix')
  }
  if (selected.value) params.set('deck', selected.value)
  if (compareSelection.value.length) params.set('compare', compareSelection.value.map((item) => item.id).join(','))
  const search = params.toString()
  return window.location.pathname + (search ? '?' + search : '')
}

function syncURL(push) {
  if (applyingPopState) return
  history[push ? 'pushState' : 'replaceState'](null, '', buildURL())
}

function applyQuery() {
  const params = new URLSearchParams(window.location.search)
  applyingPopState = true
  view.value = views.includes(params.get('view')) ? params.get('view') : 'catalog'
  const nextSearch = params.get('search') || ''
  search.value = nextSearch
  submittedSearch.value = nextSearch
  source.value = ['fan', 'official'].includes(params.get('source')) ? params.get('source') : ''
  language.value = languages.some((option) => option.value === params.get('language')) ? params.get('language') : ''
  sort.value = sorts.some((option) => option.value === params.get('sort')) ? params.get('sort') : 'likes'
  page.value = Math.max(1, Number.parseInt(params.get('page') || '1', 10) || 1)
  rankBy.value = rankSorts.some((option) => option.value === params.get('by')) ? params.get('by') : 'rating'
  rankPage.value = Math.max(1, Number.parseInt(params.get('rpage') || '1', 10) || 1)
  heroSlug.value = params.get('hero') || ''
  const nextHeroMin = Number.parseInt(params.get('mg') || '', 10)
  heroMin.value = heroMinValues.includes(nextHeroMin) ? nextHeroMin : 10
  heroMode.value = params.get('hm') === 'matrix' ? 'matrix' : 'list'
  selected.value = params.get('deck') || null
  const nextCompare = (params.get('compare') || '').split(',').filter(Boolean).slice(0, 4)
  compareSelection.value = nextCompare.map((id) => ({ id }))
  compareOpen.value = nextCompare.length >= 2
  window.setTimeout(() => { applyingPopState = false }, 0)
}

watch([submittedSearch, source, language, sort, page, rankBy, rankPage], () => syncURL(false))
watch([heroSlug, heroMin, heroMode], () => syncURL(false))
watch(compareSelection, () => syncURL(false))
watch(view, () => syncURL(true))
watch(selected, () => syncURL(selected.value !== null))

onMounted(() => {
  if (window.location.hash === '#stats' && !query.get('view')) syncURL(false)
  window.addEventListener('popstate', applyQuery)
})
onUnmounted(() => window.removeEventListener('popstate', applyQuery))

const numberFormat = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 2 })
function formatNumber(value) {
  return value == null ? '—' : numberFormat.format(value)
}

function languageLabel(value) {
  return value ? languages.find((option) => option.value === value)?.title || value : '—'
}

const sourceLabel = (value) => value === 'official' ? 'Официальная' : value === 'fan' ? 'Фанатская' : '—'
const safeDeckURL = computed(() => {
  try {
    const url = new URL(deck.value?.url)
    if (url.protocol === 'https:' || url.protocol === 'http:') return url.href
  } catch {
    // У некоторых колод нет ссылки на источник.
  }
  return null
})
</script>

<template>
  <v-app>
    <header class="site-header">
      <div class="shell brand">
        <span class="brand-mark" aria-hidden="true"><span></span></span>
        <span class="brand-title">Unmatched Deck Analyzer</span>
        <nav class="site-nav" aria-label="Разделы">
          <v-btn size="small" color="primary" :variant="view === 'catalog' ? 'tonal' : 'text'" @click="showView('catalog')">
            Каталог
          </v-btn>
          <v-btn size="small" color="primary" :variant="view === 'rankings' ? 'tonal' : 'text'" @click="showView('rankings')">
            Рейтинги
          </v-btn>
          <v-btn size="small" color="primary" :variant="view === 'heroes' ? 'tonal' : 'text'" @click="showView('heroes')">
            Герои
          </v-btn>
          <v-btn size="small" color="primary" :variant="view === 'stats' ? 'tonal' : 'text'" @click="showView('stats')">
            Статистика
          </v-btn>
        </nav>
        <JobsPanel @completed="reload++" />
      </div>
    </header>

    <v-main>
      <section v-show="view === 'catalog'" class="shell catalog">
        <div class="catalog-heading">
          <h1>Каталог колод</h1>
          <div class="heading-meta">
            <span v-if="pagination && !listError" class="count">
              Всего: {{ formatNumber(pagination.total) }}
            </span>
            <v-btn v-if="hasFilters" size="small" variant="text" @click="resetFilters">Сбросить фильтры</v-btn>
          </div>
        </div>

        <v-card class="catalog-card" variant="flat">
          <form class="filters" aria-label="Фильтры каталога" @submit.prevent="applySearch">
            <div class="search">
              <v-text-field
                v-model="search" label="Название, набор или автор" variant="outlined"
                density="comfortable" hide-details
              />
              <v-btn type="submit" color="primary" height="48">Найти</v-btn>
            </div>
            <v-select v-model="source" :items="sources" label="Источник" variant="outlined" density="comfortable" hide-details />
            <v-select v-model="language" :items="languages" label="Язык" variant="outlined" density="comfortable" hide-details />
            <v-select v-model="sort" :items="sorts" label="Сортировка" variant="outlined" density="comfortable" hide-details />
          </form>

          <div class="list-progress">
            <v-progress-linear v-if="loading" indeterminate color="primary" aria-label="Загрузка колод" />
          </div>

          <div :aria-busy="loading">
            <v-alert v-if="listError" class="state" type="error" variant="tonal">
              {{ listError }}
              <v-btn class="ms-2" variant="text" @click="reload++">Повторить</v-btn>
            </v-alert>
            <v-table v-else-if="items.length" class="catalog-table" aria-label="Колоды">
              <thead>
                <tr>
                  <th scope="col" class="pick"><span class="visually-hidden">Сравнение</span></th>
                  <th scope="col">Колода</th>
                  <th scope="col">Источник</th>
                  <th scope="col">Язык</th>
                  <th scope="col" class="numeric">Карты</th>
                  <th scope="col" class="numeric">Лайки</th>
                  <th scope="col" class="numeric">Рейтинг</th>
                  <th scope="col" class="numeric">Оценка силы</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="item in items" :key="item.id">
                  <td class="pick">
                    <input
                      type="checkbox" :checked="isCompared(item.id)"
                      :disabled="!isCompared(item.id) && compareSelection.length >= 4"
                      :aria-label="'Добавить ' + (item.name || item.id) + ' к сравнению'"
                      @change="toggleCompare(item)"
                    >
                  </td>
                  <td>
                    <button class="deck-link" type="button" @click="showDeck(item.id, $event)">{{ item.name || item.id }}</button>
                    <span v-if="item.set_name || item.author" class="author">{{ item.set_name || item.author }}</span>
                  </td>
                  <td>
                    <v-chip size="small" variant="tonal" :color="item.source === 'official' ? 'primary' : undefined">
                      {{ sourceLabel(item.source) }}
                    </v-chip>
                  </td>
                  <td>{{ languageLabel(item.language) }}</td>
                  <td class="numeric">{{ formatNumber(item.total_cards) }}</td>
                  <td class="numeric">{{ formatNumber(item.likes) }}</td>
                  <td class="numeric">{{ formatNumber(item.rating) }}</td>
                  <td class="numeric">{{ formatNumber(item.strength) }}</td>
                </tr>
              </tbody>
            </v-table>
            <p v-else-if="loading" class="state" role="status">Загрузка колод…</p>
            <p v-else class="state" role="status">
              {{ source || language || submittedSearch
                ? 'По заданным фильтрам колоды не найдены.'
                : 'В базе пока нет колод. Их можно загрузить командами crawl или official.' }}
            </p>
          </div>

          <footer v-if="pagination?.total > 0 && !listError" class="catalog-footer">
            <span>
              {{ formatNumber((pagination.page - 1) * pageSize + 1) }}–{{ formatNumber((pagination.page - 1) * pageSize + items.length) }}
              из {{ formatNumber(pagination.total) }}
            </span>
            <v-pagination
              v-if="pagination.total_pages > 1"
              v-model="page" :length="pagination.total_pages" :total-visible="4"
              density="comfortable" :disabled="loading"
            />
          </footer>
        </v-card>
      </section>

      <section v-show="view === 'rankings'" class="shell catalog">
        <div class="catalog-heading">
          <h1>Рейтинги</h1>
          <span v-if="rankPagination && !rankError" class="count">
            Фанатских колод: {{ formatNumber(rankPagination.total) }}
          </span>
        </div>

        <v-card class="catalog-card" variant="flat">
          <form class="filters ranking-filters" aria-label="Параметры рейтинга" @submit.prevent>
            <v-select v-model="rankBy" :items="rankSorts" label="Сортировка" variant="outlined" density="comfortable" hide-details />
          </form>

          <div class="list-progress">
            <v-progress-linear v-if="rankLoading" indeterminate color="primary" aria-label="Загрузка рейтинга" />
          </div>

          <div :aria-busy="rankLoading">
            <v-alert v-if="rankError" class="state" type="error" variant="tonal">
              {{ rankError }}
              <v-btn class="ms-2" variant="text" @click="reload++">Повторить</v-btn>
            </v-alert>
            <v-table v-else-if="rankItems.length" class="catalog-table ranking-table" aria-label="Рейтинг колод">
              <thead>
                <tr>
                  <th scope="col" class="numeric">#</th>
                  <th scope="col" class="pick"><span class="visually-hidden">Сравнение</span></th>
                  <th scope="col">Колода</th>
                  <th scope="col" class="numeric">Рейтинг</th>
                  <th scope="col" class="numeric">Оценка силы</th>
                  <th scope="col" class="numeric">Лайки</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="item in rankItems" :key="item.id">
                  <td class="numeric">{{ item.rank }}</td>
                  <td class="pick">
                    <input
                      type="checkbox" :checked="isCompared(item.id)"
                      :disabled="!isCompared(item.id) && compareSelection.length >= 4"
                      :aria-label="'Добавить ' + (item.name || item.id) + ' к сравнению'"
                      @change="compareFromRanking(item)"
                    >
                  </td>
                  <td>
                    <button class="deck-link" type="button" @click="showDeck(item.id, $event)">{{ item.name || item.id }}</button>
                  </td>
                  <td class="numeric">{{ formatNumber(item.rating) }}</td>
                  <td class="numeric">{{ formatNumber(item.strength) }}</td>
                  <td class="numeric">{{ formatNumber(item.likes) }}</td>
                </tr>
              </tbody>
            </v-table>
            <p v-else-if="rankLoading" class="state" role="status">Загрузка рейтинга…</p>
            <p v-else class="state" role="status">
              Фанатских колод пока нет. Их можно загрузить командой crawl.
            </p>
          </div>

          <footer v-if="rankPagination?.total > 0 && !rankError" class="catalog-footer">
            <span>
              Страница {{ rankPagination.page }} из {{ Math.max(1, rankPagination.total_pages) }}
            </span>
            <v-pagination
              v-if="rankPagination.total_pages > 1"
              v-model="rankPage" :length="rankPagination.total_pages" :total-visible="4"
              density="comfortable" :disabled="rankLoading"
            />
          </footer>
        </v-card>
      </section>

      <MatchupsView
        v-if="view === 'heroes'"
        :refresh-key="reload"
        :hero="heroSlug"
        :min-games="heroMin"
        :mode="heroMode"
        @update:hero="heroSlug = $event"
        @update:min-games="heroMin = $event"
        @update:mode="heroMode = $event"
        @open-deck="showDeck($event)"
      />
      <Statistics v-show="view === 'stats'" :refresh-key="reload" />
    </v-main>

    <div v-if="compareSelection.length" class="compare-bar" role="region" aria-label="Сравнение колод">
      <span class="compare-count">Выбрано: {{ compareSelection.length }} из 4</span>
      <v-btn size="small" color="primary" :disabled="compareSelection.length < 2" @click="compareOpen = true">Сравнить</v-btn>
      <v-btn size="small" variant="text" @click="compareSelection = []">Очистить</v-btn>
    </div>

    <v-dialog v-model="dialogOpen" max-width="820" aria-labelledby="deck-title" @after-leave="restoreDetailFocus">
      <v-card class="deck-dialog">
        <header class="dialog-header">
          <h2 id="deck-title">{{ deck?.name || 'Колода' }}</h2>
          <v-btn variant="text" @click="dialogOpen = false">Закрыть</v-btn>
        </header>
        <v-progress-linear v-if="detailLoading" indeterminate color="primary" aria-label="Загрузка колоды" />
        <v-card-text v-else-if="detailError">
          <v-alert type="error" variant="tonal">{{ detailError }}</v-alert>
        </v-card-text>
        <template v-else-if="deck">
          <div class="dialog-tabs" role="tablist" aria-label="Разделы колоды">
            <button
              v-for="item in tabs" :key="item.value" type="button" class="tab"
              :class="{ active: tab === item.value }" role="tab"
              :aria-selected="tab === item.value" @click="tab = item.value"
            >
              {{ item.title }}
            </button>
          </div>

          <v-card-text v-if="tab === 'overview'">
            <dl class="deck-facts">
              <div><dt>Источник</dt><dd>{{ sourceLabel(deck.source) }}</dd></div>
              <div v-if="deck.set_name"><dt>Набор</dt><dd>{{ deck.set_name }}</dd></div>
              <div><dt>Автор</dt><dd>{{ deck.author || '—' }}</dd></div>
              <div><dt>Язык</dt><dd>{{ languageLabel(deck.language) }}</dd></div>
              <div><dt>Карт</dt><dd>{{ formatNumber(deck.total_cards) }}</dd></div>
              <div><dt>Лайков</dt><dd>{{ formatNumber(deck.likes) }}</dd></div>
              <div><dt>Рейтинг</dt><dd>{{ formatNumber(deck.rating) }}</dd></div>
              <div>
                <dt>Оценка силы</dt>
                <dd>
                  {{ formatNumber(deck.strength) }}
                  <span v-if="deck.strength_pct != null" class="muted">· p{{ Math.round(deck.strength_pct) }}</span>
                </dd>
              </div>
              <div v-if="deck.games != null"><dt>Партий</dt><dd>{{ formatNumber(deck.games) }}</dd></div>
              <div v-if="deck.win_rate != null"><dt>Винрейт</dt><dd>{{ formatPercent(deck.win_rate) }}</dd></div>
              <div v-if="deck.version_name"><dt>Версия</dt><dd>{{ deck.version_name }}</dd></div>
              <div v-if="deck.missing_since">
                <dt>Статус</dt>
                <dd class="warning-text">Нет в источнике с {{ deck.missing_since.slice(0, 10) }}</dd>
              </div>
            </dl>

            <v-btn v-if="safeDeckURL" :href="safeDeckURL" target="_blank" rel="noopener noreferrer" color="primary" variant="outlined">
              Открыть источник
            </v-btn>
            <v-btn
              v-if="deck.source === 'official'" class="ms-2" size="small" color="primary" variant="outlined"
              @click="showHeroMatchups"
            >
              Матчапы героя
            </v-btn>

            <section v-if="deck.nearest_id" class="nearest-block">
              <h3>Похожая официальная колода</h3>
              <p>
                <button class="deck-link" type="button" @click="showDeck(deck.nearest_id)">
                  {{ deck.nearest_name || deck.nearest_id }}
                </button>
                <span class="muted"> · расстояние {{ formatNumber(deck.nearest_dist) }}</span>
              </p>
              <v-btn size="small" variant="outlined" color="primary" @click="compareWithNearest">
                Сравнить с текущей
              </v-btn>
            </section>

            <section v-if="composition && (composition.outliers.length || composition.issues.length)" class="diagnostics">
              <div v-if="composition.outliers.length">
                <h3>Выбросы относительно официальных героев</h3>
                <ul class="diagnostics-list">
                  <li v-for="outlier in composition.outliers" :key="outlier.metric">{{ outlier.reason }}</li>
                </ul>
              </div>
              <div v-if="composition.issues.length">
                <h3>Замечания разбора</h3>
                <ul class="diagnostics-list">
                  <li v-for="(issue, index) in composition.issues" :key="index">
                    <strong>{{ issueLabel(issue.kind) }}</strong><span v-if="issue.detail">: {{ issue.detail }}</span>
                  </li>
                </ul>
              </div>
            </section>
          </v-card-text>

          <v-card-text v-else-if="tab === 'cards'">
            <template v-if="composition">
              <div class="crew">
                <article v-for="hero in composition.heroes" :key="'hero-' + hero.slot" class="crew-card">
                  <h3>{{ hero.name }} <span v-if="hero.quantity > 1" class="muted">×{{ hero.quantity }}</span></h3>
                  <p class="crew-stats">
                    HP {{ formatNumber(hero.hp) }} · Движение {{ formatNumber(hero.move) }} ·
                    {{ hero.ranged ? 'дальний бой' : 'ближний бой' }}
                  </p>
                  <p v-if="hero.special" class="crew-special">{{ hero.special }}</p>
                </article>
                <article v-for="sidekick in composition.sidekicks" :key="'sidekick-' + sidekick.slot" class="crew-card">
                  <h3>{{ sidekick.name }} <span v-if="sidekick.quantity > 1" class="muted">×{{ sidekick.quantity }}</span></h3>
                  <p class="crew-stats">
                    Помощник · HP {{ formatNumber(sidekick.hp) }} ·
                    {{ sidekick.ranged ? 'дальний бой' : 'ближний бой' }}
                  </p>
                </article>
              </div>

              <div class="cards-toolbar">
                <v-select
                  v-model="cardFilter" :items="cardTypeOptions" label="Тип карты"
                  variant="outlined" density="compact" hide-details
                />
                <span class="muted">{{ filteredCards.length }} из {{ composition.cards.length }}</span>
              </div>

              <ul class="card-list" aria-label="Карты колоды">
                <li v-for="card in filteredCards" :key="card.index" class="card-row">
                  <img
                    v-if="card.image_url" :src="card.image_url" alt="" class="card-thumb"
                    loading="lazy" @error="$event.target.remove()"
                  >
                  <div class="card-main">
                    <div class="card-title">
                      <strong>{{ card.title }}</strong>
                      <v-chip size="x-small" variant="tonal">{{ cardTypes[card.type] || card.type }}</v-chip>
                    </div>
                    <p class="card-meta">
                      <span>Зн. {{ card.value ?? (card.value_raw || '—') }}</span>
                      <span>Boost {{ formatNumber(card.boost) }}</span>
                      <span>×{{ card.quantity }}</span>
                      <span v-if="card.fighter">{{ card.fighter }}</span>
                      <span v-if="card.available_to !== 'hero'">{{ availabilityLabels[card.available_to] }}</span>
                      <span v-if="card.extra" class="muted">вне колоды</span>
                    </p>
                    <p v-for="part in cardEffectParts(card)" :key="part.label" class="card-effect">
                      <em v-if="part.label">{{ part.label }}:</em> {{ part.text }}
                    </p>
                  </div>
                </li>
              </ul>
              <p v-if="!filteredCards.length" class="muted">Карт такого типа нет.</p>
            </template>
            <p v-else class="muted">Состав колоды недоступен.</p>
          </v-card-text>

          <v-card-text v-else>
            <v-table v-if="metrics.length" density="compact" aria-label="Метрики колоды">
              <thead>
                <tr>
                  <th scope="col">Показатель</th>
                  <th scope="col" class="numeric">Значение</th>
                  <th scope="col" class="pct-col">Процентиль</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="metric in metrics" :key="metric.key">
                  <td>{{ metric.label || metric.key }}</td>
                  <td class="numeric">{{ formatNumber(metric.value) }}</td>
                  <td class="pct-cell">
                    <template v-if="metric.percentile != null">
                      <span class="pct-bar"><span :style="{ width: percentWidth(metric.percentile) + '%' }"></span></span>
                      <span class="pct-text">{{ Math.round(metric.percentile) }}%</span>
                    </template>
                    <span v-else class="muted">—</span>
                  </td>
                </tr>
              </tbody>
            </v-table>
            <p v-else class="muted">Для этой колоды ещё нет результатов анализа.</p>
          </v-card-text>
        </template>
      </v-card>
    </v-dialog>

    <CompareDialog v-model="compareOpen" :decks="compareSelection" @remove="removeCompare" />
  </v-app>
</template>
