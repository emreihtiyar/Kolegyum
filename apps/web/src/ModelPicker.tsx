import { Check, ChevronDown, TriangleAlert } from 'lucide-react'
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import { useModels, type Model, type ModelKind, type ModelRef } from './api'
import { contextLength, matches, price } from './format'
import { Badge, buttonClass, Dialog, Loaded, useField } from './ui'

const same = (ref: ModelRef | null, m: Model) => ref?.provider_id === m.provider_id && ref.model_id === m.model_id

export function useModel(ref: ModelRef | null) {
  const { data } = useModels()
  return { model: data?.find((m) => same(ref, m)), missing: !!ref && !!data && !data.some((m) => same(ref, m)) }
}

export function ModelPicker({
  value,
  onChange,
  kind,
  empty = 'Model seç',
  label = 'Model seç',
  needsTools,
}: {
  value: ModelRef | null
  onChange: (ref: ModelRef | null) => void
  kind: ModelKind
  /** Model seçilmediğinde yazan metin */
  empty?: string
  label?: string
  needsTools?: boolean
}) {
  const field = useField()
  const [open, setOpen] = useState(false)
  const { model, missing } = useModel(value)
  return (
    <div className="min-w-0">
      <button
        type="button"
        {...field}
        aria-label={`${label}: ${value?.model_id ?? empty}`}
        aria-haspopup="dialog"
        onClick={() => setOpen(true)}
        className="field flex items-center gap-2 text-left hover:bg-surface-3 aria-invalid:ring-2 aria-invalid:ring-danger"
      >
        <span className={`min-w-0 flex-1 truncate ${value ? '' : 'text-ink-2'}`}>{model?.name ?? value?.model_id ?? empty}</span>
        <ChevronDown size={18} className="shrink-0 text-ink-2" aria-hidden />
      </button>
      {missing && <Warning>Bu model veya sağlayıcı artık yok. Başka bir model seç.</Warning>}
      {needsTools && model?.supports_tools === false && <Warning>Bu model araç kullanmayı desteklemiyor; agent’a verilen araçlar ve MCP çalışmaz.</Warning>}
      {open && (
        <Dialog title={label} wide onClose={() => setOpen(false)}>
          <Choices
            kind={kind}
            value={value}
            empty={empty}
            onChoose={(ref) => {
              onChange(ref)
              setOpen(false)
            }}
          />
        </Dialog>
      )}
    </div>
  )
}

const Warning = ({ children }: { children: string }) => (
  <p className="mt-2 flex items-start gap-1.5 text-sm text-warning">
    <TriangleAlert size={16} className="mt-0.5 shrink-0" aria-hidden />
    {children}
  </p>
)

function Choices({ kind, value, empty, onChoose }: { kind: ModelKind; value: ModelRef | null; empty: string; onChoose: (ref: ModelRef | null) => void }) {
  const query = useModels()
  const [search, setSearch] = useState('')
  const groups = useMemo(() => {
    const map = new Map<string, Model[]>()
    for (const m of query.data ?? []) {
      if (m.kind !== kind || !matches(search, m.name, m.model_id, m.provider_name)) continue
      map.set(m.provider_id, [...(map.get(m.provider_id) ?? []), m])
    }
    return [...map.values()]
  }, [query.data, kind, search])

  return (
    <Loaded query={query}>
      {(all) =>
        !all.some((m) => m.kind === kind) ? (
          <div className="space-y-4 py-4">
            <p className="text-ink-2">
              {all.length === 0 ? 'Henüz model yok. Önce bir sağlayıcı ekle.' : kind === 'decision' ? 'Sağlayıcılarında karar modeli yok. Karar API’si sunan bir sağlayıcı ekleyebilir veya LLM kullanabilirsin.' : 'Sağlayıcılarında sohbet modeli yok.'}
            </p>
            <Link to="/saglayicilar" className={buttonClass('primary')}>
              Sağlayıcılara git
            </Link>
          </div>
        ) : (
          <div className="space-y-4">
            <input data-autofocus type="search" value={search} onChange={(e) => setSearch(e.target.value)} placeholder="Model veya sağlayıcı ara" aria-label="Model ara" className="field" />
            {value && (
              <button type="button" onClick={() => onChoose(null)} className="w-full rounded-xl px-3 py-2 text-left font-medium text-ink-2 hover:bg-surface-2">
                Seçimi kaldır{empty !== 'Model seç' && ` (${empty.toLocaleLowerCase('tr')})`}
              </button>
            )}
            {groups.length === 0 && <p className="py-6 text-center text-ink-2">Aramana uyan model yok.</p>}
            {groups.map((models) => (
              <section key={models[0]!.provider_id}>
                <h3 className="px-3 pb-1 text-sm font-semibold text-ink-2">{models[0]!.provider_name}</h3>
                <ul>
                  {models.map((m) => (
                    <li key={m.model_id}>
                      <button
                        type="button"
                        aria-pressed={same(value, m)}
                        onClick={() => onChoose({ provider_id: m.provider_id, model_id: m.model_id })}
                        className="flex w-full items-center gap-3 rounded-xl px-3 py-2.5 text-left hover:bg-surface-2 aria-pressed:bg-surface-2"
                      >
                        <span className="min-w-0 flex-1">
                          <span className="block truncate font-medium">{m.name}</span>
                          <span className="block truncate text-sm text-ink-2">
                            <ModelFacts model={m} />
                          </span>
                        </span>
                        {m.supports_tools && <Badge>Araç desteği</Badge>}
                        {same(value, m) && <Check size={18} className="shrink-0 text-primary" aria-hidden />}
                      </button>
                    </li>
                  ))}
                </ul>
              </section>
            ))}
          </div>
        )
      }
    </Loaded>
  )
}

export function ModelFacts({ model: m }: { model: Model }) {
  const cost = m.price_in != null && m.price_out != null ? `1M token: ${price(m.price_in)} giriş, ${price(m.price_out)} çıkış` : null
  return [m.model_id !== m.name && m.model_id, contextLength(m.context_length), cost].filter(Boolean).join(' · ') || 'Sağlayıcı ayrıntı bildirmiyor'
}
