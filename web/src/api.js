async function requestJSON(path, options) {
  const response = await fetch('/api/v1' + path, options)
  const data = await response.json().catch(() => null)
  if (!response.ok || data === null) {
    throw new Error(data?.error?.message || 'Не удалось получить данные от сервера.')
  }
  return data
}

export function getJSON(path, signal) {
  return requestJSON(path, { signal })
}

export function postJSON(path, body) {
  return requestJSON(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
}
