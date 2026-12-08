<script setup>
import { computed, onUnmounted, ref, watch } from 'vue'
import { getJSON } from './api'

const props = defineProps({
  modelValue: { type: Boolean, default: false },
  decks: { type: Array, default: () => [] },
})
const emit = defineEmits(['update:modelValue', 'remove'])

const open = computed({
  get: () => props.modelValue,
  set: (value) => emit('update:modelValue', value),
})

const columns = ref([])
const loading = ref(false)
const error = ref('')
let controller

const numberFormat = new Intl.NumberFormat('ru-RU', { maximumFractionDigits: 2 })
const format = (value) => value == null ? '—' : numberFormat.format(value)
const sourceLabel = (value) => value === 'official' ? 'Официальная' : value === 'fan' ? 'Фанатская' : '—'

const metricRows = computed(() => {
  const rows = new Map()
  for (const column of columns.value) {
    for (const metric of column.metrics) {
      if (!rows.has(metric.key)) rows.set(metric.key, { key: metric.key, label: metric.label || metric.key })
    }
  }
  return [...rows.values()]
})

function metricValue(column, key) {
  return column.metrics.find((metric) => metric.key === key)?.value
}

async function load() {
  controller?.abort()
  const request = new AbortController()
  controller = request
  loading.value = true
  error.value = ''
  columns.value = []
  try {
    const loaded = await Promise.all(props.decks.map(async (deck) => {
      const path = '/decks/' + encodeURIComponent(deck.id)
      const [details, analysis] = await Promise.all([
        getJSON(path, request.signal),
        getJSON(path + '/metrics', request.signal),
      ])
      return { ...deck, ...details, metrics: analysis.metrics }
    }))
    if (!request.signal.aborted) columns.value = loaded
  } catch (err) {
    if (!request.signal.aborted) error.value = err.message
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}

watch(
  [() => props.modelValue, () => props.decks.map((deck) => deck.id).join(',')],
  ([visible]) => { if (visible) load() },
  { immediate: true },
)

onUnmounted(() => controller?.abort())
</script>

<template>
  <v-dialog v-model="open" max-width="960" aria-labelledby="compare-title">
    <v-card class="deck-dialog compare-dialog">
      <header class="dialog-header">
        <h2 id="compare-title">Сравнение колод</h2>
        <v-btn variant="text" @click="open = false">Закрыть</v-btn>
      </header>

      <v-progress-linear v-if="loading" indeterminate color="primary" aria-label="Загрузка метрик" />

      <v-card-text v-else-if="error">
        <v-alert type="error" variant="tonal">
          {{ error }}
          <v-btn class="ms-2" variant="text" @click="load">Повторить</v-btn>
        </v-alert>
      </v-card-text>

      <v-card-text v-else-if="columns.length">
        <div class="compare-scroll">
          <v-table density="compact" class="compare-table" aria-label="Сравнение метрик колод">
            <thead>
              <tr>
                <th scope="col">Показатель</th>
                <th v-for="column in columns" :key="column.id" scope="col">
                  <span>{{ column.name || column.id }}</span>
                  <button
                    type="button" class="remove-deck"
                    :aria-label="'Убрать ' + (column.name || column.id) + ' из сравнения'"
                    @click="emit('remove', column.id)"
                  >×</button>
                </th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td>Источник</td>
                <td v-for="column in columns" :key="column.id">{{ sourceLabel(column.source) }}</td>
              </tr>
              <tr>
                <td>Автор</td>
                <td v-for="column in columns" :key="column.id">{{ column.author || '—' }}</td>
              </tr>
              <tr>
                <td>Карт</td>
                <td v-for="column in columns" :key="column.id" class="numeric">{{ format(column.total_cards) }}</td>
              </tr>
              <tr>
                <td>Лайков</td>
                <td v-for="column in columns" :key="column.id" class="numeric">{{ format(column.likes) }}</td>
              </tr>
              <tr>
                <td>Рейтинг</td>
                <td v-for="column in columns" :key="column.id" class="numeric">{{ format(column.rating) }}</td>
              </tr>
              <tr>
                <td>Оценка силы</td>
                <td v-for="column in columns" :key="column.id" class="numeric">{{ format(column.strength) }}</td>
              </tr>
              <tr v-for="row in metricRows" :key="row.key">
                <td>{{ row.label }}</td>
                <td v-for="column in columns" :key="column.id" class="numeric">{{ format(metricValue(column, row.key)) }}</td>
              </tr>
            </tbody>
          </v-table>
        </div>
        <p v-if="!metricRows.length" class="muted">Для выбранных колод ещё нет результатов анализа.</p>
      </v-card-text>
    </v-card>
  </v-dialog>
</template>

<style scoped>
.compare-scroll {
  overflow-x: auto;
}

.compare-table :deep(table) {
  min-width: 560px;
}

.remove-deck {
  appearance: none;
  margin-inline-start: 6px;
  padding: 0 4px;
  border: 0;
  background: none;
  color: var(--muted);
  cursor: pointer;
  font-size: 1rem;
  line-height: 1;
}

.remove-deck:hover {
  color: var(--accent);
}
</style>
