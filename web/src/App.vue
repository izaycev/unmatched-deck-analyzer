<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { getJSON } from './api'
import JobsPanel from './JobsPanel.vue'
import Statistics from './Statistics.vue'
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
const views = ['catalog', 'rankings', 'stats']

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
const detailLoading = ref(false)
const detailError = ref('')
let detailTrigger

function showDeck(id, event) {
  detailTrigger = event.currentTarget
  selected.value = id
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
  detailError.value = ''
  detailLoading.value = id !== null
  if (id === null) return

  const request = new AbortController()
  onCleanup(() => request.abort())
  const path = '/decks/' + encodeURIComponent(id)
  try {
    const [details, analysis] = await Promise.all([
      getJSON(path, request.signal),
      getJSON(path + '/metrics', request.signal),
    ])
    if (request.signal.aborted) return
    deck.value = details
    metrics.value = analysis.metrics
  } catch (error) {
    if (!request.signal.aborted) detailError.value = error.message
  } finally {
    if (!request.signal.aborted) detailLoading.value = false
  }
}, { immediate: true })

const compareSelection = ref([])
const compareOpen = ref(false)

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
  if (selected.value) params.set('deck', selected.value)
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
  selected.value = params.get('deck') || null
  window.setTimeout(() => { applyingPopState = false }, 0)
}

watch([submittedSearch, source, language, sort, page, rankBy, rankPage], () => syncURL(false))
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
                v-model="search" label="Название или автор" variant="outlined"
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
                    <span v-if="item.author" class="author">{{ item.author }}</span>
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

      <Statistics v-show="view === 'stats'" :refresh-key="reload" />
    </v-main>

    <div v-if="compareSelection.length" class="compare-bar" role="region" aria-label="Сравнение колод">
      <span class="compare-count">Выбрано: {{ compareSelection.length }} из 4</span>
      <v-btn size="small" color="primary" :disabled="compareSelection.length < 2" @click="compareOpen = true">Сравнить</v-btn>
      <v-btn size="small" variant="text" @click="compareSelection = []">Очистить</v-btn>
    </div>

    <v-dialog v-model="dialogOpen" max-width="680" aria-labelledby="deck-title" @after-leave="restoreDetailFocus">
      <v-card class="deck-dialog">
        <header class="dialog-header">
          <h2 id="deck-title">{{ deck?.name || 'Колода' }}</h2>
          <v-btn variant="text" @click="dialogOpen = false">Закрыть</v-btn>
        </header>
        <v-progress-linear v-if="detailLoading" indeterminate color="primary" aria-label="Загрузка колоды" />
        <v-card-text v-else-if="detailError">
          <v-alert type="error" variant="tonal">{{ detailError }}</v-alert>
        </v-card-text>
        <v-card-text v-else-if="deck">
          <dl class="deck-facts">
            <div><dt>Источник</dt><dd>{{ sourceLabel(deck.source) }}</dd></div>
            <div><dt>Автор</dt><dd>{{ deck.author || '—' }}</dd></div>
            <div><dt>Язык</dt><dd>{{ languageLabel(deck.language) }}</dd></div>
            <div><dt>Карт</dt><dd>{{ formatNumber(deck.total_cards) }}</dd></div>
            <div><dt>Лайков</dt><dd>{{ formatNumber(deck.likes) }}</dd></div>
            <div v-if="deck.version_name"><dt>Версия</dt><dd>{{ deck.version_name }}</dd></div>
          </dl>

          <v-btn v-if="safeDeckURL" :href="safeDeckURL" target="_blank" rel="noopener noreferrer" color="primary" variant="outlined">
            Открыть источник
          </v-btn>

          <h3 class="metrics-heading">Метрики</h3>
          <v-table v-if="metrics.length" density="compact" aria-label="Метрики колоды">
            <thead>
              <tr><th scope="col">Показатель</th><th scope="col" class="numeric">Значение</th></tr>
            </thead>
            <tbody>
              <tr v-for="metric in metrics" :key="metric.key">
                <td>{{ metric.label || metric.key }}</td>
                <td class="numeric">{{ formatNumber(metric.value) }}</td>
              </tr>
            </tbody>
          </v-table>
          <p v-else class="muted">Для этой колоды ещё нет результатов анализа.</p>
        </v-card-text>
      </v-card>
    </v-dialog>

    <CompareDialog v-model="compareOpen" :decks="compareSelection" />
  </v-app>
</template>
