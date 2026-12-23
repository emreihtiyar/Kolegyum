import { ChevronRight, CircleCheck, CircleX, Clock, MessageSquare } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'
import type { Check, Debate, Evaluation, Run, Team } from '../api'
import { SourceLink } from '../SourceLink'
import { checkInfo } from '../Markdown'
import { decimal, modelName, percent } from '../format'
import { Badge, Notice, Section, Spinner, type Tone } from '../ui'
import { TeamMark, TeamName } from './team'

/** Bir turun tüm içeriği: takımların işleri, kaynak denetimi, jüri ve kullanıcı yorumları. */
export function RoundView({ debate: d, round }: { debate: Debate; round: number }) {
  const comments = d.comments.filter((c) => c.round === round)
  const checks = d.checks.filter((c) => c.round === round)
  const evaluations = d.evaluations.filter((e) => e.round === round)
  return (
    <div className="space-y-8">
      {comments.length > 0 && (
        <div className="space-y-2">
          {comments.map((c) => (
            <div key={c.id} className="flex gap-3 rounded-2xl bg-secondary-soft px-4 py-3 text-on-secondary-soft">
              <MessageSquare size={18} className="mt-1 shrink-0" aria-hidden />
              <div className="min-w-0">
                <p className="text-sm font-semibold">Bu turda iletilen yorumun</p>
                <p className="break-words whitespace-pre-wrap">{c.body}</p>
              </div>
            </div>
          ))}
        </div>
      )}
      <Teams debate={d} round={round} />
      {checks.length > 0 && <Audit debate={d} checks={checks} />}
      {evaluations.length > 0 && <JuryScores debate={d} evaluations={evaluations} round={round} />}
    </div>
  )
}

// ---- Takımlar

function teamState(t: Team, runs: Run[], round: number, live: boolean): { text: string; tone: Tone } {
  if (t.withdrawn_round != null && t.withdrawn_round <= round) return { text: 'Çekildi', tone: 'warning' }
  const presentation = runs.find((r) => r.kind === 'presentation')
  if (presentation?.status === 'done') return { text: 'Sunum hazır', tone: 'success' }
  if (!live) return { text: 'Tamamlanmadı', tone: 'neutral' }
  if (presentation?.status === 'running') return { text: 'Sunum yazıyor', tone: 'info' }
  return runs.some((r) => r.kind === 'research') ? { text: 'Araştırıyor', tone: 'info' } : { text: 'Görev dağıtıyor', tone: 'info' }
}

function Teams({ debate: d, round }: { debate: Debate; round: number }) {
  const [selected, setSelected] = useState(0)
  const live = d.status === 'running' && round === d.current_round
  const runsOf = (t: Team) => d.runs.filter((r) => r.round === round && r.team_idx === t.idx)
  const sideBySide = d.teams.length <= 3
  const shown = sideBySide ? d.teams : d.teams.filter((t) => t.idx === selected)
  return (
    <Section title="Takımlar">
      {!sideBySide && (
        <div role="tablist" aria-label="Takım seç" className="mb-4 grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-4">
          {d.teams.map((t) => {
            const state = teamState(t, runsOf(t), round, live)
            return (
              <button
                key={t.idx}
                type="button"
                role="tab"
                aria-selected={t.idx === selected}
                onClick={() => setSelected(t.idx)}
                className="flex items-center gap-3 rounded-2xl bg-surface p-3 text-left ring-ink hover:bg-surface-2 aria-selected:bg-surface-2 aria-selected:ring-2"
              >
                <TeamMark idx={t.idx} dim={t.withdrawn_round != null} />
                <span className="min-w-0">
                  <span className="block truncate font-semibold">{t.name}</span>
                  <span className="block text-sm text-ink-2">{state.text}</span>
                </span>
              </button>
            )
          })}
        </div>
      )}
      <div className={`grid gap-4 ${sideBySide ? (d.teams.length === 3 ? 'lg:grid-cols-3' : 'lg:grid-cols-2') : ''}`}>
        {shown.map((t) => (
          <TeamPanel key={t.idx} team={t} debateId={d.id} runs={runsOf(t)} state={teamState(t, runsOf(t), round, live)} live={live} round={round} />
        ))}
      </div>
    </Section>
  )
}

