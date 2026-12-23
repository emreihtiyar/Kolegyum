import { useQuery } from '@tanstack/react-query'

async function fetchHealth(): Promise<{ status: string }> {
  const res = await fetch('/api/health')
  if (!res.ok) throw new Error(`Sunucu ${res.status} döndürdü`)
  return res.json()
}

/** Dağıtımı doğrulamak için geçici başlangıç sayfası. */
export function Home() {
  const health = useQuery({ queryKey: ['health'], queryFn: fetchHealth })
  const text = health.isPending
    ? 'Kontrol ediliyor…'
    : health.isError
      ? 'Sunucuya veya veritabanına ulaşılamıyor'
      : 'Sunucu ve veritabanı çalışıyor'

  return (
    <main className="grid min-h-dvh place-content-center gap-2 p-6 text-center">
      <h1 className="text-3xl font-semibold">Kolegyum</h1>
      <p role="status">{text}</p>
    </main>
  )
}
