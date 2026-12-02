export async function getJSON(path, signal) {
  const response = await fetch('/api/v1' + path, { signal })
  const data = await response.json().catch(() => null)
  if (!response.ok || data === null) {
    throw new Error(data?.error?.message || 'Не удалось получить данные от сервера.')
  }
  return data
}
