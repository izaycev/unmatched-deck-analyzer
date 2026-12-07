<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { getJSON } from './api'

const props = defineProps({
  refreshKey: { type: Number, default: 0 },
})

const stats = ref(null)
const loading = ref(false)
const error = ref('')
let controller

const numberFormat = new Intl.NumberFormat('ru-RU')
const format = (value) => value == null ? '—' : numberFormat.format(value)

const share = (value) => {
  const total = stats.value?.decks || 0
  return total ? Math.round((value / total) * 100) + '% от всех' : ''
}

const cards = computed(() => {
  const s = stats.value
  if (!s) return []
  return [
    { key: 'decks', label: 'Колод всего', value: s.decks },
    { key: 'fan', label: 'Фанатские', value: s.fan_decks, hint: share(s.fan_decks) },
    { key: 'official', label: 'Официальные', value: s.official_decks, hint: share(s.official_decks) },
    {
      key: 'missing',
      label: 'Пропавшие',
      value: s.missing_decks,
      tone: s.missing_decks ? 'warning' : '',
      hint: s.missing_decks ? 'больше нет в источнике' : 'все на месте',
    },
    { key: 'authors', label: 'Авторов', value: s.authors },
    { key: 'cards', label: 'Карт', value: s.cards },
  ]
})

const analyzedPercent = computed(() => {
  const s = stats.value
  return s?.decks ? Math.round((s.analyzed_decks / s.decks) * 100) : 0
})

const splitLabel = computed(() => {
  const s = stats.value
  return s ? 'Фанатские: ' + format(s.fan_decks) + ', официальные: ' + format(s.official_decks) : ''
})

async function load() {
  controller?.abort()
  const request = new AbortController()
  controller = request
  loading.value = true
  error.value = ''
  try {
    const data = await getJSON('/statistics', request.signal)
    if (!request.signal.aborted) stats.value = data
  } catch (err) {
    if (!request.signal.aborted) error.value = err.message
  } finally {
    if (!request.signal.aborted) loading.value = false
  }
}

onMounted(load)
onUnmounted(() => controller?.abort())
watch(() => props.refreshKey, load)
</script>

<template>
  <section class="shell stats">
    <div class="catalog-heading">
      <h1>Статистика</h1>
      <v-btn variant="text" :loading="loading" @click="load">Обновить</v-btn>
    </div>

    <v-alert v-if="error" class="state" type="error" variant="tonal">
      {{ error }}
      <v-btn class="ms-2" variant="text" @click="load">Повторить</v-btn>
    </v-alert>
    <p v-if="!stats && loading" class="state" role="status">Загрузка статистики…</p>

    <template v-if="stats">
      <div class="stats-grid">
        <v-card
          v-for="card in cards" :key="card.key" variant="flat"
          class="stats-card" :class="card.tone"
        >
          <v-card-text>
            <span class="stats-label">{{ card.label }}</span>
            <strong class="stats-value">{{ format(card.value) }}</strong>
            <span v-if="card.hint" class="stats-hint">{{ card.hint }}</span>
          </v-card-text>
        </v-card>
      </div>

      <v-card variant="flat" class="stats-card analysis">
        <v-card-text>
          <div class="stats-row">
            <span class="stats-label">Проанализировано</span>
            <span class="stats-hint">{{ format(stats.analyzed_decks) }} из {{ format(stats.decks) }} · {{ analyzedPercent }}%</span>
          </div>
          <v-progress-linear
            :model-value="analyzedPercent" height="10" color="primary" rounded
            aria-label="Доля проанализированных колод"
          />
          <p v-if="stats.decks > stats.analyzed_decks" class="stats-note">
            Без результатов анализа: {{ format(stats.decks - stats.analyzed_decks) }}.
            Пересчитать можно задачей «Анализ колод».
          </p>
          <p v-else-if="stats.decks" class="stats-note">Все колоды проанализированы.</p>
        </v-card-text>
      </v-card>

      <v-card variant="flat" class="stats-card">
        <v-card-text>
          <div class="stats-row">
            <span class="stats-label">Состав каталога</span>
            <span class="stats-hint">Фанатские и официальные</span>
          </div>
          <div class="stats-split" role="img" :aria-label="splitLabel">
            <span v-if="stats.fan_decks" class="split-fan" :style="{ flexGrow: stats.fan_decks }"></span>
            <span v-if="stats.official_decks" class="split-official" :style="{ flexGrow: stats.official_decks }"></span>
          </div>
          <div class="stats-legend">
            <span><i class="legend-dot split-fan"></i>Фанатские — {{ format(stats.fan_decks) }}</span>
            <span><i class="legend-dot split-official"></i>Официальные — {{ format(stats.official_decks) }}</span>
          </div>
        </v-card-text>
      </v-card>

      <p v-if="!stats.decks" class="state" role="status">
        В базе пока нет колод. Их можно загрузить командами crawl или official.
      </p>
    </template>
  </section>
</template>

<style scoped>
.stats {
  padding-block: clamp(32px, 6vw, 72px);
}

.stats-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(160px, 1fr));
  gap: 14px;
}

.stats-card.v-card {
  border: 1px solid var(--line);
  border-radius: 14px;
  background: #1b201d;
}

.stats-card.warning.v-card {
  border-color: #a5672a;
}

.stats-label {
  display: block;
  color: var(--muted);
  font-size: .9rem;
}

.stats-value {
  display: block;
  margin-block: 4px 2px;
  font-size: clamp(1.8rem, 4vw, 2.5rem);
  font-weight: 700;
  line-height: 1.1;
  font-variant-numeric: tabular-nums;
}

.stats-card.warning .stats-value {
  color: #f0b46a;
}

.stats-hint {
  color: var(--muted);
  font-size: .85rem;
}

.stats-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 10px;
}

.analysis,
.stats > .stats-card:not(.analysis) {
  margin-top: 14px;
}

.stats-note {
  margin: 10px 0 0;
  color: var(--muted);
  font-size: .875rem;
}

.stats-split {
  display: flex;
  height: 10px;
  border-radius: 999px;
  overflow: hidden;
  background: #2a322a;
}

.split-fan {
  background: var(--accent);
}

.split-official {
  background: #6f8f7a;
}

.stats-legend {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 20px;
  margin-top: 10px;
  color: var(--muted);
  font-size: .875rem;
}

.legend-dot {
  display: inline-block;
  width: 9px;
  height: 9px;
  margin-inline-end: 6px;
  border-radius: 50%;
}

@media (max-width: 530px) {
  .stats-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
