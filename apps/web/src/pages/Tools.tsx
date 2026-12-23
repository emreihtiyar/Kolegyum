import { useQuery } from '@tanstack/react-query'
import { ExternalLink, FlaskConical } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'
import { api, fieldErrors, useMeta, useSave, useTools, type Tool } from '../api'
import { Badge, Button, buttonClass, Confirm, Dialog, ErrorNotice, Field, Input, Loaded, Menu, Notice, Section, Select, type Tone } from '../ui'

const keyStatuses: Record<Tool['status'], { text: string; tone: Tone }> = {
  unknown: { text: 'Denenmedi', tone: 'neutral' },
  ok: { text: 'Çalışıyor', tone: 'success' },
  bad_key: { text: 'Anahtar reddedildi', tone: 'danger' },
  no_credit: { text: 'Bakiye yetersiz', tone: 'danger' },
  error: { text: 'Hata verdi', tone: 'danger' },
}

/** Aracın agent'lar açısından durumu; kart, şablon ve yeni münazara ekranları aynısını gösterir. */
export function toolStatus(t: Tool): { text: string; tone: Tone } {
  if (t.search_model && !t.ready) return { text: 'Model seçilmedi', tone: 'warning' }
  if (!t.key) return { text: 'Hazır', tone: 'success' }
  return t.secret_hint ? keyStatuses[t.status] : { text: 'Anahtar gerekli', tone: 'warning' }
}

const configurable = (t: Tool) => !!t.key || t.options.length > 0

export function ToolsSection() {
  const query = useTools()
  const [editing, setEditing] = useState<Tool | null>(null)
  const [resetting, setResetting] = useState<Tool | null>(null)
  return (
    <Section title="Araçlar">
      <p className="mb-4 max-w-xl text-ink-2">Uygulamayla gelen araçlar. Hangi agent’ın hangisini kullanacağını takım şablonunda seçersin.</p>
      <Loaded query={query}>
        {(list) => (
          <ul className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
            {list.map((t) => (
              <ToolCard key={t.id} tool={t} onEdit={() => setEditing(t)} onReset={() => setResetting(t)} />
            ))}
          </ul>
        )}
      </Loaded>
      {editing && <ToolDialog tool={editing} onClose={() => setEditing(null)} />}
      {resetting && <ResetDialog tool={resetting} onClose={() => setResetting(null)} />}
    </Section>
  )
}

function ToolCard({ tool: t, onEdit, onReset }: { tool: Tool; onEdit: () => void; onReset: () => void }) {
  const test = useSave(() => api<Tool>('POST', `/tools/${t.id}/test`), 'tools')
  const status = toolStatus(t)
  const details = [
    ...(t.key && t.secret_hint ? [['Anahtar', t.secret_hint]] : []),
    ...(t.key && !t.secret_hint ? [] : t.options.map((o) => [o.label, o.choices.find((c) => c.value === t.values[o.id])?.label])),
    ['Agent başına sınır', `Tek işte ${t.limit} kez`],
  ]
  return (
    <li className="card flex min-w-0 flex-col gap-4">
      <div className="flex items-start gap-2">
        <h3 className="min-w-0 flex-1 text-lg font-bold">{t.name}</h3>
        {t.secret_hint && (
          <Menu
            label={`İşlemler: ${t.name}`}
            items={[
              { label: 'Düzenle', onSelect: onEdit },
              { label: 'Anahtarı ve ayarları sil', danger: true, onSelect: onReset },
            ]}
          />
        )}
      </div>
      <div>
        <Badge tone={status.tone}>{status.text}</Badge>
      </div>
      <p className="text-sm text-ink-2">{t.description}</p>
      {t.status_message && <p className="text-sm break-words text-danger">{t.status_message}</p>}
      <dl className="space-y-1 text-sm">
        {details.map(([name, value]) => (
          <div key={name} className="flex justify-between gap-4">
            <dt className="text-ink-2">{name}</dt>
            <dd className="text-right font-medium">{value}</dd>
          </div>
        ))}
      </dl>
      {t.secret_hint && t.status !== 'ok' && <p className="text-sm text-ink-2">“Dene” aracı bir kez gerçekten çalıştırır; ücreti servisteki bakiyenden düşer.</p>}
      <ErrorNotice error={test.error} />
      <div className="mt-auto flex flex-wrap gap-2">
        {configurable(t) && (
          <Button size="sm" look={t.key && !t.secret_hint ? 'primary' : undefined} onClick={onEdit}>
            {t.key && !t.secret_hint ? 'Anahtar ekle' : 'Ayarla'}
          </Button>
        )}
        {t.secret_hint && (
          <Button size="sm" busy={test.isPending} onClick={() => test.mutate()}>
            {!test.isPending && <FlaskConical size={15} />} Dene
          </Button>
        )}
        {t.search_model && (
          <Link to="/ayarlar" className={buttonClass(undefined, 'sm')}>
            {t.ready ? 'Modeli değiştir' : 'Modeli seç'}
          </Link>
        )}
      </div>
    </li>
  )
}

