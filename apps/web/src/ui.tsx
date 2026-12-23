import { Check, ChevronDown, CircleAlert, CircleCheck, Copy, Info, EllipsisVertical, LoaderCircle, X } from 'lucide-react'
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useId,
  useRef,
  useState,
  type ButtonHTMLAttributes,
  type InputHTMLAttributes,
  type ReactNode,
  type SelectHTMLAttributes,
  type TextareaHTMLAttributes,
} from 'react'
import { useBlocker } from 'react-router'

const buttonStyles = {
  primary: 'bg-primary text-on-primary hover:brightness-110',
  secondary: 'bg-surface-2 text-ink hover:bg-surface-3',
  danger: 'bg-danger-soft text-danger hover:brightness-110',
  ghost: 'text-ink-2 hover:bg-surface-2 hover:text-ink',
}
type ButtonStyle = keyof typeof buttonStyles
type Size = 'md' | 'sm'

/** Buton görünümü; bağlantılar da (Link) bunu kullanır. */
export const buttonClass = (style: ButtonStyle = 'secondary', size: Size = 'md') =>
  `inline-flex shrink-0 items-center justify-center gap-2 rounded-full font-semibold transition disabled:cursor-not-allowed disabled:opacity-50 ${
    size === 'md' ? 'min-h-12 px-6 text-base' : 'min-h-9 px-4 text-sm'
  } ${buttonStyles[style]}`

export function Button({
  look,
  size,
  busy,
  className = '',
  children,
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { look?: ButtonStyle; size?: Size; busy?: boolean }) {
  return (
    <button type="button" {...props} disabled={props.disabled || busy} className={`${buttonClass(look, size)} ${className}`}>
      {busy && <Spinner />}
      {children}
    </button>
  )
}

export function IconButton({ label, className = '', ...props }: ButtonHTMLAttributes<HTMLButtonElement> & { label: string }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      {...props}
      className={`grid size-10 shrink-0 place-items-center rounded-full text-ink-2 transition hover:bg-surface-2 hover:text-ink disabled:opacity-40 ${className}`}
    />
  )
}

export const Spinner = ({ size = 16 }: { size?: number }) => <LoaderCircle size={size} className="shrink-0 animate-spin" aria-hidden />

const badgeStyles = {
  neutral: 'bg-surface-2 text-ink-2',
  info: 'bg-secondary-soft text-on-secondary-soft',
  success: 'bg-success-soft text-success',
  warning: 'bg-warning-soft text-warning',
  danger: 'bg-danger-soft text-danger',
}
export type Tone = keyof typeof badgeStyles

export const Badge = ({ tone = 'neutral', children }: { tone?: Tone; children: ReactNode }) => (
  <span className={`inline-flex shrink-0 items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold ${badgeStyles[tone]}`}>
    {children}
  </span>
)

const noticeIcons = { neutral: Info, info: Info, success: CircleCheck, warning: CircleAlert, danger: CircleAlert }

export function Notice({ tone = 'warning', children }: { tone?: Tone; children: ReactNode }) {
  const Icon = noticeIcons[tone]
  return (
    <div role={tone === 'danger' ? 'alert' : undefined} className={`flex gap-3 rounded-2xl px-4 py-3 text-sm ${badgeStyles[tone]}`}>
      <Icon size={18} className="mt-0.5 shrink-0" aria-hidden />
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  )
}

export const ErrorNotice = ({ error }: { error: unknown }) =>
  error ? <Notice tone="danger">{error instanceof Error ? error.message : 'Bir hata oluştu'}</Notice> : null

// ---- Form

const FieldContext = createContext<{ id: string; invalid: boolean; describedBy?: string } | null>(null)

/** Etiket, ipucu ve hata metnini içindeki tek girişe bağlar. */
export function Field({
  label,
  hint,
  error,
  aside,
  required,
  children,
}: {
  label: string
  hint?: ReactNode
  error?: string
  aside?: ReactNode
  required?: boolean
  children: ReactNode
}) {
  const id = useId()
  const note = error ?? hint
  return (
    <div data-error={error ? '' : undefined}>
      <div className="mb-2 flex items-center justify-between gap-3">
        <label htmlFor={id} className="font-semibold">
          {label}
          {required && <span className="text-ink-3"> *</span>}
        </label>
        {aside}
      </div>
      <FieldContext value={{ id, invalid: !!error, describedBy: note ? id + '-note' : undefined }}>{children}</FieldContext>
      {note && (
        <p id={id + '-note'} className={`mt-2 text-sm ${error ? 'text-danger' : 'text-ink-2'}`}>
          {note}
        </p>
      )}
    </div>
  )
}

export function useField() {
  const field = useContext(FieldContext)
  return { id: field?.id, 'aria-invalid': field?.invalid || undefined, 'aria-describedby': field?.describedBy }
}
const invalidRing = 'aria-invalid:ring-2 aria-invalid:ring-danger'