function TeamPanel({ team: t, debateId, runs, state, live, round }: { team: Team; debateId: string; runs: Run[]; state: { text: string; tone: Tone }; live: boolean; round: number }) {
  const plan = runs.find((r) => r.kind === 'plan')
  const research = runs.filter((r) => r.kind === 'research')
  const presentation = runs.find((r) => r.kind === 'presentation')
  const withdrawnEarlier = t.withdrawn_round != null && t.withdrawn_round < round
  const revised = plan?.plan?.decision === 'revise'
  return (
    <article className="card min-w-0 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2">
        <TeamName team={t} />
        <Badge tone={state.tone}>
          {live && state.tone === 'info' && <Spinner size={12} />}
          {state.text}
        </Badge>
      </div>
      <p className="text-ink-2">{t.side}</p>
      {t.withdrawn_round != null && t.withdrawn_round <= round && (
        <Notice>
          {t.withdrawn_round}. turda çekildi. {t.withdraw_reason} {withdrawnEarlier && 'Önceki turlardaki raporları okunabilir.'}
        </Notice>
      )}
      {plan?.plan && plan.plan.decision !== 'withdraw' && (
        <div className="rounded-2xl bg-surface-2 p-4 text-sm">
          <p className="font-semibold">{revised ? 'Savunmasını değiştirdi' : round > 1 ? 'Görüşünü koruyor' : 'Strateji'}</p>
          {revised && <p className="mt-1">{plan.plan.position}</p>}
          <p className="mt-1 text-ink-2">{revised ? plan.plan.reason : plan.plan.briefing}</p>
        </div>
      )}
      {!withdrawnEarlier && (
        <ul className="divide-y divide-line">
          {plan && plan.status !== 'done' && <RunRow run={plan} debateId={debateId} live={live} title={plan.role} />}
          {research.map((r) => (
            <RunRow key={r.id} run={r} debateId={debateId} live={live} title={r.role} />
          ))}
          {presentation && <RunRow run={presentation} debateId={debateId} live={live} title="Takım sunumu" />}
        </ul>
      )}
      {live && research.some((r) => r.status === 'failed') && <Notice>Takım eksik raporla devam ediyor.</Notice>}
    </article>
  )
}

const runStates = {
  waiting: { text: 'Bekliyor', icon: Clock, className: 'text-ink-3' },
  running: { text: 'Çalışıyor', icon: null, className: 'text-on-secondary-soft' },
  done: { text: 'Tamamlandı', icon: CircleCheck, className: 'text-success' },
  failed: { text: 'Hata verdi', icon: CircleX, className: 'text-danger' },
}

function RunRow({ run, debateId, live, title }: { run: Run; debateId: string; live: boolean; title: string }) {
  const state = runStates[run.status]
  const detail = run.status === 'failed' ? run.error : run.status === 'running' ? run.activity : run.summary
  const content = (
    <>
      <span className={`mt-0.5 shrink-0 ${state.className}`} title={state.text}>
        {state.icon ? <state.icon size={18} aria-hidden /> : live ? <Spinner size={18} /> : <Clock size={18} aria-hidden />}
      </span>
      <span className="min-w-0 flex-1">
        <span className="flex flex-wrap items-baseline gap-x-2">
          <span className="font-semibold">{title}</span>
          <span className={`text-sm ${state.className}`}>{state.text}</span>
        </span>
        {run.task && run.status !== 'done' && <span className="mt-0.5 line-clamp-3 block text-sm text-ink-2">Görev: {run.task}</span>}
        {detail && <span className={`mt-1 line-clamp-3 block text-sm break-words ${run.status === 'failed' ? 'text-danger' : ''}`}>{detail}</span>}
        {(run.source_count > 0 || run.call_count > 0) && (
          <span className="mt-1 block text-xs text-ink-2">
            {[run.source_count > 0 && `${run.source_count} kaynak · ${run.searches.length} arama`, run.call_count > 0 && `${run.call_count} MCP çağrısı`].filter(Boolean).join(' · ')}
          </span>
        )}
      </span>
      {run.status === 'done' && <ChevronRight size={18} className="mt-0.5 shrink-0 text-ink-3" aria-hidden />}
    </>
  )
  return (
    <li>
      {run.status === 'done' && run.kind !== 'plan' ? (
        <Link to={`/munazara/${debateId}/rapor/${run.id}`} className="-mx-2 flex gap-3 rounded-xl px-2 py-3 hover:bg-surface-2">
          {content}
        </Link>
      ) : (
        <div className="flex gap-3 py-3">{content}</div>
      )}
    </li>
  )
}

