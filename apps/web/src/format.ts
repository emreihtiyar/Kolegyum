import type { DebateItem, EndReason, ModelRef, Step } from './api'

const number = (digits: number) => new Intl.NumberFormat('tr-TR', { maximumFractionDigits: digits })

export const percent = (v: number | null | undefined, digits = 0) => (v == null ? '–' : '%' + number(digits).format(v))
export const decimal = (v: number) => number(1).format(v)

export function money(v: number, partial = false) {
  const digits = v > 0 && v < 0.1 ? 4 : 2
  const text = '$' + new Intl.NumberFormat('tr-TR', { minimumFractionDigits: 2, maximumFractionDigits: digits }).format(v)
  return partial ? `en az ${text}` : text
}

/** Token başına fiyatı, yaygın olan 1 milyon token birimine çevirir. */
export const price = (perToken: number | null) => (perToken == null ? null : money(perToken * 1e6))

export const contextLength = (n: number | null) =>
  n == null ? null : n >= 1_000_000 ? `${number(1).format(n / 1e6)}M bağlam` : `${Math.round(n / 1000)}K bağlam`

const dates = new Intl.DateTimeFormat('tr-TR', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })
export const date = (iso: string) => dates.format(new Date(iso))

export function duration(from: string, to: string | number) {
  const s = Math.max(0, Math.round((new Date(to).getTime() - new Date(from).getTime()) / 1000))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  if (h) return `${h} sa ${m} dk`
  return m ? `${m} dk ${s % 60} sn` : `${s} sn`
}

export const stepNames: Record<Step, string> = {
  research: 'Araştırma',
  presentation: 'Sunum',
  audit: 'Kaynak denetimi',
  jury: 'Jüri',
  decision: 'Karar',
}
export const steps = Object.keys(stepNames) as Step[]

export const endReasons: Record<EndReason, string> = {
  threshold: 'Eşik aşıldı',
  withdrawn: 'Rakipler çekildi',
  stagnation: 'Puanlar değişmedi',
  max_rounds: 'En fazla tura ulaşıldı',
  user: 'Tur sonunda bitirildi',
  stopped: 'Karar verilmeden durduruldu',
}

export function statusText(d: Pick<DebateItem, 'status' | 'stop_requested'>) {
  if (d.status === 'running') return d.stop_requested ? 'Tur sonunda bitecek' : 'Sürüyor'
  return { completed: 'Tamamlandı', stopped: 'Durduruldu', error: 'Hata' }[d.status]
}

export const modelName = (ref: ModelRef | null | undefined) => ref?.model_id ?? 'Model seçilmemiş'

/** Boşluk ve büyük/küçük harf farkını (Türkçe İ/ı dahil) yok sayan arama. */
export const matches = (query: string, ...texts: string[]) => {
  const fold = (s: string) => s.toLocaleLowerCase('tr').replaceAll('ı', 'i')
  const text = fold(texts.join(' '))
  return fold(query).split(/\s+/).every((word) => text.includes(word))
}