export const Input = (props: InputHTMLAttributes<HTMLInputElement>) => (
  <input {...useField()} {...props} className={`field ${invalidRing} ${props.className ?? ''}`} />
)

export const Textarea = (props: TextareaHTMLAttributes<HTMLTextAreaElement>) => (
  <textarea rows={4} {...useField()} {...props} className={`field resize-y ${invalidRing} ${props.className ?? ''}`} />
)

export const Select = (props: SelectHTMLAttributes<HTMLSelectElement>) => (
  <div className="relative">
    <select {...useField()} {...props} className={`field appearance-none truncate pr-11 ${invalidRing}`} />
    <ChevronDown size={18} className="pointer-events-none absolute top-1/2 right-4 -translate-y-1/2 text-ink-2" aria-hidden />
  </div>
)

/** Yazarken boş kalabilen sayı alanı. Boş veya geçersiz değer 0 olarak iletilir. */
export function NumberInput({ value, onChange, ...props }: Omit<InputHTMLAttributes<HTMLInputElement>, 'value' | 'onChange'> & { value: number; onChange: (v: number) => void }) {
  const [text, setText] = useState(String(value))
  const parsed = Number(text.replace(',', '.')) || 0
  if (parsed !== value) setText(String(value))
  return (
    <Input
      inputMode="decimal"
      {...props}
      value={text}
      onChange={(e) => {
        const next = e.target.value.replace(/[^\d.,]/g, '')
        setText(next)
        onChange(Number(next.replace(',', '.')) || 0)
      }}
    />
  )
}

export function Switch({ checked, onChange, label }: { checked: boolean; onChange: (v: boolean) => void; label: string }) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      onClick={() => onChange(!checked)}
      className={`relative h-7 w-12 shrink-0 rounded-full transition ${checked ? 'bg-primary' : 'bg-surface-3'}`}
    >
      <span className={`absolute top-1 left-1 size-5 rounded-full bg-white transition ${checked ? 'translate-x-5' : ''}`} />
    </button>
  )
}

export const Checkbox = ({ checked, onChange, children }: { checked: boolean; onChange: (v: boolean) => void; children: ReactNode }) => (
  <label className="flex cursor-pointer items-center gap-3 py-1">
    <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} className="size-5 accent-primary" />
    {children}
  </label>
)

/** Doğrulama hatasından sonra ilk hatalı alanı gösterir. */
export const showFirstError = () =>
  requestAnimationFrame(() => document.querySelector('[data-error]')?.scrollIntoView({ block: 'center', behavior: 'smooth' }))

export function CopyButton({ text, label }: { text: string; label?: string }) {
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
      {label && <span className="sr-only">: {label}</span>}
    </Button>
  )
}

// ---- Pencere ve menü

export function Dialog({ title, onClose, wide, children }: { title: string; onClose: () => void; wide?: boolean; children: ReactNode }) {
  const ref = useRef<HTMLDialogElement>(null)
  const id = useId()
  useEffect(() => {
    const dialog = ref.current!
    dialog.showModal()
    // React'in autoFocus'u pencere açılmadan çalıştığı için burada etkisizdir.
    dialog.querySelector<HTMLElement>('[data-autofocus]')?.focus()
    return () => dialog.close()
  }, [])
  return (
    <dialog
      ref={ref}
      aria-labelledby={id}
      onCancel={(e) => {
        e.preventDefault()
        onClose()
      }}
      onMouseDown={(e) => e.target === ref.current && onClose()}
      className={`m-auto max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] overflow-visible bg-transparent text-ink ${wide ? 'max-w-3xl' : 'max-w-lg'}`}
    >
      <div className="flex max-h-[calc(100dvh-2rem)] flex-col rounded-3xl bg-surface shadow-2xl ring-1 ring-line">
        <div className="flex items-center justify-between gap-3 pt-4 pr-3 pl-6">
          <h2 id={id} className="text-xl font-bold">
            {title}
          </h2>
          <IconButton label="Kapat" onClick={onClose}>
            <X size={20} />
          </IconButton>
        </div>
        <div className="min-h-0 overflow-y-auto p-6 pt-3">{children}</div>
      </div>
    </dialog>
  )
}

export function Confirm({
  title,
  action,
  onConfirm,
  onClose,
  busy,
  error,
  children,
}: {
  title: string
  action: string
  onConfirm: () => void
  onClose: () => void
  busy?: boolean
  error?: unknown
  children: ReactNode
}) {
  return (
    <Dialog title={title} onClose={onClose}>
      <div className="space-y-4">
        <div className="text-ink-2">{children}</div>
        <ErrorNotice error={error} />
        <div className="flex flex-wrap justify-end gap-3">
          <Button onClick={onClose}>Vazgeç</Button>
          <Button look="danger" busy={busy} onClick={onConfirm}>
            {action}
          </Button>
        </div>
      </div>
    </Dialog>
  )
}

export type MenuItem = { label: string; onSelect: () => void; danger?: boolean }

