import { ChevronRight, Trophy } from 'lucide-react'
import { useState } from 'react'
import { Link, Navigate, useNavigate, useParams } from 'react-router'
import { api, useDebate, useSave, useTools, type Agent, type Debate } from '../api'
import { PercentChart } from '../debate/PercentChart'
import { RoundView } from '../debate/RoundView'
import { ScoreBoard } from '../debate/ScoreBoard'
import { TeamMark, TeamName } from '../debate/team'
import { date, duration, endReasons, modelName, money, percent, statusText } from '../format'
import { Header } from '../Layout'
import { Badge, Button, buttonClass, Confirm, Loaded, Notice, Section } from '../ui'

export function Result() {
  const { id = '' } = useParams()
  return (
    <Loaded query={useDebate(id)}>
      {(d) => (d.status === 'running' || d.status === 'error' ? <Navigate to={`/munazara/${id}/canli`} replace /> : <ResultView debate={d} />)}
    </Loaded>
  )
}

function ResultView({ debate: d }: { debate: Debate }) {
  const [deleting, setDeleting] = useState(false)
  const navigate = useNavigate()
  const remove = useSave(() => api('DELETE', `/debates/${d.id}`), 'debates')
  const winner = d.winner == null ? null : d.teams[d.winner]
  const scored = d.rounds.filter((r) => r.percents)
  const forced = winner && winner.percent != null && winner.percent < d.threshold && d.end_reason !== 'withdrawn'
  return (
    <>
      <Header title="Sonuç" compact />
      <div className="space-y-10">
        <div>
          <h2 className="text-2xl leading-tight font-extrabold tracking-tight break-words md:text-3xl">{d.topic}</h2>
          <p className="mt-2 text-ink-2">
            {statusText(d)} · {date(d.created_at)}
          </p>
          <div className="mt-5 flex flex-wrap gap-3">
            <Link to={`/yeni?munazara=${d.id}`} className={buttonClass('primary')}>
              Aynı kurulumla başlat
            </Link>
            <Button onClick={() => setDeleting(true)}>Sil</Button>
          </div>
        </div>

        {winner ? (
          <section className="card flex flex-col gap-5 sm:flex-row sm:items-center">
            <TeamMark idx={winner.idx} />
            <div className="min-w-0 flex-1">
              <p className="flex items-center gap-2 text-sm font-semibold text-ink-2">
                <Trophy size={16} aria-hidden /> Kazanan
              </p>
              <p className="text-2xl font-extrabold">{winner.name}</p>
              <p className="mt-1">{winner.side}</p>
              <p className="mt-3 text-sm text-ink-2">
                {endReasons[d.end_reason!]}.
                {forced && ` Kazanma eşiği (${percent(d.threshold)}) aşılmadı; karar en yüksek yüzdeye göre verildi.`}
              </p>
            </div>
            {winner.percent != null && <p className="text-5xl font-extrabold tabular-nums">{percent(winner.percent, 1)}</p>}
          </section>
        ) : (
          <Notice tone="neutral">
            <b>Karar verilmeden durduruldu.</b> Kazanan belirlenmedi; o ana kadarki kayıt aşağıda.
          </Notice>
        )}

        {winner && <Reasons debate={d} />}

        {scored.length > 1 && (
          <section className="card">
            <h2 className="mb-4 text-lg font-bold">Turlara göre kazanma yüzdeleri</h2>
            <PercentChart debate={d} rounds={scored} />
          </section>
        )}
        {scored.length > 0 && <ScoreBoard debate={d} round={scored.at(-1)!.number} />}

        <Section title="Turlar">
          <div className="card divide-y divide-line py-1">
            {d.rounds.map((r) => (
              <RoundRow key={r.number} debate={d} round={r.number} />
            ))}
          </div>
        </Section>

        <SetupView debate={d} />

        <Section title="Künye">
          <dl className="card grid gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-4">
            <Fact name="Toplam süre">{d.finished_at ? duration(d.created_at, d.finished_at) : '–'}</Fact>
            <Fact name="Tur sayısı">{d.current_round}</Fact>
            <Fact name="Maliyet">{money(d.cost, d.cost_partial)}</Fact>
            <Fact name="Bitiş nedeni">{d.end_reason ? endReasons[d.end_reason] : '–'}</Fact>
          </dl>
          {d.cost_partial && <p className="mt-2 text-sm text-ink-2">Bazı sağlayıcılar ücret bildirmediği için gerçek maliyet daha yüksek olabilir.</p>}
        </Section>
      </div>
      {deleting && (
        <Confirm title="Münazara silinsin mi?" action="Sil" busy={remove.isPending} error={remove.error} onClose={() => setDeleting(false)} onConfirm={() => remove.mutate(undefined, { onSuccess: () => navigate('/') })}>
          Raporlar, puanlar ve karar kalıcı olarak silinir. Bu işlem geri alınamaz.
        </Confirm>
      )}
    </>
  )
}

const Fact = ({ name, children }: { name: string; children: React.ReactNode }) => (
  <div>
    <dt className="text-sm text-ink-2">{name}</dt>
    <dd className="font-semibold">{children}</dd>
  </div>
)

