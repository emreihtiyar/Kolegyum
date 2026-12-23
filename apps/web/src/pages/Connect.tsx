import { KeyRound, Plus } from 'lucide-react'
import { useState } from 'react'
import { api, fieldErrors, useAccessKeys, useSave, type AccessKey } from '../api'
import { date } from '../format'
import { Button, Confirm, CopyButton, Dialog, Empty, ErrorNotice, Field, Input, Loaded, Notice, Section, Select } from '../ui'

const address = () => `${window.location.origin}/api/mcp-server`

/** Kolegyum'un kendi MCP sunucusu: başka AI araçları buradaki anahtarlarla bağlanır. */
export function ConnectSection() {
  const query = useAccessKeys()
  const [creating, setCreating] = useState(false)
  const [deleting, setDeleting] = useState<AccessKey | null>(null)
  const add = (
    <Button look="primary" onClick={() => setCreating(true)}>
      <Plus size={18} /> Erişim anahtarı oluştur
    </Button>
  )
  return (
    <Section title="Kolegyum’a bağlan">
      <Loaded query={query}>
        {(list) =>
          list.length === 0 ? (
            <Empty title="Kolegyum’u başka bir AI aracından kullan" action={add}>
              Claude veya Codex gibi MCP destekleyen bir araç buradan münazara başlatabilir, aşamaları ve sonucu okuyabilir, takım, jüri ve münazara şablonlarını düzenleyebilir.
            </Empty>
          ) : (
            <div className="space-y-6">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <p className="max-w-xl text-ink-2">Bağlanan araç münazara başlatabilir ve şablonları düzenleyebilir. Sağlayıcı token’larını göremez.</p>
                {add}
              </div>
              <Copyable label="MCP adresi" text={address()} />
              <ul className="card divide-y divide-line py-1">
                {list.map((k) => (
                  <li key={k.id} className="flex flex-wrap items-center gap-x-4 gap-y-1 py-3">
                    <KeyRound size={18} className="shrink-0 text-ink-2" aria-hidden />
                    <div className="min-w-0 flex-1">
                      <h3 className="truncate font-bold">{k.name}</h3>
                      <p className="text-sm text-ink-2">
                        {k.hint} · {k.last_used_at ? `Son kullanım: ${date(k.last_used_at)}` : 'Henüz kullanılmadı'}
                      </p>
                    </div>
                    <Button size="sm" onClick={() => setDeleting(k)} aria-label={`Sil: ${k.name}`}>
                      Sil
                    </Button>
                  </li>
                ))}
              </ul>
            </div>
          )
        }
      </Loaded>
      {creating && <CreateDialog onClose={() => setCreating(false)} />}
      {deleting && <DeleteDialog accessKey={deleting} onClose={() => setDeleting(null)} />}
    </Section>
  )
}

function Copyable({ label, text }: { label: string; text: string }) {
  return (
    <div className="min-w-0">
      <div className="mb-2 flex items-center justify-between gap-3">
        <span className="font-medium">{label}</span>
        <CopyButton text={text} label={label} />
      </div>
      <pre className="rounded-2xl bg-surface-2 px-4 py-3 text-sm break-all whitespace-pre-wrap">{text}</pre>
    </div>
  )
}

function CreateDialog({ onClose }: { onClose: () => void }) {
  const [name, setName] = useState('')
  const create = useSave(() => api<{ key: string }>('POST', '/access-keys', { name }), 'access-keys')
  if (create.data) return <SetupDialog secret={create.data.key} onClose={onClose} />
  return (
    <Dialog title="Erişim anahtarı oluştur" onClose={onClose}>
      <form
        className="space-y-5"
        onSubmit={(e) => {
          e.preventDefault()
          create.mutate()
        }}
      >
        <Field label="Ad" hint="Anahtarı nerede kullanacağını yaz; her araç için ayrı anahtar oluşturabilirsin." error={fieldErrors(create.error).name} required>
          <Input data-autofocus value={name} onChange={(e) => setName(e.target.value)} placeholder="ör. Claude Code" />
        </Field>
        <Notice>Bu anahtarı kullanan araç münazara başlatarak model bakiyeni harcayabilir.</Notice>
        <ErrorNotice error={create.error} />
        <div className="flex flex-wrap justify-end gap-3">
          <Button onClick={onClose}>Vazgeç</Button>
          <Button type="submit" look="primary" busy={create.isPending}>
            Oluştur
          </Button>
        </div>
      </form>
    </Dialog>
  )
}

const clients = { claudeCode: 'Claude Code', claude: 'Claude (web ve masaüstü)', codex: 'Codex', json: 'Diğer (JSON ayarı)' }
type Client = keyof typeof clients

function SetupDialog({ secret, onClose }: { secret: string; onClose: () => void }) {
  const [client, setClient] = useState<Client>('claudeCode')
  const url = address()
  return (
    <Dialog title="Anahtar hazır" wide onClose={onClose}>
      <div className="space-y-5">
        <Notice>Anahtar yalnızca şimdi gösterilir. Pencereyi kapatmadan kopyala.</Notice>
        <Copyable label="Erişim anahtarı" text={secret} />
        <Field label="Bağlanacak araç">
          <Select value={client} onChange={(e) => setClient(e.target.value as Client)}>
            {Object.entries(clients).map(([id, label]) => (
              <option key={id} value={id}>
                {label}
              </option>
            ))}
          </Select>
        </Field>
        {client === 'claudeCode' && <Copyable label="Terminalde çalıştır" text={`claude mcp add --transport http --scope user kolegyum ${url} --header "Authorization: Bearer ${secret}"`} />}
        {client === 'claude' && (
          <>
            <p className="text-ink-2">
              Ayarlar’daki bağlayıcılardan özel bağlayıcı ekle. Adresi yapıştır, istek başlıklarında <code>Authorization</code> seçip anahtarı gir. Kolegyum’un internetten erişilen bir https adresinde çalışması gerekir.
            </p>
            <Copyable label="MCP adresi" text={url} />
          </>
        )}
        {client === 'codex' && (
          <>
            <Copyable label="Terminalde çalıştır" text={`codex mcp add kolegyum --url ${url} --bearer-token-env-var KOLEGYUM_KEY`} />
            <Copyable label="Codex’in çalıştığı ortama ekle" text={`export KOLEGYUM_KEY=${secret}`} />
          </>
        )}
        {client === 'json' && (
          <Copyable label="MCP ayar dosyasına ekle" text={JSON.stringify({ mcpServers: { kolegyum: { type: 'http', url, headers: { Authorization: `Bearer ${secret}` } } } }, null, 2)} />
        )}
        <div className="flex justify-end">
          <Button look="primary" onClick={onClose}>
            Bitti
          </Button>
        </div>
      </div>
    </Dialog>
  )
}

function DeleteDialog({ accessKey: k, onClose }: { accessKey: AccessKey; onClose: () => void }) {
  const remove = useSave(() => api('DELETE', `/access-keys/${k.id}`), 'access-keys')
  return (
    <Confirm title="Anahtarı sil" action="Sil" busy={remove.isPending} error={remove.error} onClose={onClose} onConfirm={() => remove.mutate(undefined, { onSuccess: onClose })}>
      “{k.name}” anahtarını kullanan araçlar Kolegyum’a artık bağlanamaz. Süren münazaralar etkilenmez.
    </Confirm>
  )
}