export function Menu({ label, items }: { label: string; items: MenuItem[] }) {
  const [open, setOpen] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    root.current?.querySelector<HTMLElement>('[role=menuitem]')?.focus()
    const close = (e: Event) => {
      if (e instanceof KeyboardEvent ? e.key === 'Escape' : !root.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', close)
    document.addEventListener('keydown', close)
    return () => {
      document.removeEventListener('mousedown', close)
      document.removeEventListener('keydown', close)
    }
  }, [open])
  return (
    <div ref={root} className="relative">
      <IconButton label={label} aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}>
        <EllipsisVertical size={20} />
      </IconButton>
      {open && (
        <div role="menu" className="absolute top-full right-0 z-20 mt-1 min-w-48 rounded-2xl bg-surface p-1.5 shadow-xl ring-1 ring-line">
          {items.map((item) => (
            <button
              key={item.label}
              type="button"
              role="menuitem"
              onClick={() => {
                setOpen(false)
                item.onSelect()
              }}
              className={`block w-full rounded-xl px-3 py-2.5 text-left font-medium hover:bg-surface-2 ${item.danger ? 'text-danger' : ''}`}
            >
              {item.label}
            </button>
          ))}
        </div>
      )}
    </div>
  )
}

// ---- Sayfa parçaları

export function Loading() {
  return (
    <div role="status" className="grid place-items-center py-24 text-ink-3">
      <Spinner size={28} />
      <span className="sr-only">Yükleniyor</span>
    </div>
  )
}

/** Sorgunun yükleniyor ve hata durumlarını gösterir; veri gelince içeriği çizer. */
export function Loaded<T>({ query, children }: { query: { data: T | undefined; error: unknown; refetch: () => unknown }; children: (data: T) => ReactNode }) {
  if (query.data !== undefined) return children(query.data)
  if (!query.error) return <Loading />
  return (
    <div className="space-y-4 py-8">
      <ErrorNotice error={query.error} />
      <Button onClick={() => query.refetch()}>Yeniden dene</Button>
    </div>
  )
}

export const Empty = ({ title, children, action }: { title: string; children: ReactNode; action?: ReactNode }) => (
  <div className="card flex flex-col items-center gap-3 px-6 py-14 text-center">
    <h2 className="text-xl font-bold">{title}</h2>
    <p className="max-w-lg text-ink-2">{children}</p>
    {action && <div className="mt-3 flex flex-wrap justify-center gap-3">{action}</div>}
  </div>
)

export const Section = ({ title, aside, children }: { title: string; aside?: ReactNode; children: ReactNode }) => (
  <section>
    <div className="mb-3 flex min-h-9 flex-wrap items-center justify-between gap-x-4 gap-y-2">
      <h2 className="text-xl font-bold">{title}</h2>
      {aside}
    </div>
    {children}
  </section>
)

/** Ayar satırı: solda başlık ve açıklama, sağda kontrol. */
export const Row = ({ title, hint, error, children }: { title: string; hint?: string; error?: string; children: ReactNode }) => (
  <div
    data-error={error ? '' : undefined}
    className="flex flex-col gap-3 border-b border-line py-4 last:border-0 sm:flex-row sm:items-center sm:justify-between sm:gap-6"
  >
    <div className="min-w-0">
      <div className="font-semibold">{title}</div>
      {(error ?? hint) && <p className={`mt-0.5 text-sm ${error ? 'text-danger' : 'text-ink-2'}`}>{error ?? hint}</p>}
    </div>
    <div className="shrink-0 sm:max-w-[50%]">{children}</div>
  </div>
)

/** Formun altında sabit duran işlem çubuğu. */
export const ActionBar = ({ children }: { children: ReactNode }) => (
  <div className="sticky bottom-16 z-10 -mx-4 mt-8 -mb-8 flex flex-wrap items-center justify-end gap-x-3 gap-y-2 border-t border-line bg-bg px-4 py-3 max-md:[&_button]:min-h-10 max-md:[&_button]:px-4 max-md:[&_button]:text-sm md:bottom-0 md:-mx-8 md:px-8">
    {children}
  </div>
)

/** Kaydedilmemiş değişiklik varken sayfadan ayrılmadan önce sorar. */
export function UnsavedGuard({ dirty }: { dirty: boolean }) {
  const blocker = useBlocker(useCallback(() => dirty, [dirty]))
  useEffect(() => {
    if (!dirty) return
    const warn = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])
  if (blocker.state !== 'blocked') return null
  return (
    <Confirm title="Kaydedilmemiş değişiklikler var" action="Kaydetmeden çık" onConfirm={() => blocker.proceed()} onClose={() => blocker.reset()}>
      Şimdi çıkarsan bu sayfadaki değişiklikler kaybolur.
    </Confirm>
  )
}

/** Her saniye güncellenen şimdiki zaman. */
export function useNow(active: boolean) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (!active) return
    const timer = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(timer)
  }, [active])
  return now
}