// ---- Kaynak denetimi

function Audit({ debate: d, checks }: { debate: Debate; checks: Check[] }) {
  return (
    <Section title="Kaynak denetimi">
      <div className="card divide-y divide-line py-1">
        {d.teams.map((team) => {
          const own = checks.filter((c) => c.team_idx === team.idx)
          if (own.length === 0) return null
          return (
            <details key={team.idx} className="group py-4">
              <summary className="flex list-none flex-wrap items-center gap-x-5 gap-y-2 [&::-webkit-details-marker]:hidden">
                <span className="min-w-0 flex-1 basis-40">
                  <TeamName team={team} small />
                </span>
                {(Object.keys(checkInfo) as Check['result'][]).map((result) => {
                  const count = own.filter((c) => c.result === result).length
                  const { text, icon: Icon, className } = checkInfo[result]
                  return (
                    count > 0 && (
                      <span key={result} className="flex items-center gap-1.5 text-sm">
                        <Icon size={16} className={className} aria-hidden /> <b>{count}</b> <span className="text-ink-2">{text.toLocaleLowerCase('tr')}</span>
                      </span>
                    )
                  )
                })}
                <ChevronRight size={18} className="text-ink-3 transition group-open:rotate-90" aria-hidden />
              </summary>
              <ul className="mt-4 space-y-4">
                {own.map((c) => (
                  <CheckRow key={c.idx} check={c} />
                ))}
              </ul>
            </details>
          )
        })}
      </div>
    </Section>
  )
}

export function CheckRow({ check: c }: { check: Check }) {
  const { text, icon: Icon, className } = checkInfo[c.result]
  return (
    <li className="flex gap-3">
      <Icon size={18} className={`mt-0.5 shrink-0 ${className}`} aria-hidden />
      <div className="min-w-0 text-sm">
        <p>{c.claim}</p>
        <SourceLink url={c.url} className="block max-w-full truncate text-ink-2 underline underline-offset-2 hover:text-ink">
          {c.title || c.url}
        </SourceLink>
        <p className="text-ink-2">
          {text}
          {c.probability != null && ` · destekleme olasılığı ${percent(c.probability)}`}
          {c.note && ` · ${c.note}`}
        </p>
      </div>
    </li>
  )
}

// ---- Jüri

const criteria = [
  { key: 'argument', label: 'Argüman', max: 35 },
  { key: 'evidence', label: 'Kanıt', max: 25 },
  { key: 'rebuttal', label: 'Rakibe cevap', max: 25 },
  { key: 'gaps', label: 'Eksikleri giderme', max: 15 },
] as const