/** Form alanları aracın sunucudaki tanımından gelir; yeni araç için burada değişiklik gerekmez. */
function ToolDialog({ tool: t, onClose }: { tool: Tool; onClose: () => void }) {
  const meta = useMeta()
  const [values, setValues] = useState(t.values)
  // null: kayıtlı anahtar korunur
  const [secret, setSecret] = useState<string | null>(t.secret_hint ? null : '')
  const save = useSave(() => api('PUT', `/tools/${t.id}`, { values, secret: t.key ? secret : null }), 'tools')
  const errors = fieldErrors(save.error)
  return (
    <Dialog title={t.name} onClose={onClose}>
      <form
        className="space-y-5"
        autoComplete="off"
        onSubmit={(e) => {
          e.preventDefault()
          save.mutate(undefined, { onSuccess: onClose })
        }}
      >
        {t.key && (
          <>
            {meta.data?.encryption_ready === false && (
              <Notice>
                Sunucuda <code>ENCRYPTION_KEY</code> tanımlı olmadığı için anahtar kaydedilemez.
              </Notice>
            )}
            <Field
              label={t.key.label}
              required
              error={errors.secret}
              hint={secret === null ? 'Kayıtlı anahtar korunur.' : `${t.key.hint} Şifrelenerek saklanır ve bir daha gösterilmez.`}
              aside={
                secret === null ? (
                  <Button size="sm" onClick={() => setSecret('')}>
                    Değiştir
                  </Button>
                ) : (
                  t.secret_hint && (
                    <Button size="sm" look="ghost" onClick={() => setSecret(null)}>
                      Kayıtlı anahtarı koru
                    </Button>
                  )
                )
              }
            >
              {secret === null ? <Input disabled value={t.secret_hint} /> : <Input type="password" autoComplete="new-password" value={secret} onChange={(e) => setSecret(e.target.value)} />}
            </Field>
            {secret !== null && (
              <a href={t.key.url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1.5 text-sm font-semibold underline underline-offset-2">
                Anahtar al <ExternalLink size={14} aria-hidden />
              </a>
            )}
          </>
        )}
        {t.options.map((o) => (
          <Field key={o.id} label={o.label} hint={o.hint} error={errors[`values.${o.id}`]}>
            <Select value={values[o.id]} onChange={(e) => setValues({ ...values, [o.id]: e.target.value })}>
              {o.choices.map((c) => (
                <option key={c.value} value={c.value}>
                  {c.label}
                </option>
              ))}
            </Select>
          </Field>
        ))}
        <ErrorNotice error={save.error} />
        <div className="flex flex-wrap justify-end gap-3">
          <Button onClick={onClose}>Vazgeç</Button>
          <Button type="submit" look="primary" busy={save.isPending}>
            Kaydet
          </Button>
        </div>
      </form>
    </Dialog>
  )
}

function ResetDialog({ tool: t, onClose }: { tool: Tool; onClose: () => void }) {
  const usage = useQuery({ queryKey: ['tools', t.id, 'usage'], queryFn: () => api<string[]>('GET', `/tools/${t.id}/usage`), gcTime: 0 })
  const remove = useSave(() => api('DELETE', `/tools/${t.id}`), 'tools')
  return (
    <Confirm title={`${t.name} ayarları silinsin mi?`} action="Sil" busy={remove.isPending || usage.isPending} error={remove.error ?? usage.error} onClose={onClose} onConfirm={() => remove.mutate(undefined, { onSuccess: onClose })}>
      <p>Anahtar ve ayarlar kalıcı olarak silinir. Şablonlardaki seçim kalır; yeni anahtar girersen araç yeniden çalışır.</p>
      {!!usage.data?.length && (
        <>
          <p className="mt-3 font-semibold text-ink">Şu agent’lar bu aracı kullanamaz:</p>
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
