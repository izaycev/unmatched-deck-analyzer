<script setup>
import { computed, ref, watch } from 'vue'
import { getJSON } from './api'
import JobsPanel from './JobsPanel.vue'
import Statistics from './Statistics.vue'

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
  { title: 'По оценке силы', value: 'strength' },
  { title: 'По обновлению', value: 'updated' },
]

const view = ref(window.location.hash === '#stats' ? 'stats' : 'catalog')
function showView(next) {
  view.value = next
  const hash = next === 'stats' ? '#stats' : ''
  if (window.location.hash !== hash) {
    history.replaceState(null, '', window.location.pathname + window.location.search + hash)
  }
}

const search = ref('')
const submittedSearch = ref('')
const source = ref('')
const language = ref('')
const sort = ref('likes')
const page = ref(1)
const pageSize = 25
const items = ref([])
const pagination = ref(null)
const loading = ref(false)
const listError = ref('')
const reload = ref(0)

function applySearch() {
  submittedSearch.value = search.value?.trim() || ''
  page.value = 1
}

watch([source, language, sort], () => { page.value = 1 }, { flush: 'sync' })
watch([submittedSearch, source, language, sort, page, reload], async (_, __, onCleanup) => {
  const request = new AbortController()
  onCleanup(() => request.abort())
  const query = new URLSearchParams({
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
    const data = await getJSON('/decks?' + query, request.signal)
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

const selected = ref(null)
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
})

const numberFormat = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 2 })
function formatNumber(value) {
  return value == null ? '—' : numberFormat.format(value)
}

function languageLabel(value) {
  return value ? languages.find((option) => option.value === value)?.title || value : '—'
}

const sourceLabel = (value) => value === 'official' ? 'Официальная' : 'Фанатская'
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
          <span v-if="pagination && !listError" class="count">
            Всего: {{ formatNumber(pagination.total) }}
          </span>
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
                  <th scope="col">Колода</th>
                  <th scope="col">Источник</th>
                  <th scope="col">Язык</th>
                  <th scope="col" class="numeric">Карты</th>
                  <th scope="col" class="numeric">Лайки</th>
                  <th scope="col" class="numeric">Оценка силы</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="item in items" :key="item.id">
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

      <Statistics v-show="view === 'stats'" :refresh-key="reload" />
    </v-main>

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
  </v-app>
</template>