function JuryScores({ debate: d, evaluations, round }: { debate: Debate; evaluations: Evaluation[]; round: number }) {
  return (
    <Section title="Jüri değerlendirmesi">
      <p className="mb-4 max-w-3xl text-sm text-ink-2">
        Puan 0-100 arası kalite notudur. Yüzde ise takımların puan farkından hesaplanır; her üyenin yüzdeleri %100 eder ve oylar eşit sayılır.
        {round === 1 && ' İlk turda yalnızca argüman ve kanıt puanlanır, toplam 100’e tamamlanır.'}
      </p>
      <div className="grid gap-4 xl:grid-cols-2">
        {evaluations.map((e) => (
          <JurorCard key={e.juror_idx} debate={d} evaluation={e} round={round} />
        ))}
      </div>
    </Section>
  )
}

function JurorCard({ debate: d, evaluation: e, round }: { debate: Debate; evaluation: Evaluation; round: number }) {
  const juror = d.setup.jury[e.juror_idx]
  if (!juror) return null
  const team = (idx: number) => d.teams.find((t) => t.idx === idx)!
  const written = juror.kind === 'chat'
  return (
    <article className="card min-w-0">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="font-bold">{juror.name}</h3>
        <Badge>{written ? 'LLM' : 'Karar modeli'}</Badge>
        <span className="min-w-0 truncate text-sm text-ink-2">{modelName(juror.model)}</span>
      </div>
      {e.status === 'running' && (
        <p className="mt-4 flex items-center gap-2 text-ink-2">
          <Spinner /> Puanlıyor
        </p>
      )}
      {e.status === 'failed' && (
        <div className="mt-4">
          <Notice tone="danger">Bu üye puanlayamadı ve bu turda oyu sayılmadı. {e.error}</Notice>
        </div>
      )}
      {e.status === 'done' && (
        <>
          <div className="mt-3 overflow-x-auto">
            <table className="w-full text-sm tabular-nums">
              <thead>
                <tr className="text-left align-bottom text-ink-2">
                  <th className="py-2 pr-3 font-medium">Takım</th>
                  {criteria.map((c) => (
                    <th key={c.key} className="py-2 pr-3 text-right font-medium">
                      {c.label}
                      <span className="block text-xs text-ink-3">/{c.max}</span>
                    </th>
                  ))}
                  <th className="py-2 pr-3 text-right font-medium">Puan</th>
                  <th className="py-2 text-right font-medium">Yüzde</th>
                </tr>
              </thead>
              <tbody>
                {e.scores.map((s) => (
                  <tr key={s.team} className="border-t border-line">
                    <td className="max-w-40 py-2.5 pr-3">
                      <TeamName team={team(s.team)} small />
                    </td>
                    {criteria.map((c) => (
                      <td key={c.key} className="py-2.5 pr-3 text-right" title={s[c.key] == null ? '2. turdan itibaren' : undefined}>
                        {s[c.key] == null ? <span className="text-ink-3">–</span> : decimal(s[c.key]!)}
                      </td>
                    ))}
                    <td className="py-2.5 pr-3 text-right font-semibold">{decimal(s.total)}</td>
                    <td className="py-2.5 text-right font-bold">{percent(s.percent)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {round === 1 && <p className="mt-2 text-xs text-ink-2">“–”: 2. turdan itibaren puanlanır.</p>}
          {written ? (
            <details className="group mt-3 border-t border-line pt-3">
              <summary className="flex list-none items-center gap-2 font-semibold [&::-webkit-details-marker]:hidden">
                Yorumlar <ChevronRight size={16} className="text-ink-3 transition group-open:rotate-90" aria-hidden />
              </summary>
              <div className="mt-3 space-y-4 text-sm">
                {e.scores.map((s) => (
                  <div key={s.team}>
                    <TeamName team={team(s.team)} small />
                    <p className="mt-2">
                      <b>Güçlü yönler:</b> {s.strengths || '–'}
                    </p>
                    <p className="mt-1">
                      <b>Eksikler:</b> {s.weaknesses || '–'}
                    </p>
                  </div>
                ))}
              </div>
            </details>
          ) : (
            <p className="mt-3 border-t border-line pt-3 text-sm text-ink-2">Karar modeli yazılı yorum üretmez.</p>
          )}
        </>
      )}
    </article>
  )
}
