import type { Team } from '../api'

export const teamColor = (idx: number) => `var(--t${idx % 8})`
const letter = (idx: number) => String.fromCharCode(65 + idx)

/** Takımın her ekranda aynı kalan işareti. Renk tek ayırt edici olmasın diye harf de taşır. */
export const TeamMark = ({ idx, small, dim }: { idx: number; small?: boolean; dim?: boolean }) => (
  <span
    aria-hidden
    className={`grid shrink-0 place-items-center font-bold text-ink ${small ? 'size-6 rounded-lg text-xs' : 'size-9 rounded-xl text-base'} ${dim ? 'opacity-50' : ''}`}
    style={{ background: `color-mix(in srgb, ${teamColor(idx)} 24%, transparent)`, boxShadow: `inset 0 0 0 2px ${teamColor(idx)}` }}
  >
    {letter(idx)}
  </span>
)

export const TeamName = ({ team, small }: { team: Team; small?: boolean }) => (
  <span className="flex min-w-0 items-center gap-2.5">
    <TeamMark idx={team.idx} small={small} dim={team.withdrawn_round != null} />
    <span className="min-w-0 truncate font-semibold">{team.name}</span>
  </span>
)
