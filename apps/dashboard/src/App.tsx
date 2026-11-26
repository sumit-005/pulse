import { useEffect, useState } from 'react'
import { Button } from '@pulse/ui'

// Temporary page that proves dashboard -> API wiring works.
// Replaced by real routes and TanStack Query in week 5.
type Health =
  | { state: 'loading' }
  | { state: 'ok'; body: string }
  | { state: 'down'; error: string }

export function App() {
  const [health, setHealth] = useState<Health>({ state: 'loading' })

  const check = async () => {
    setHealth({ state: 'loading' })
    try {
      const res = await fetch('/api/healthz')
      if (!res.ok) throw new Error(`HTTP ${res.status}`)
      setHealth({ state: 'ok', body: (await res.text()).trim() })
    } catch (err) {
      setHealth({ state: 'down', error: err instanceof Error ? err.message : String(err) })
    }
  }

  useEffect(() => {
    void check()
  }, [])

  return (
    <main className="mx-auto max-w-xl p-10 font-sans">
      <h1 className="text-2xl font-semibold">Pulse</h1>
      <p className="mt-1 text-gray-600">Dashboard to API wiring check</p>

      <div className="mt-6 rounded-lg border border-gray-200 p-4">
        {health.state === 'loading' && <p>Checking the API…</p>}
        {health.state === 'ok' && <p className="text-green-700">API is up: {health.body}</p>}
        {health.state === 'down' && (
          <p className="text-red-700">API unreachable ({health.error}). Is the Go server running?</p>
        )}
      </div>

      <Button className="mt-4" onClick={() => void check()}>
        Check again
      </Button>
    </main>
  )
}
