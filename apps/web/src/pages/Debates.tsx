import { ChevronRight, Search } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import { api, useDebates, useProviders, useSave, useStats, type DebateItem } from '../api'
import { TeamMark } from '../debate/team'
import { date, decimal, endReasons, matches, money, percent, statusText, stepNames } from '../format'
import { Header } from '../Layout'
import { Badge, buttonClass, Confirm, Empty, Loaded, Menu, Section, type Tone } from '../ui'

const filters = [
  { key: 'all', label: 'Tümü', test: () => true },
  { key: 'running', label: 'Sürenler', test: (d: DebateItem) => d.status === 'running' },
  { key: 'completed', label: 'Tamamlananlar', test: (d: DebateItem) => d.status === 'completed' },
  { key: 'stopped', label: 'Durdurulanlar', test: (d: DebateItem) => d.status === 'stopped' || d.status === 'error' },
] as const

export function Debates() {
  const query = useDebates()
  const providers = useProviders()
  const [params, setParams] = useSearchParams()
  const [filter, setFilter] = useState<(typeof filters)[number]>(filters[0])
  const [deleting, setDeleting] = useState<DebateItem | null>(null)
  const remove = useSave((id: string) => api('DELETE', `/debates/${id}`), 'debates')
  const search = params.get('ara')

  return (
    <>
      <Header title="Münazaralar" />
      <Loaded query={query}>
        {(all) => {
          if (all.length === 0) return <FirstUse hasProvider={!providers.data || providers.data.length > 0} />
          const list = all.filter((d) => filter.test(d) && matches(search ?? '', d.topic))
          const failed = list.filter((d) => d.status === 'error')
          const active = list.filter((d) => d.status === 'running')
          const past = list.filter((d) => d.status === 'completed' || d.status === 'stopped')
          return (
            <div className="space-y-8">
              <div className="flex flex-wrap gap-2">
                {filters.map((f) => (
                  <button
                    key={f.key}
                    type="button"
                    aria-pressed={f === filter}
                    onClick={() => setFilter(f)}
                    className="min-h-10 rounded-full bg-surface-2 px-4 font-medium hover:bg-surface-3 aria-pressed:bg-ink aria-pressed:text-bg"
                  >
                    {f.label}
                  </button>
                ))}
              </div>
              {search !== null && (
                <label className="relative block">
                  <Search size={18} className="absolute top-1/2 left-4 -translate-y-1/2 text-ink-2" aria-hidden />
                  <input
                    autoFocus
                    type="search"
                    aria-label="Konuya göre ara"
                    placeholder="Konuya göre ara"
                    value={search}
                    onChange={(e) => setParams({ ara: e.target.value }, { replace: true })}
                    className="field pl-11"
                  />
                </label>
              )}
              <StatCards />
              {failed.length > 0 && <DebateList title="Müdahale bekleyenler" items={failed} onDelete={setDeleting} />}
              {active.length > 0 && <DebateList title="Süren münazaralar" items={active} onDelete={setDeleting} />}
              {past.length > 0 && <DebateList title="Geçmiş münazaralar" items={past} onDelete={setDeleting} />}
              {list.length === 0 && <p className="py-12 text-center text-ink-2">Bu filtreye uyan münazara yok.</p>}
            </div>
          )
        }}
      </Loaded>
      {deleting && (
        <Confirm
          title="Münazara silinsin mi?"
          action="Sil"
          busy={remove.isPending}
          error={remove.error}
          onClose={() => setDeleting(null)}
          onConfirm={() => remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}
        >
          “{deleting.topic}” bütün raporları ve puanlarıyla kalıcı olarak silinir.
          {deleting.status === 'running' && ' Süren çalışma da durdurulur.'}
        </Confirm>
      )}
    </>
  )
}

function FirstUse({ hasProvider }: { hasProvider: boolean }) {
  return hasProvider ? (
    <Empty
      title="İlk münazaranı başlat"
      action={
        <Link to="/yeni" className={buttonClass('primary')}>
          Yeni münazara
        </Link>
      }
    >
      Bir konu yaz. Yapay zeka takımları farklı görüşleri araştırıp savunur, jüri puanlar ve bir takım yeterince öne geçince gerekçeli karar çıkar.
    </Empty>
  ) : (
    <Empty
      title="Önce bir sağlayıcı ekle"
      action={
        <Link to="/saglayicilar" className={buttonClass('primary')}>
          Sağlayıcı ekle
        </Link>
      }
    >
      Kolegyum bir konuyu yapay zeka takımlarına tartıştırır ve jüriye puanlatır. Takımların ve jürinin çalışması için OpenRouter gibi bir model sağlayıcısı gerekir.
    </Empty>
  )
}

