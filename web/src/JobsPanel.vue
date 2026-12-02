<script setup>
import { onUnmounted, ref, watch } from 'vue'
import { getJSON, postJSON } from './api'

const emit = defineEmits(['completed'])
const types = { crawl: 'Сбор колод', analyze: 'Анализ колод' }
const statuses = {
  queued: { label: 'В очереди', color: 'warning' },
  running: { label: 'В работе', color: 'info' },
  succeeded: { label: 'Готово', color: 'success' },
  failed: { label: 'Ошибка', color: 'error' },
}
const dateFormat = new Intl.DateTimeFormat('ru-RU', { dateStyle: 'short', timeStyle: 'short' })

const open = ref(false)
const jobs = ref([])
const loading = ref(false)
const loaded = ref(false)
const starting = ref('')
const startError = ref('')
const listError = ref('')
let timer
let request

function isActive(job) {
  return job.status === 'queued' || job.status === 'running'
}

function stopPolling() {
  clearTimeout(timer)
  request?.abort()
  loading.value = false
}

async function refreshJobs() {
  stopPolling()
  const controller = new AbortController()
  request = controller
  loading.value = true
  try {
    const { items } = await getJSON('/jobs', controller.signal)
    if (controller.signal.aborted) return
    const completed = new Set(jobs.value.filter((job) => job.status === 'succeeded').map((job) => job.id))
    if (loaded.value && items.some((job) => job.status === 'succeeded' && !completed.has(job.id))) {
      emit('completed')
    }
    jobs.value = items
    loaded.value = true
    listError.value = ''
  } catch (error) {
    if (!controller.signal.aborted) listError.value = error.message
  } finally {
    if (!controller.signal.aborted) {
      loading.value = false
      timer = setTimeout(refreshJobs, jobs.value.some(isActive) ? 2000 : 10000)
    }
  }
}

async function startJob(type) {
  starting.value = type
  startError.value = ''
  try {
    await postJSON('/jobs', { type })
  } catch (error) {
    startError.value = error.message
  } finally {
    starting.value = ''
    if (open.value) refreshJobs()
  }
}

watch(open, (visible) => {
  if (visible) refreshJobs()
  else stopPolling()
})

onUnmounted(stopPolling)
</script>

<template>
  <v-dialog v-model="open" max-width="720" aria-labelledby="jobs-title">
    <template #activator="{ props }">
      <v-btn class="jobs-button" color="primary" variant="tonal" v-bind="props">Задачи</v-btn>
    </template>

    <v-card class="deck-dialog">
      <header class="dialog-header">
        <h2 id="jobs-title">Задачи</h2>
        <v-btn variant="text" @click="open = false">Закрыть</v-btn>
      </header>

      <v-card-text>
        <div class="job-actions">
          <v-btn
            v-for="(label, type) in types"
            :key="type"
            color="primary"
            :loading="starting === type"
            :disabled="!loaded || !!starting || jobs.some((job) => job.type === type && isActive(job))"
            @click="startJob(type)"
          >
            {{ label }}
          </v-btn>
          <v-btn variant="text" :disabled="loading" @click="refreshJobs">Обновить</v-btn>
        </div>

        <v-alert v-if="startError" class="job-alert" type="error" variant="tonal">{{ startError }}</v-alert>
        <v-alert v-if="listError" class="job-alert" type="error" variant="tonal">{{ listError }}</v-alert>
        <p v-else-if="!loaded" class="muted" role="status">Загрузка задач…</p>
        <p v-else-if="!jobs.length" class="muted">Задач пока нет.</p>

        <ul v-if="jobs.length" class="job-list" aria-label="Последние задачи">
          <li v-for="job in jobs" :key="job.id" class="job-row">
            <div class="job-heading">
              <strong>{{ types[job.type] || job.type }}</strong>
              <v-chip size="small" variant="tonal" :color="statuses[job.status]?.color">
                {{ statuses[job.status]?.label || job.status }}
              </v-chip>
            </div>
            <div class="muted">
              <time :datetime="job.created_at">{{ dateFormat.format(new Date(job.created_at)) }}</time>
              <span v-if="job.attempts"> · Попыток: {{ job.attempts }}</span>
            </div>
            <p v-if="job.error" class="job-error">{{ job.error }}</p>
          </li>
        </ul>
      </v-card-text>
    </v-card>
  </v-dialog>
</template>

<style scoped>
.jobs-button {
  margin-inline-start: auto;
}

.job-actions,
.job-heading {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.job-actions,
.job-alert {
  margin-bottom: 12px;
}

.job-list {
  margin: 0;
  padding: 0;
  list-style: none;
}

.job-row {
  border-top: 1px solid var(--line);
  padding-block: 12px;
}

.job-error {
  margin-block: 4px 0;
  color: rgb(var(--v-theme-error));
}
</style>
