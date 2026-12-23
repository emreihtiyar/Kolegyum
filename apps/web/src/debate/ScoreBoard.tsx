import type { Debate } from '../api'
import { decimal, percent } from '../format'
import { Badge } from '../ui'
import { TeamMark, teamColor } from './team'

/** Bir turun sonundaki yüzdeler; o tur puanlanmadıysa undefined. */
const percentsOf = (d: Debate, round: number) => d.rounds.find((r) => r.number === round)?.percents ?? undefined

/** Tüm takımların yüzdesi, eşik ve önceki tura göre değişim. Her takım sayısında tek listedir. */
export function ScoreBoard({ debate: d, round }: { debate: Debate; round: number }) {
  // Tur henüz puanlanmadıysa en son bilinen durum gösterilir.
  const shown = [round, round - 1].find((n) => percentsOf(d, n))
  const now = shown ? percentsOf(d, shown) : undefined
  const before = shown ? percentsOf(d, shown - 1) : undefined
  const threshold = d.rounds.find((r) => r.number === shown)?.threshold ?? d.threshold
  const live = round === d.current_round
  return (
    <section className="card">
      <div className="mb-4 flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h2 className="text-lg font-bold">Kazanma yüzdesi</h2>
        <p className="text-sm text-ink-2">
          {now ? (shown === round ? `Tur ${shown} sonucu` : `Tur ${shown} sonucu; bu tur henüz puanlanmadı`) : 'Henüz puan yok. İlk jüri değerlendirmesi bekleniyor.'}
          {' · '}Eşik {percent(threshold)}
        </p>
      </div>
      <ul className="space-y-4">
        {d.teams.map((t) => {
          const value = now?.[t.idx] ?? null
          const old = before?.[t.idx] ?? null
          const out = t.withdrawn_round != null && t.withdrawn_round <= round
          return (
            <li key={t.idx} className="grid grid-cols-[auto_1fr_auto] items-center gap-x-3 gap-y-2">
              <TeamMark idx={t.idx} dim={out} />
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <span className="truncate font-semibold">{t.name}</span>
                  {out && <Badge tone="warning">Çekildi</Badge>}
                  {d.winner === t.idx && !live && <Badge tone="success">Kazandı</Badge>}
                </div>
                <p className="truncate text-sm text-ink-2" title={t.side}>
                  {t.side}
                </p>
              </div>
              <div className="text-right tabular-nums">
                <div className="text-xl font-bold">{out ? '–' : percent(value, 1)}</div>
                {value != null && old != null && !out && (
                  <div className="text-xs text-ink-2">
                    {Math.abs(value - old) < 0.05 ? 'Değişmedi' : `${value > old ? '▲' : '▼'} ${decimal(Math.abs(value - old))} puan`}
                  </div>
                )}
              </div>
              <div className="relative col-span-3 h-2.5 rounded-full bg-surface-3" aria-hidden>
                {value != null && !out && (
                  <div className="h-full rounded-full transition-[width] duration-700" style={{ width: `${value}%`, background: teamColor(t.idx) }} />
                )}
                <div className="absolute -inset-y-1 w-0.5 rounded bg-ink" style={{ left: `${threshold}%` }} title={`Eşik ${percent(threshold)}`} />
              </div>
            </li>
          )
        })}
      </ul>
      <p className="mt-4 text-sm text-ink-2">
        Dikey çizgi kazanma eşiğidir. Yüzdeler jüri puanları arasındaki farktan hesaplanır ve toplamı %100’dür; puanın kendisi değildir.
      </p>
    </section>
  )
}
