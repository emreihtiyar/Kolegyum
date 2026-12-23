import { useQuery } from '@tanstack/react-query'
import { LogIn, Plus, RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { useSearchParams } from 'react-router'
import { api, fieldErrors, openTools, useMcp, useMeta, useSave, type McpServer } from '../api'
import { date } from '../format'
import { Header } from '../Layout'
import { Badge, Button, Confirm, Dialog, Empty, ErrorNotice, Field, Input, Loaded, Menu, Notice, Section, Select, Switch, type Tone } from '../ui'
import { ConnectSection } from './Connect'
import { ToolsSection } from './Tools'

const auths: Record<McpServer['auth'], string> = { none: 'Gerekmiyor', token: 'Token veya API anahtarı', oauth: 'Hesapla giriş (OAuth)' }
export const mcpStatuses: Record<McpServer['status'], { text: string; tone: Tone }> = {
  unknown: { text: 'Denenmedi', tone: 'neutral' },
  ok: { text: 'Bağlı', tone: 'success' },
  needs_login: { text: 'Giriş gerekli', tone: 'warning' },
  needs_auth: { text: 'Kimlik doğrulama istiyor', tone: 'warning' },
  bad_token: { text: 'Token reddedildi', tone: 'danger' },
  error: { text: 'Bağlanamadı', tone: 'danger' },
}

export function Mcp() {
  const query = useMcp()
  const meta = useMeta()
  const [params, setParams] = useSearchParams()
  const failed = params.get('hata')
  const [editing, setEditing] = useState<McpServer | 'new' | null>(null)
  // Girişten dönünce sıradaki adım araç seçimidir; pencere kendiliğinden açılır.
  const [showing, setShowing] = useState<string | null>(params.get('baglandi'))
  const [deleting, setDeleting] = useState<McpServer | null>(null)
  const login = useSave(async (id: string) => {
    const { url } = await api<{ url: string }>('POST', `/mcp/${id}/login`)
    if (/^https?:\/\//.test(url)) window.location.assign(url)
  }, 'mcp')
  const shown = query.data?.find((s) => s.id === showing)
  const add = (
    <Button look="primary" onClick={() => setEditing('new')}>
      <Plus size={18} /> MCP sunucusu ekle
    </Button>
  )
  return (
    <>
      <Header title="MCP ve Araçlar" />
      <div className="space-y-12">
        <Section title="MCP sunucuları">
          <div className="space-y-6">
            {meta.data?.encryption_ready === false && (
              <Notice>
                Sunucuda <code>ENCRYPTION_KEY</code> tanımlı olmadığı için yalnızca giriş istemeyen MCP sunucuları eklenebilir.
              </Notice>
            )}
            {failed && <Notice tone="danger">Giriş tamamlanamadı: {failed}</Notice>}
            <ErrorNotice error={login.error} />
            <Loaded query={query}>
              {(list) =>
                list.length === 0 ? (
                  <Empty title="MCP sunucusu ekle" action={add}>
                    MCP, agent’lara dış araçlar verir: notlarında arama yapmak, bir veritabanını okumak gibi. Sunucuyu burada bağla, sonra takım şablonunda hangi agent’ın kullanacağını seç.
                  </Empty>
                ) : (
                  <>
                    <div className="flex flex-wrap items-center justify-between gap-3">
                      <p className="max-w-xl text-ink-2">Agent’lar yalnızca açtığın araçları kullanır. Hangi agent’ın hangi sunucuyu kullanacağını takım şablonunda seçersin.</p>
                      {add}
                    </div>
                    <ul className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
                      {list.map((s) => (
                        <ServerCard
                          key={s.id}
                          server={s}
                          loggingIn={login.isPending && login.variables === s.id}
                          onLogin={() => login.mutate(s.id)}
                          onTools={() => setShowing(s.id)}
                          onEdit={() => setEditing(s)}
                          onDelete={() => setDeleting(s)}
                        />
                      ))}
                    </ul>
                  </>
                )
              }
            </Loaded>
            <p className="text-sm text-ink-2">Yalnızca http(s) adresi olan uzak sunucular bağlanır. Uygulama sunucuda çalıştığı için “localhost” senin bilgisayarını göstermez.</p>
          </div>
        </Section>
        <ToolsSection />
        <ConnectSection />
      </div>
      {editing && (
        <ServerDialog
          server={editing === 'new' ? null : editing}
          onClose={() => setEditing(null)}
          onSaved={(s) => {
            setEditing(null)
            if (s.status === 'needs_login') login.mutate(s.id)
            else if (s.status === 'ok' && openTools(s).length === 0) setShowing(s.id)
          }}
        />
      )}
      {shown && (
        <ToolsDialog
          key={shown.id}
          server={shown}
          onClose={() => {
            setShowing(null)
            setParams({}, { replace: true })
          }}
        />
      )}
      {deleting && <DeleteDialog server={deleting} onClose={() => setDeleting(null)} />}
    </>
  )
}

type CardProps = { server: McpServer; loggingIn: boolean; onLogin: () => void; onTools: () => void; onEdit: () => void; onDelete: () => void }

function ServerCard({ server: s, loggingIn, onLogin, onTools, onEdit, onDelete }: CardProps) {
  const refresh = useSave(() => api('POST', `/mcp/${s.id}/refresh`), 'mcp')
  const status = mcpStatuses[s.status]
  const open = openTools(s).length
  return (
    <li className="card flex min-w-0 flex-col gap-4">
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <h3 className="truncate text-lg font-bold">{s.name}</h3>
          <p className="truncate text-sm text-ink-2" title={s.url}>
            {s.url}
          </p>
        </div>
        <Menu
          label={`İşlemler: ${s.name}`}
          items={[
            { label: 'Düzenle', onSelect: onEdit },
            ...(s.auth === 'oauth' ? [{ label: 'Yeniden giriş yap', onSelect: onLogin }] : []),
            { label: 'Sil', danger: true, onSelect: onDelete },
          ]}
        />
      </div>
      <div>
        <Badge tone={status.tone}>{status.text}</Badge>
      </div>
      {s.status_message && <p className="text-sm break-words text-ink-2">{s.status_message}</p>}
      <dl className="space-y-1 text-sm">
        {[
          ['Kimlik doğrulama', auths[s.auth]],
          ...(s.auth === 'token' ? [['Token', s.secret_hint]] : []),
          ['Açık araçlar', `${open} / ${s.tools.length}`],
          ['Son bağlantı', s.refreshed_at ? date(s.refreshed_at) : 'Henüz yok'],
        ].map(([name, value]) => (
          <div key={name} className="flex justify-between gap-4">
            <dt className="text-ink-2">{name}</dt>
            <dd className="text-right font-medium">{value}</dd>
          </div>
        ))}
      </dl>
      {s.status === 'ok' && open === 0 && <p className="text-sm text-warning">Açık araç yok; agent’lar bu sunucuyu kullanamaz.</p>}
      <ErrorNotice error={refresh.error} />
      <div className="mt-auto flex flex-wrap gap-2">
        {s.status === 'needs_login' && (
          <Button size="sm" look="primary" busy={loggingIn} onClick={onLogin}>
            {!loggingIn && <LogIn size={15} />} Giriş yap
          </Button>
        )}
        {s.tools.length > 0 && (
          <Button size="sm" onClick={onTools}>
            Araçları seç
          </Button>
        )}
        <Button size="sm" busy={refresh.isPending} onClick={() => refresh.mutate()}>
          {!refresh.isPending && <RefreshCw size={15} />} Bağlantıyı dene
        </Button>
      </div>
    </li>
  )
}

function ServerDialog({ server: s, onClose, onSaved }: { server: McpServer | null; onClose: () => void; onSaved: (s: McpServer) => void }) {
  const [form, setForm] = useState({ name: s?.name ?? '', url: s?.url ?? '', auth: s?.auth ?? ('none' as McpServer['auth']), header: s?.header ?? 'Authorization', client_id: s?.client_id ?? '' })
  // null: kayıtlı gizli değer korunur
  const [secret, setSecret] = useState<string | null>(s?.secret_hint ? null : '')
  const save = useSave(() => (s ? api<McpServer>('PUT', `/mcp/${s.id}`, { ...form, secret }) : api<McpServer>('POST', '/mcp', { ...form, secret })), 'mcp')
  const errors = fieldErrors(save.error)
  const set = (change: Partial<typeof form>) => setForm({ ...form, ...change })
  const secretField = (label: string, hint: string) => (
    <Field
      label={label}
      error={errors.secret}
      hint={secret === null ? 'Kayıtlı değer korunur.' : hint}
      aside={
        secret === null ? (
          <Button size="sm" onClick={() => setSecret('')}>
            Değiştir
          </Button>
        ) : (
          s?.secret_hint &&
          s.auth === form.auth && (
            <Button size="sm" look="ghost" onClick={() => setSecret(null)}>
              Kayıtlı değeri koru
            </Button>
          )
        )
      }
    >
      {secret === null ? <Input disabled value={s?.secret_hint} /> : <Input type="password" autoComplete="new-password" value={secret} onChange={(e) => setSecret(e.target.value)} />}
    </Field>
  )
  return (
    <Dialog title={s ? 'MCP sunucusunu düzenle' : 'MCP sunucusu ekle'} onClose={onClose}>
      <form
        className="space-y-5"
        autoComplete="off"
        onSubmit={(e) => {
          e.preventDefault()
          save.mutate(undefined, { onSuccess: onSaved })
        }}
      >
        <Field label="Ad" required error={errors.name} hint="Agent’lar bu sunucuyu bu adla görür.">
          <Input value={form.name} onChange={(e) => set({ name: e.target.value })} />
        </Field>
        <Field label="Sunucu adresi" required error={errors.url} hint="Çoğu sunucuda /mcp veya /sse ile biter.">
          <Input type="url" inputMode="url" placeholder="https://mcp.ornek.com/mcp" value={form.url} onChange={(e) => set({ url: e.target.value })} />
        </Field>
        <Field label="Kimlik doğrulama" error={errors.auth} hint={form.auth === 'oauth' ? 'Kaydettikten sonra sunucunun giriş sayfası açılır; izin verince buraya dönersin.' : undefined}>
          <Select
            value={form.auth}
            onChange={(e) => {
              const auth = e.target.value as McpServer['auth']
              set({ auth })
              setSecret(s?.secret_hint && s.auth === auth ? null : '')
            }}
          >
            {Object.entries(auths).map(([k, text]) => (
              <option key={k} value={k}>
                {text}
              </option>
            ))}
          </Select>
        </Field>
        {form.auth === 'token' && (
          <>
            {secretField('Token', 'Şifrelenerek saklanır ve bir daha gösterilmez.')}
            <Field label="Başlık adı" error={errors.header} hint="Sunucu başka bir başlık istemiyorsa değiştirme. Authorization seçiliyken token “Bearer” ile gönderilir.">
              <Input value={form.header} onChange={(e) => set({ header: e.target.value })} />
            </Field>
          </>
        )}
        {form.auth === 'oauth' && (
          <details open={!!(form.client_id || errors.client_id || errors.secret)}>
            <summary className="cursor-pointer font-semibold">İstemci bilgileri (çoğu sunucuda gerekmez)</summary>
            <div className="mt-4 space-y-5">
              <p className="text-sm text-ink-2">
                Sunucu otomatik kaydı desteklemiyorsa orada bir uygulama oluştur ve dönüş adresi olarak <code className="break-all">{window.location.origin}/api/mcp/callback</code> yaz.
              </p>
              <Field label="İstemci kimliği (client ID)" error={errors.client_id}>
                <Input value={form.client_id} onChange={(e) => set({ client_id: e.target.value })} />
              </Field>
              {secretField('İstemci parolası (client secret)', 'Verilmediyse boş bırak.')}
            </div>
          </details>
        )}
        <ErrorNotice error={save.error} />
        <div className="flex flex-wrap justify-end gap-3">
          <Button onClick={onClose}>Vazgeç</Button>
          <Button type="submit" look="primary" busy={save.isPending}>
            Kaydet ve bağlan
          </Button>
        </div>
      </form>
    </Dialog>
  )
}

function ToolsDialog({ server: s, onClose }: { server: McpServer; onClose: () => void }) {
  const [enabled, setEnabled] = useState(() => openTools(s).map((t) => t.name))
  const save = useSave(() => api('PUT', `/mcp/${s.id}/tools`, { enabled }), 'mcp')
  const readOnly = s.tools.filter((t) => t.read_only).map((t) => t.name)
  return (
    <Dialog title={`${s.name} araçları`} wide onClose={onClose}>
      <div className="space-y-5">
        <Notice>
          Agent’lar açık araçları onayını almadan çağırır. Silen, değiştiren veya mesaj gönderen araçları kapalı tut. “Salt okunur” bilgisi sunucunun kendi beyanıdır.
        </Notice>
        {s.tools.length === 0 ? (
          <p className="py-6 text-center text-ink-2">{s.status === 'ok' ? 'Bu sunucu araç sunmuyor.' : s.status_message || 'Araç listesi alınamadı.'}</p>
        ) : (
          <>
            <div className="flex flex-wrap gap-2">
              {readOnly.length > 0 && (
                <Button size="sm" onClick={() => setEnabled([...new Set([...enabled, ...readOnly])])}>
                  Salt okunur olanları aç
                </Button>
              )}
              <Button size="sm" look="ghost" disabled={enabled.length === 0} onClick={() => setEnabled([])}>
                Tümünü kapat
              </Button>
            </div>
            <ul className="divide-y divide-line">
              {s.tools.map((t) => (
                <li key={t.name} className="flex items-start gap-4 py-3">
                  <div className="min-w-0 flex-1">
                    <p className="flex flex-wrap items-center gap-2 font-medium break-all">
                      {t.title || t.name} {t.read_only ? <Badge>Salt okunur</Badge> : <Badge tone="warning">Değişiklik yapabilir</Badge>}
                    </p>
                    <p className="mt-1 line-clamp-3 text-sm break-words text-ink-2">{t.description || t.name}</p>
                  </div>
                  <Switch label={t.title || t.name} checked={enabled.includes(t.name)} onChange={(on) => setEnabled(on ? [...enabled, t.name] : enabled.filter((x) => x !== t.name))} />
                </li>
              ))}
            </ul>
          </>
        )}
        <ErrorNotice error={save.error} />
        <div className="flex flex-wrap items-center justify-end gap-3">
          <span className="mr-auto text-sm text-ink-2">{enabled.length} araç açık</span>
          <Button onClick={onClose}>Vazgeç</Button>
          <Button look="primary" busy={save.isPending} onClick={() => save.mutate(undefined, { onSuccess: onClose })}>
            Kaydet
          </Button>
        </div>
      </div>
    </Dialog>
  )
}

function DeleteDialog({ server: s, onClose }: { server: McpServer; onClose: () => void }) {
  const usage = useQuery({ queryKey: ['mcp', s.id, 'usage'], queryFn: () => api<string[]>('GET', `/mcp/${s.id}/usage`), gcTime: 0 })
  const remove = useSave(() => api('DELETE', `/mcp/${s.id}`), 'mcp')
  return (
    <Confirm title={`${s.name} silinsin mi?`} action="Sil" busy={remove.isPending || usage.isPending} error={remove.error ?? usage.error} onClose={onClose} onConfirm={() => remove.mutate(undefined, { onSuccess: onClose })}>
      <p>Bağlantı ve giriş bilgileri kalıcı olarak silinir. Eski raporlardaki sonuçlar kalır.</p>
      {!!usage.data?.length && (
        <>
          <p className="mt-3 font-semibold text-ink">Şu agent’lar bu sunucuyu artık kullanamaz:</p>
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
