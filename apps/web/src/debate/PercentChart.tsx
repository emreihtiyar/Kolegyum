import { useEffect, useRef, useState } from 'react'
import type { Debate, Round } from '../api'
import { percent } from '../format'
import { TeamMark, teamColor } from './team'

const height = 280
const pad = { top: 16, bottom: 30, left: 44 }

/** Puanlanmış en az iki turun kazanma yüzdeleri. Eşik, bir takım çekilince değişebildiği için tur tur çizilir. */
export function PercentChart({ debate: d, rounds }: { debate: Debate; rounds: Round[] }) {
  const box = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(720)
  const [hover, setHover] = useState<number | null>(null)
  useEffect(() => {
    const observer = new ResizeObserver(([entry]) => entry && setWidth(entry.contentRect.width))
    observer.observe(box.current!)
    return () => observer.disconnect()
  }, [])

  const last = rounds.length - 1
  const named = d.teams.length <= 4 && width > 560
  const right = named ? 150 : 20
  const x = (i: number) => pad.left + (i / last) * (width - pad.left - right)
  const y = (v: number) => pad.top + (1 - v / 100) * (height - pad.top - pad.bottom)
  const line = (values: (number | null | undefined)[]) =>
    values.reduce((path, v, i) => (v == null ? path : `${path}${path === '' || values[i - 1] == null ? 'M' : 'L'}${x(i)},${y(v)}`), '')

  // Uçtaki adlar üst üste binmesin diye aralarına en az 18 piksel konur.
  const labels = d.teams
    .flatMap((t) => {
      const v = rounds[last]!.percents![t.idx]
      return v == null ? [] : [{ team: t, value: v, y: y(v) }]
    })
    .sort((a, b) => a.y - b.y)
  labels.forEach((l, i) => (l.y = Math.max(l.y, (labels[i - 1]?.y ?? -99) + 18)))
  const overflow = Math.max(0, (labels.at(-1)?.y ?? 0) - (height - pad.bottom))
  labels.forEach((l) => (l.y -= overflow))

  const active = hover == null ? null : rounds[hover]
  return (
    <figure>
      <div
        ref={box}
        className="relative"
        onPointerMove={(e) => {
          const px = e.clientX - box.current!.getBoundingClientRect().left
          setHover(rounds.reduce((best, _, i) => (Math.abs(x(i) - px) < Math.abs(x(best) - px) ? i : best), 0))
        }}
        onPointerLeave={() => setHover(null)}
      >
        <svg width={width} height={height} role="img" aria-label="Turlara göre kazanma yüzdeleri. Değerler aşağıdaki tabloda." className="block">
          {[0, 25, 50, 75, 100].map((v) => (
            <g key={v}>
              <line x1={pad.left} x2={width - right} y1={y(v)} y2={y(v)} stroke="var(--line)" />
              <text x={pad.left - 8} y={y(v) + 4} textAnchor="end" className="fill-ink-2 text-xs">
                {percent(v)}
              </text>
            </g>
          ))}
          {rounds.map((r, i) => (
            <text key={r.number} x={x(i)} y={height - 8} textAnchor="middle" className="fill-ink-2 text-xs">
              Tur {r.number}
            </text>
          ))}
          {active && <line x1={x(hover!)} x2={x(hover!)} y1={pad.top} y2={height - pad.bottom} stroke="var(--ink-3)" />}
          <path d={line(rounds.map((r) => r.threshold))} fill="none" stroke="var(--ink-2)" strokeWidth={1.5} strokeDasharray="5 5" />
          {d.teams.map((t) => {
            const values = rounds.map((r) => r.percents![t.idx])
            return (
              <g key={t.idx}>
                <path d={line(values)} fill="none" stroke={teamColor(t.idx)} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" />
                {values.map((v, i) => v != null && <circle key={i} cx={x(i)} cy={y(v)} r={hover === i ? 5.5 : 4.5} fill={teamColor(t.idx)} stroke="var(--surface)" strokeWidth={2} />)}
              </g>
            )
          })}
          {named &&
            labels.map((l) => (
              <text key={l.team.idx} x={width - right + 12} y={l.y + 4} className="fill-ink text-[13px] font-semibold">
                {percent(l.value)} {l.team.name.length > 13 ? l.team.name.slice(0, 12) + '…' : l.team.name}
              </text>
            ))}
        </svg>
        {active && (
          <div
            className="pointer-events-none absolute top-2 z-10 rounded-xl bg-surface-2 px-3 py-2 text-sm shadow-lg ring-1 ring-line"
            style={x(hover!) > width / 2 ? { right: width - x(hover!) + 12 } : { left: x(hover!) + 12 }}
          >
            <p className="mb-1 font-semibold">Tur {active.number}</p>
            {d.teams.map((t) => {
              const v = active.percents![t.idx]
              return (
                v != null && (
                  <p key={t.idx} className="flex items-center gap-2 whitespace-nowrap">
                    <i className="h-0.5 w-3 rounded" style={{ background: teamColor(t.idx) }} />
                    <b className="tabular-nums">{percent(v, 1)}</b> <span className="max-w-40 truncate text-ink-2">{t.name}</span>
                  </p>
                )
              )
            })}
            <p className="mt-1 text-ink-2">Eşik {percent(active.threshold)}</p>
          </div>
        )}
      </div>
      <figcaption className="mt-3 flex flex-wrap gap-x-5 gap-y-2 text-sm text-ink-2">
        {d.teams.map((t) => (
          <span key={t.idx} className="flex items-center gap-2">
            <TeamMark idx={t.idx} small /> {t.name}
          </span>
        ))}
        <span className="flex items-center gap-2">
          <i className="w-5 border-t-2 border-dashed border-ink-2" /> Eşik
        </span>
      </figcaption>
      <details className="mt-3 text-sm">
        <summary className="w-fit font-medium text-ink-2 hover:text-ink">Tablo olarak göster</summary>
        <div className="mt-2 overflow-x-auto">
          <table className="w-full min-w-md text-left tabular-nums">
            <thead className="text-ink-2">
              <tr>
                <th className="py-1.5 pr-4 font-medium">Takım</th>
                {rounds.map((r) => (
                  <th key={r.number} className="py-1.5 pr-4 font-medium">
                    Tur {r.number}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {d.teams.map((t) => (
                <tr key={t.idx} className="border-t border-line">
                  <td className="py-1.5 pr-4">{t.name}</td>
                  {rounds.map((r) => (
                    <td key={r.number} className="py-1.5 pr-4">
                      {percent(r.percents![t.idx], 1)}
                    </td>
                  ))}
                </tr>
              ))}
              <tr className="border-t border-line text-ink-2">
                <td className="py-1.5 pr-4">Eşik</td>
                {rounds.map((r) => (
                  <td key={r.number} className="py-1.5 pr-4">
                    {percent(r.threshold)}
                  </td>
                ))}
              </tr>
            </tbody>
          </table>
        </div>
      </details>
    </figure>
  )
}
