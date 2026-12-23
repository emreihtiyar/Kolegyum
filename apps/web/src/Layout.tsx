import { Bookmark, Folder, List, Monitor, Moon, Plug, Scale, Search, Server, SlidersHorizontal, Sparkles, Sun, type LucideIcon } from 'lucide-react'
import { useEffect, useState, type ReactNode } from 'react'
import { Link, NavLink, Outlet, ScrollRestoration } from 'react-router'
import { useDebates } from './api'

const nav: { to: string; label: string; short: string; icon: LucideIcon }[] = [
  { to: '/', label: 'Münazaralar', short: 'Münazara', icon: List },
  { to: '/munazara-sablonlari', label: 'Münazara Şablonları', short: 'Şablon', icon: Bookmark },
  { to: '/takim-sablonlari', label: 'Takım Şablonları', short: 'Takım', icon: Folder },
  { to: '/juri', label: 'Jüri ve Denetçi', short: 'Jüri', icon: Scale },
  { to: '/saglayicilar', label: 'Sağlayıcılar', short: 'Sağlayıcı', icon: Server },
  { to: '/mcp', label: 'MCP ve Araçlar', short: 'Araçlar', icon: Plug },
  { to: '/ayarlar', label: 'Ayarlar', short: 'Ayarlar', icon: SlidersHorizontal },
]

export function Layout() {
  const running = useDebates().data?.filter((d) => d.status === 'running').length ?? 0
  return (
    <div className="md:pl-[92px]">
      <nav
        aria-label="Ana menü"
        className="fixed inset-x-0 bottom-0 z-20 flex h-16 border-t border-line bg-bg md:inset-y-0 md:right-auto md:h-auto md:w-[92px] md:flex-col md:gap-3 md:overflow-y-auto md:border-t-0 md:border-r md:py-5"
      >
        <Link to="/" aria-label="Kolegyum ana sayfa" className="mx-auto mb-3 hidden md:block">
          <img src="/icon.svg" alt="" className="size-10" />
        </Link>
        {nav.map(({ to, label, short, icon: Icon }) => (
          <NavLink
            key={to}
            to={to}
            end={to === '/'}
            className="group flex min-w-0 flex-1 flex-col items-center justify-center gap-1 px-0.5 text-center md:px-1 text-[11px] leading-tight font-medium text-ink-2 md:flex-none aria-[current=page]:font-bold aria-[current=page]:text-ink"
          >
            <span className="relative grid h-7 w-11 place-items-center rounded-full transition group-hover:bg-surface-2 group-aria-[current=page]:bg-surface-2 group-aria-[current=page]:text-primary md:h-9 md:w-14">
              <Icon size={19} aria-hidden />
              {to === '/' && running > 0 && (
                <span className="absolute -top-1 right-0 grid min-w-4.5 place-items-center rounded-full bg-primary px-1 text-[10px] leading-4.5 font-bold text-on-primary" aria-label={`${running} süren münazara`}>
                  {running}
                </span>
              )}
            </span>
            <span className="max-w-full truncate md:hidden">{short}</span>
            <span className="hidden md:block">{label}</span>
          </NavLink>
        ))}
        <ThemeButton />
      </nav>
      <main className="mx-auto min-h-dvh max-w-[1240px] px-4 pt-5 pb-24 md:px-8 md:pb-8">
        <Outlet />
      </main>
      <ScrollRestoration />
    </div>
  )
}

const themes = {
  system: { label: 'Tema: sistem', icon: Monitor, next: 'light' },
  light: { label: 'Tema: açık', icon: Sun, next: 'dark' },
  dark: { label: 'Tema: koyu', icon: Moon, next: 'system' },
} as const
type Theme = keyof typeof themes

function ThemeButton() {
  const [theme, setTheme] = useState<Theme>(() => (localStorage.getItem('theme') as Theme | null) ?? 'system')
  useEffect(() => {
    if (theme === 'system') {
      delete document.documentElement.dataset.theme
      localStorage.removeItem('theme')
    } else {
      document.documentElement.dataset.theme = theme
      localStorage.setItem('theme', theme)
    }
  }, [theme])
  const { label, icon: Icon, next } = themes[theme]
  return (
    <button
      type="button"
      title={label}
      aria-label={label + '. Değiştir'}
      onClick={() => setTheme(next)}
      className="mx-auto mt-auto hidden size-10 place-items-center rounded-full text-ink-2 hover:bg-surface-2 hover:text-ink md:grid"
    >
      <Icon size={19} />
    </button>
  )
}

const round = 'grid size-11 shrink-0 place-items-center rounded-full bg-surface-2 text-ink transition hover:bg-surface-3'

/** Sayfa başlığı. Arama ve yeni münazara her ekrandan erişilebilir kalır. */
export function Header({ title, compact, back, children }: { title: string; compact?: boolean; back?: ReactNode; children?: ReactNode }) {
  useEffect(() => {
    document.title = `${title} · Kolegyum`
  }, [title])
  return (
    <header className="mb-6 flex items-center gap-3">
      {back}
      <h1 className={`min-w-0 flex-1 truncate ${compact ? 'text-xl font-bold' : 'text-3xl font-extrabold tracking-tight md:text-4xl'}`}>{title}</h1>
      {children}
      <Link to="/?ara" aria-label="Münazara ara" title="Münazara ara" className={round}>
        <Search size={18} />
      </Link>
      <Link to="/yeni" aria-label="Yeni münazara" title="Yeni münazara" className={round}>
        <Sparkles size={18} />
      </Link>
    </header>
  )
}