function StatCards() {
  const { data: s } = useStats()
  if (!s) return null
  const most = s.models.find((m) => m.won > 0)
  // Tek münazarada oynayan model oranı yanıltır; en az iki takımda oynamış olanlar sayılır.
  const best = s.models.filter((m) => m.played >= 2 && m.won > 0).sort((a, b) => b.won / b.played - a.won / a.played)[0]
  const short = (id: string) => id.split('/').pop()!
  return (
    <dl className="grid grid-cols-2 gap-3 lg:grid-cols-5">
      <Stat name="Aktif münazara" value={s.active} />
      <Stat name="Toplam maliyet" value={money(s.cost)} note={s.cost_partial ? 'Bazı ücretler bilinmiyor' : undefined} />
      <Stat name="Ortalama tur" value={s.avg_rounds ? decimal(s.avg_rounds) : '–'} />
      <Stat name="En çok kazanan model" value={most ? short(most.model_id) : '–'} note={most && `${most.won} kez kazandı`} />
      <Stat name="En yüksek başarı oranı" value={best ? short(best.model_id) : '–'} note={best ? `${percent((best.won / best.played) * 100)}, ${best.played} takımda` : undefined} />
    </dl>
  )
}

const Stat = ({ name, value, note }: { name: string; value: ReactNode; note?: string }) => (
  <div className="card flex min-w-0 flex-col justify-between gap-3 p-4">
    <dt className="text-sm text-ink-2">{name}</dt>
    <dd className="min-w-0">
      <span className="block truncate text-2xl font-bold" title={typeof value === 'string' ? value : undefined}>
        {value}
      </span>
      {note && <span className="text-xs text-ink-2">{note}</span>}
    </dd>
  </div>
)

const tones: Record<DebateItem['status'], Tone> = { running: 'info', completed: 'success', stopped: 'neutral', error: 'danger' }

function DebateList({ title, items, onDelete }: { title: string; items: DebateItem[]; onDelete: (d: DebateItem) => void }) {
  const navigate = useNavigate()
  return (
    <Section title={title}>
      <ul className="divide-y divide-line">
        {items.map((d) => (
          <li key={d.id} className="relative flex items-center gap-2 py-4">
            <div className="min-w-0 flex-1">
              <Link to={`/munazara/${d.id}${d.status === 'running' || d.status === 'error' ? '/canli' : ''}`} className="line-clamp-2 text-lg font-semibold after:absolute after:inset-0">
                {d.topic}
              </Link>
              <p className="mt-1 text-sm text-ink-2">{summary(d)}</p>
              <ul className="mt-2.5 flex flex-wrap gap-x-4 gap-y-1.5 text-sm">
                {d.teams.map((t) => (
                  <li key={t.idx} className="flex max-w-full min-w-0 items-center gap-2" title={t.side}>
                    <TeamMark idx={t.idx} small dim={t.withdrawn_round != null} />
                    <span className={`truncate ${d.winner === t.idx ? 'font-bold' : 'text-ink-2'}`}>{t.name}</span>
                    {t.percent != null && <span className="font-semibold tabular-nums">{percent(t.percent)}</span>}
                  </li>
                ))}
              </ul>
            </div>
            <Badge tone={d.stop_requested && d.status === 'running' ? 'warning' : tones[d.status]}>{statusText(d)}</Badge>
            <div className="relative z-[1]">
              <Menu
                label={`İşlemler: ${d.topic}`}
                items={[
                  { label: 'Aynı kurulumla başlat', onSelect: () => navigate(`/yeni?munazara=${d.id}`) },
                  { label: 'Sil', danger: true, onSelect: () => onDelete(d) },
                ]}
              />
            </div>
            <ChevronRight size={18} className="hidden shrink-0 text-ink-3 sm:block" aria-hidden />
          </li>
        ))}
      </ul>
    </Section>
  )
}

function summary(d: DebateItem) {
  const parts = [date(d.created_at)]
  if (d.status === 'running') parts.push(`Tur ${d.current_round}, ${stepNames[d.step].toLocaleLowerCase('tr')}`)
  else parts.push(`${d.current_round} tur`)
  if (d.winner != null) parts.push(`${d.teams[d.winner]?.name} kazandı`)
  if (d.end_reason && d.status === 'completed') parts.push(endReasons[d.end_reason].toLocaleLowerCase('tr'))
  if (d.cost > 0) parts.push(money(d.cost, d.cost_partial))
  return parts.join(' · ')
}