function Reasons({ debate: d }: { debate: Debate }) {
  const v = d.verdict
  if (!v)
    return (
      <Section title="Neden kazandı?">
        <Notice tone="neutral">Jürinin yazılı açıklaması alınamadı. Puanların ayrıntısı turların içinde.</Notice>
      </Section>
    )
  return (
    <Section title="Neden kazandı?">
      <div className="card space-y-5">
        <p className="text-lg leading-relaxed">{v.why}</p>
        {!!v.decisive?.length && (
          <div>
            <h3 className="font-bold">Belirleyici argümanlar</h3>
            <ul className="mt-2 list-disc space-y-1 pl-5">
              {v.decisive.map((x) => (
                <li key={x}>{x}</li>
              ))}
            </ul>
          </div>
        )}
        {!!v.teams?.length && (
          <div className="grid gap-5 border-t border-line pt-5 md:grid-cols-2">
            {v.teams.map((t) => {
              const team = d.teams[t.team]
              return (
                team && (
                  <div key={t.team}>
                    <TeamName team={team} small />
                    <p className="mt-2">
                      <b>En güçlü noktası:</b> {t.strongest}
                    </p>
                    <p className="mt-1">
                      <b>Eksiği:</b> {t.weaknesses}
                    </p>
                  </div>
                )
              )
            })}
          </div>
        )}
        {v.disagreements && (
          <div className="border-t border-line pt-5">
            <h3 className="font-bold">Jürinin ayrıştığı noktalar</h3>
            <p className="mt-1">{v.disagreements}</p>
          </div>
        )}
      </div>
    </Section>
  )
}

function RoundRow({ debate: d, round }: { debate: Debate; round: number }) {
  const [open, setOpen] = useState(false)
  const r = d.rounds.find((x) => x.number === round)!
  const sources = d.checks.filter((c) => c.round === round).length
  const failed = d.runs.filter((x) => x.round === round && x.status === 'failed').length
  const best = r.percents?.reduce<number>((top, p, i) => ((p ?? -1) > (r.percents![top] ?? -1) ? i : top), 0)
  const left = d.teams.filter((t) => t.withdrawn_round === round).map((t) => t.name)
  return (
    <div>
      <button type="button" aria-expanded={open} onClick={() => setOpen(!open)} className="flex w-full items-center gap-5 py-4 text-left">
        <span className="w-4 text-center text-lg font-bold">{round}</span>
        <span className="min-w-0 flex-1">
          <span className="block font-semibold">
            {best != null ? `${d.teams[best]!.name} ${percent(r.percents![best], 1)} ile önde` : left.length ? 'Rakipler çekildi' : 'Tamamlanmadı'}
          </span>
          <span className="block text-sm text-ink-2">
            {[left.length > 0 && `${left.join(', ')} çekildi`, `${sources} kaynak denetlendi`, failed > 0 && `${failed} iş tamamlanmadı`, money(r.cost)].filter(Boolean).join(' · ')}
          </span>
        </span>
        <ChevronRight size={18} className={`shrink-0 text-ink-3 transition ${open ? 'rotate-90' : ''}`} aria-hidden />
      </button>
      {open && (
        <div className="-mx-5 bg-bg px-5 pt-4 pb-8">
          <RoundView debate={d} round={round} />
        </div>
      )}
    </div>
  )
}

/** Münazaranın başladığı andaki kopya; şablonlar sonradan değişse de burası değişmez. */
function SetupView({ debate: d }: { debate: Debate }) {
  const { setup } = d
  return (
    <Section title="Kullanılan kurulum">
      <div className="card divide-y divide-line py-1">
        {setup.context && (
          <Expand title="Bağlam" hint={`${setup.context.length} karakter`}>
            <p className="whitespace-pre-wrap">{setup.context}</p>
          </Expand>
        )}
        {setup.teams.map((t, i) => (
          <Expand key={i} title={t.name} hint={`${t.template_name} şablonu · ${t.agents?.length} alt agent · ${modelName(t.leader?.model)}`}>
            {[t.leader!, ...(t.agents ?? [])].map((a, j) => (
              <Prompt key={j} agent={a} />
            ))}
          </Expand>
        ))}
        <Expand title="Jüri" hint={setup.jury.map((j) => modelName(j.model)).join(', ')}>
          {setup.jury.map((j, i) => (
            <Prompt key={i} agent={j} />
          ))}
        </Expand>
        <Expand title="Denetçi" hint={`${modelName(setup.auditor.model)} · kabul sınırı ${percent(setup.auditor.accept_limit)}`}>
          <Prompt agent={{ ...setup.auditor, name: 'Denetçi' }} />
        </Expand>
      </div>
    </Section>
  )
}

const Expand = ({ title, hint, children }: { title: string; hint: string; children: React.ReactNode }) => (
  <details className="group py-4">
    <summary className="flex list-none items-center gap-4 [&::-webkit-details-marker]:hidden">
      <span className="min-w-0 flex-1">
        <span className="block font-semibold">{title}</span>
        <span className="block truncate text-sm text-ink-2">{hint}</span>
      </span>
      <ChevronRight size={18} className="shrink-0 text-ink-3 transition group-open:rotate-90" aria-hidden />
    </summary>
    <div className="mt-4 space-y-5">{children}</div>
  </details>
)

function Prompt({ agent }: { agent: Pick<Agent, 'name' | 'model' | 'prompt' | 'mcp'> & { tools?: string[] } }) {
  const tools = useTools().data
  return (
    <div>
      <p className="flex flex-wrap items-center gap-2 font-semibold">
        {agent.name} <Badge>{modelName(agent.model)}</Badge>
        {agent.tools?.map((id) => (
          <Badge key={id} tone="info">
            {tools?.find((t) => t.id === id)?.name ?? id}
          </Badge>
        ))}
        {agent.mcp?.map((s) => (
          <Badge key={s.id} tone="info">
            MCP: {s.name}
          </Badge>
        ))}
      </p>
      <p className="mt-2 rounded-2xl bg-surface-2 p-4 text-sm whitespace-pre-wrap">{agent.prompt}</p>
    </div>
  )
}
