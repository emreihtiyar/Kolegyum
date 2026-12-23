import { useQuery } from '@tanstack/react-query'
import { Plus, RefreshCw, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { api, fieldErrors, useMeta, useModels, useProviders, useSave, type ModelKind, type Provider } from '../api'
import { date, matches } from '../format'
import { Header } from '../Layout'
import { ModelFacts } from '../ModelPicker'
import { Badge, Button, Confirm, Dialog, Empty, ErrorNotice, Field, IconButton, Input, Loaded, Menu, Notice, Select, type Tone } from '../ui'

const kinds: Record<Provider['kind'], string> = { chat: 'Sohbet', decision: 'Karar (Decision API)', both: 'Sohbet ve karar' }
const statuses: Record<Provider['status'], { text: string; tone: Tone }> = {
  unknown: { text: 'Denenmedi', tone: 'neutral' },
  ok: { text: 'Bağlı', tone: 'success' },
  bad_token: { text: 'Hatalı token', tone: 'danger' },
  unreachable: { text: 'Ulaşılamıyor', tone: 'danger' },
  unsupported: { text: 'Desteklenmeyen API', tone: 'warning' },
}

export function Providers() {
  const query = useProviders()
  const meta = useMeta()
  const [editing, setEditing] = useState<Provider | 'new' | null>(null)
  const [showing, setShowing] = useState<string | null>(null)
  const [deleting, setDeleting] = useState<Provider | null>(null)
  const [search, setSearch] = useState('')
  const shown = query.data?.find((p) => p.id === showing)
  return (
    <>
      <Header title="Sağlayıcılar" />
      <div className="space-y-6">
        {meta.data?.encryption_ready === false && (
          <Notice>
            Sunucuda <code>ENCRYPTION_KEY</code> tanımlı olmadığı için token kaydedilemez. Ortam değişkenlerine en az 32 karakterlik bir anahtar ekleyip uygulamayı yeniden dağıt.
          </Notice>
        )}
        <Loaded query={query}>
          {(list) =>
            list.length === 0 ? (
              <Empty
                title="Sağlayıcı ekle"
                action={
                  <Button look="primary" onClick={() => setEditing('new')}>
                    Sağlayıcı ekle
                  </Button>
                }
              >
                Agent’lar ve jüri, burada eklediğin sağlayıcıların modelleriyle çalışır. OpenRouter veya OpenAI uyumlu herhangi bir adres kullanabilirsin.
              </Empty>
            ) : (
              <>
                <div className="flex flex-wrap gap-3">
                  <input type="search" aria-label="Sağlayıcı ara" placeholder="Sağlayıcı ara" value={search} onChange={(e) => setSearch(e.target.value)} className="field min-w-0 flex-1 basis-60" />
                  <Button look="primary" onClick={() => setEditing('new')}>
                    <Plus size={18} /> Sağlayıcı ekle
                  </Button>
                </div>
                <ul className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
                  {list
                    .filter((p) => matches(search, p.name, p.base_url))
                    .map((p) => (
                      <ProviderCard key={p.id} provider={p} onEdit={() => setEditing(p)} onModels={() => setShowing(p.id)} onDelete={() => setDeleting(p)} />
                    ))}
                </ul>
              </>
            )
          }
        </Loaded>
        <p className="text-sm text-ink-2">Uygulama sunucuda çalışır: “localhost” yazarsan bilgisayarın değil, sunucunun kendisi aranır.</p>
      </div>
      {editing && <ProviderDialog provider={editing === 'new' ? null : editing} onClose={() => setEditing(null)} />}
      {shown && <ModelsDialog provider={shown} onClose={() => setShowing(null)} />}
      {deleting && <DeleteDialog provider={deleting} onClose={() => setDeleting(null)} />}
    </>
  )
}

function ProviderCard({ provider: p, onEdit, onModels, onDelete }: { provider: Provider; onEdit: () => void; onModels: () => void; onDelete: () => void }) {
  const refresh = useSave(() => api('POST', `/providers/${p.id}/refresh`), 'providers', 'models')
  const status = statuses[p.status]
  return (
    <li className="card flex min-w-0 flex-col gap-4">
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <h2 className="truncate text-lg font-bold">{p.name}</h2>
          <p className="truncate text-sm text-ink-2" title={p.base_url}>
            {p.base_url}
          </p>
        </div>
        <Badge tone={status.tone}>{status.text}</Badge>
        <Menu
          label={`İşlemler: ${p.name}`}
          items={[
            { label: 'Düzenle', onSelect: onEdit },
            { label: 'Sil', danger: true, onSelect: onDelete },
          ]}
        />
      </div>
      {p.status_message && <p className="text-sm text-danger">{p.status_message}</p>}
      <dl className="space-y-1 text-sm">
        {[
          ['Tür', kinds[p.kind]],
          ['Token', p.token_hint || 'Yok'],
          ['Modeller', p.model_count],
          ['Son yenilenme', p.models_refreshed_at ? date(p.models_refreshed_at) : 'Henüz alınmadı'],
        ].map(([name, value]) => (
          <div key={name} className="flex justify-between gap-4">
            <dt className="text-ink-2">{name}</dt>
            <dd className="font-medium">{value}</dd>
          </div>
        ))}
      </dl>
      <ErrorNotice error={refresh.error} />
      <div className="mt-auto flex flex-wrap gap-2">
        <Button size="sm" onClick={onModels}>
          Modelleri gör
        </Button>
        <Button size="sm" busy={refresh.isPending} onClick={() => refresh.mutate()}>
          {!refresh.isPending && <RefreshCw size={15} />} Modelleri yenile
        </Button>
      </div>
    </li>
  )
}

type TestResult = { status: Provider['status']; message: string; model_count: number }

function ProviderDialog({ provider: p, onClose }: { provider: Provider | null; onClose: () => void }) {
  const [form, setForm] = useState({ name: p?.name ?? '', base_url: p?.base_url ?? '', kind: p?.kind ?? ('chat' as Provider['kind']) })
  // null: kayıtlı token korunur
  const [token, setToken] = useState<string | null>(p?.token_hint ? null : '')
  const body = { ...form, token }
  const save = useSave(() => (p ? api<Provider>('PUT', `/providers/${p.id}`, body) : api<Provider>('POST', '/providers', body)), 'providers', 'models')
  const test = useSave(() => api<TestResult>('POST', '/providers/test', { ...body, id: p?.id ?? '' }))
  const errors = { ...fieldErrors(test.error), ...fieldErrors(save.error) }
  const set = (change: Partial<typeof form>) => {
    setForm({ ...form, ...change })
    test.reset()
  }
  return (
    <Dialog title={p ? 'Sağlayıcıyı düzenle' : 'Sağlayıcı ekle'} onClose={onClose}>
      <form
        className="space-y-5"
        autoComplete="off"
        onSubmit={(e) => {
          e.preventDefault()
          save.mutate(undefined, { onSuccess: onClose })
        }}
      >
        {!p && (
          <Button size="sm" onClick={() => set({ name: 'OpenRouter', base_url: 'https://openrouter.ai/api/v1', kind: 'both' })}>
            OpenRouter bilgileriyle doldur
          </Button>
        )}
        <Field label="Ad" required error={errors.name}>
          <Input value={form.name} onChange={(e) => set({ name: e.target.value })} />
        </Field>
        <Field label="Base API URL" required error={errors.base_url} hint="Çoğu sağlayıcıda /v1 ile biter. TypeSafe (Jev) için: https://api.typesafe.ai/v1">
          <Input type="url" inputMode="url" placeholder="https://api.ornek.com/v1" value={form.base_url} onChange={(e) => set({ base_url: e.target.value })} />
        </Field>
        <Field
          label="Token"
          error={errors.token}
          hint={token === null ? 'Kayıtlı token korunur.' : 'Şifrelenerek saklanır ve bir daha gösterilmez. Token istemeyen sağlayıcılarda boş bırak.'}
          aside={
            token === null ? (
              <Button size="sm" onClick={() => setToken('')}>
                Değiştir
              </Button>
            ) : (
              p?.token_hint && (
                <Button size="sm" look="ghost" onClick={() => setToken(null)}>
                  Kayıtlı token’ı koru
                </Button>
              )
            )
          }
        >
          {token === null ? (
            <Input disabled value={p?.token_hint} />
          ) : (
            <Input
              type="password"
              autoComplete="new-password"
              value={token}
              onChange={(e) => {
                setToken(e.target.value)
                test.reset()
              }}
            />
          )}
        </Field>
        <Field label="Tür" error={errors.kind} hint="Karar modelleri (ör. Jev) metin yazmaz; olasılık ve puan döndürür.">
          <Select value={form.kind} onChange={(e) => set({ kind: e.target.value as Provider['kind'] })}>
            {Object.entries(kinds).map(([k, text]) => (
              <option key={k} value={k}>
                {text}
              </option>
            ))}
          </Select>
        </Field>
        {test.data && (
          <div role="status">
            <Notice tone={statuses[test.data.status].tone}>
              {test.data.status === 'ok' ? `Bağlantı başarılı, ${test.data.model_count} model bulundu.` : <><b>{statuses[test.data.status].text}.</b> {test.data.message}</>}
            </Notice>
          </div>
        )}
        <ErrorNotice error={save.error ?? test.error} />
        <div className="flex flex-wrap justify-end gap-3">
          <Button busy={test.isPending} onClick={() => test.mutate()}>
            Bağlantıyı test et
          </Button>
          <Button type="submit" look="primary" busy={save.isPending}>
            Kaydet
          </Button>
        </div>
      </form>
    </Dialog>
  )
}

function ModelsDialog({ provider: p, onClose }: { provider: Provider; onClose: () => void }) {
  const query = useModels()
  const [search, setSearch] = useState('')
  const [name, setName] = useState('')
  const [kind, setKind] = useState<ModelKind>(p.kind === 'decision' ? 'decision' : 'chat')
  const add = useSave(() => api('POST', `/providers/${p.id}/models`, { model_id: name, kind }), 'models', 'providers')
  const remove = useSave((id: string) => api('DELETE', `/providers/${p.id}/models?model_id=${encodeURIComponent(id)}`), 'models', 'providers')
  return (
    <Dialog title={`${p.name} modelleri`} wide onClose={onClose}>
      <div className="space-y-5">
        <form
          className="flex flex-wrap items-end gap-3"
          onSubmit={(e) => {
            e.preventDefault()
            add.mutate(undefined, { onSuccess: () => setName('') })
          }}
        >
          <div className="min-w-0 flex-1 basis-56">
            <Field label="Listede olmayan modeli ekle" error={fieldErrors(add.error).model_id}>
              <Input placeholder="model-adi" value={name} onChange={(e) => setName(e.target.value)} />
            </Field>
          </div>
          <div className="basis-36">
            <Field label="Tür">
              <Select value={kind} onChange={(e) => setKind(e.target.value as ModelKind)}>
                <option value="chat">Sohbet</option>
                <option value="decision">Karar</option>
              </Select>
            </Field>
          </div>
          <Button type="submit" busy={add.isPending} disabled={!name.trim()}>
            Ekle
          </Button>
        </form>
        <ErrorNotice error={add.error ?? remove.error} />
        <input type="search" aria-label="Model ara" placeholder="Model ara" value={search} onChange={(e) => setSearch(e.target.value)} className="field" />
        <Loaded query={query}>
          {(all) => {
            const list = all.filter((m) => m.provider_id === p.id && matches(search, m.name, m.model_id))
            if (list.length === 0) return <p className="py-6 text-center text-ink-2">{search ? 'Aramana uyan model yok.' : 'Model listesi boş. Listeyi yenile veya modeli elle ekle.'}</p>
            return (
              <ul className="divide-y divide-line">
                {list.map((m) => (
                  <li key={m.model_id} className="flex items-center gap-3 py-3">
                    <div className="min-w-0 flex-1">
                      <p className="truncate font-medium">{m.name}</p>
                      <p className="truncate text-sm text-ink-2">
                        <ModelFacts model={m} />
                      </p>
                    </div>
                    {m.supports_tools && <Badge>Araç desteği</Badge>}
                    {m.kind === 'decision' && <Badge tone="info">Karar</Badge>}
                    {m.manual && (
                      <IconButton label={`${m.model_id} modelini sil`} onClick={() => remove.mutate(m.model_id)}>
                        <Trash2 size={16} />
                      </IconButton>
                    )}
                  </li>
                ))}
              </ul>
            )
          }}
        </Loaded>
      </div>
    </Dialog>
  )
}

function DeleteDialog({ provider: p, onClose }: { provider: Provider; onClose: () => void }) {
  const usage = useQuery({ queryKey: ['providers', p.id, 'usage'], queryFn: () => api<string[]>('GET', `/providers/${p.id}/usage`), gcTime: 0 })
  const remove = useSave(() => api('DELETE', `/providers/${p.id}`), 'providers', 'models')
  return (
    <Confirm title={`${p.name} silinsin mi?`} action="Sil" busy={remove.isPending || usage.isPending} error={remove.error ?? usage.error} onClose={onClose} onConfirm={() => remove.mutate(undefined, { onSuccess: onClose })}>
      <p>Token ve model listesi kalıcı olarak silinir.</p>
      {!!usage.data?.length && (
        <>
          <p className="mt-3 font-semibold text-ink">Şu yerlerde kullanılıyor; silersen yeni model seçmen gerekir:</p>
          <ul className="mt-1 list-disc pl-5">
            {usage.data.map((place) => (
              <li key={place}>{place}</li>
            ))}
          </ul>
        </>
      )}
    </Confirm>
  )
}
