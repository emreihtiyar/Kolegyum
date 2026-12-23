import { ArrowLeft, Check, Copy } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { Link, useParams } from 'react-router'
import { useDebate, useReport, type Debate, type Report } from '../api'
import { CheckRow } from '../debate/RoundView'
import { TeamMark } from '../debate/team'
import { Header } from '../Layout'
import { Markdown } from '../Markdown'
import { SourceLink } from '../SourceLink'
import { Button, buttonClass, Loaded, Section } from '../ui'

export function ReportPage() {
  const { id = '', runId = '' } = useParams()
  const debate = useDebate(id)
  const report = useReport(runId)
  return <Loaded query={debate}>{(d) => <Loaded query={report}>{(r) => <ReportView key={r.id} debate={d} report={r} />}</Loaded>}</Loaded>
}

function ReportView({ debate: d, report: r }: { debate: Debate; report: Report }) {
  const team = d.teams[r.team_idx]!
  const presentation = r.kind === 'presentation'
  const checks = presentation ? d.checks.filter((c) => c.round === r.round && c.team_idx === r.team_idx) : []
  const ready = d.runs.filter((x) => x.status === 'done' && x.kind === r.kind)
  const at = (round: number, idx: number) => ready.find((x) => x.round === round && x.team_idx === idx && x.agent_idx === r.agent_idx)
  const previous = at(r.round - 1, r.team_idx)
  const next = at(r.round + 1, r.team_idx)
  const others = d.teams.flatMap((t) => (t.idx === r.team_idx ? [] : [{ team: t, run: at(r.round, t.idx) }])).filter((x) => x.run)
  const research = presentation ? d.runs.filter((x) => x.kind === 'research' && x.round === r.round && x.team_idx === r.team_idx) : []
  const parent = presentation ? undefined : d.runs.find((x) => x.kind === 'presentation' && x.status === 'done' && x.round === r.round && x.team_idx === r.team_idx)
  const url = (runId: string) => `/munazara/${d.id}/rapor/${runId}`
  const title = presentation ? 'Takım sunumu' : `${r.role} raporu`

  return (
    <>
      <Header
        compact
        title={title}
        back={
          <Link to={d.status === 'running' || d.status === 'error' ? `/munazara/${d.id}/canli` : `/munazara/${d.id}`} aria-label="Münazaraya dön" title="Münazaraya dön" className="grid size-10 shrink-0 place-items-center rounded-full bg-surface-2 hover:bg-surface-3">
            <ArrowLeft size={20} />
          </Link>
        }
      />
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="flex min-w-0 items-center gap-3">
          <TeamMark idx={team.idx} />
          <div className="min-w-0">
            <p className="text-lg font-bold">
              {team.name} · Tur {r.round}
            </p>
            <p className="text-sm text-ink-2">{d.topic}</p>
          </div>
        </div>
        <CopyButton text={r.report} />
      </div>
      <div className="mt-5 flex flex-wrap gap-2">
        {previous && <Go to={url(previous.id)}>Tur {r.round - 1}</Go>}
        {next && <Go to={url(next.id)}>Tur {r.round + 1}</Go>}
        {others.map(({ team: t, run }) => (
          <Go key={t.idx} to={url(run!.id)}>
            {t.name}
          </Go>
        ))}
        {parent && <Go to={url(parent.id)}>Bu rapordan yazılan sunum</Go>}
      </div>

      <div className="mt-8 grid gap-10 lg:grid-cols-[minmax(0,1fr)_320px]">
        <article className="min-w-0 max-w-[72ch] text-[17px]">
          <Markdown text={r.report} checks={checks} />
        </article>
        <aside className="space-y-8">
          <Section title="Rapor bilgileri">
            <dl className="card space-y-3 text-sm">
              <Fact name="Rol">{r.role}</Fact>
              <Fact name="Model">{r.model}</Fact>
              {r.task && <Fact name="Liderin verdiği görev">{r.task}</Fact>}
              <Fact name="Takımın görüşü">{team.side}</Fact>
            </dl>
          </Section>
          {research.length > 0 && (
            <Section title="Dayandığı raporlar">
              <ul className="card space-y-3 text-sm">
                {research.map((x) => (
                  <li key={x.id}>
                    {x.status === 'done' ? (
                      <Link to={url(x.id)} className="font-semibold underline underline-offset-2">
                        {x.role}
                      </Link>
                    ) : (
                      <span className="text-ink-2">{x.role}: hata verdi, raporu yok</span>
                    )}
                  </li>
                ))}
              </ul>
            </Section>
          )}
          {checks.length > 0 && (
            <Section title="Kaynak denetimi">
              <ul className="card space-y-4">
                {checks.map((c) => (
                  <CheckRow key={c.idx} check={c} />
                ))}
              </ul>
            </Section>
          )}
          {r.searches.length > 0 && (
            <Section title="Yapılan aramalar">
              <ul className="card list-disc space-y-1.5 pl-9 text-sm">
                {r.searches.map((s, i) => (
                  <li key={i}>{s}</li>
                ))}
              </ul>
            </Section>
          )}
          {r.tool_calls.length > 0 && (
            <Section title="MCP çağrıları">
              <ul className="card space-y-3 text-sm">
                {r.tool_calls.map((c) => (
                  <li key={c.id} className="min-w-0">
                    <SourceLink url={`mcp://${c.id}`} className="block max-w-full truncate font-medium underline underline-offset-2">
                      {c.server} · {c.tool}
                    </SourceLink>
                    <span className={c.failed ? 'text-danger' : 'text-ink-2'}>{c.failed ? 'Hata verdi' : 'Sonuç alındı'}</span>
                  </li>
                ))}
              </ul>
            </Section>
          )}
          {r.sources.length > 0 && (
            <Section title="Ulaşılan kaynaklar">
              <ul className="card space-y-3 text-sm">
                {r.sources.map((s) => (
                  <li key={s.url} className="min-w-0">
                    <SourceLink url={s.url} className="block truncate font-medium underline underline-offset-2">
                      {s.title || s.url}
                    </SourceLink>
                    <span className="text-ink-2">{s.read ? 'Sayfası okundu' : 'Yalnızca arama sonucunda görüldü'}</span>
                  </li>
                ))}
              </ul>
            </Section>
          )}
        </aside>
      </div>
    </>
  )
}

const Go = ({ to, children }: { to: string; children: ReactNode }) => (
  <Link to={to} className={buttonClass('secondary', 'sm')}>
    {children}
  </Link>
)
const Fact = ({ name, children }: { name: string; children: ReactNode }) => (
  <div>
    <dt className="text-ink-2">{name}</dt>
    <dd className="font-medium break-words">{children}</dd>
  </div>
)

function CopyButton({ text }: { text: string }) {
  const [state, setState] = useState<'idle' | 'copied' | 'failed'>('idle')
  return (
    <Button
      size="sm"
      onClick={async () => {
        // Pano yalnızca https veya localhost üzerinde kullanılabilir.
        const ok = await navigator.clipboard?.writeText(text).then(() => true, () => false)
        setState(ok ? 'copied' : 'failed')
        setTimeout(() => setState('idle'), 2000)
      }}
    >
      {state === 'copied' ? <Check size={16} /> : <Copy size={16} />}
      <span role="status">{{ idle: 'Kopyala', copied: 'Kopyalandı', failed: 'Kopyalanamadı' }[state]}</span>
    </Button>
  )
}
