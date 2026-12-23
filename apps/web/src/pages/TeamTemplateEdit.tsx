import { ArrowDown, ArrowLeft, ArrowUp, Copy, Maximize2, Plus, Trash2 } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { api, fieldErrors, openTools, useMcp, useSave, useTeamTemplates, useTools, type Agent, type TeamTemplate } from '../api'
import { Header } from '../Layout'
import { ModelPicker } from '../ModelPicker'
import { ActionBar, Button, Checkbox, Dialog, ErrorNotice, Field, IconButton, Input, Loaded, Notice, Section, showFirstError, Textarea, UnsavedGuard } from '../ui'
import { mcpStatuses } from './Mcp'
import { toolStatus } from './Tools'

type Draft = Omit<TeamTemplate, 'id'>

const newAgent = (): Agent => ({
  name: '',
  model: null,
  tools: ['web_search', 'read_page'],
  prompt: 'Bir münazara takımında çalışıyorsun. Takımının savunduğu görüş: {{taraf}}\n\nBulduğun her önemli bilginin kaynağını link olarak ver.',
})
const blank: Draft = {
  name: '',
  description: '',
  model: null,
  leader: { name: 'Takım lideri', model: null, tools: [], prompt: 'Bir münazara takımının liderisin. Takımının savunduğu görüş: {{taraf}}\n\nAlt agent’lara net görevler ver ve raporlarından ikna edici, dürüst bir sunum çıkar.' },
  agents: [newAgent()],
}

export function TeamTemplateEdit() {
  const { id = '' } = useParams()
  const query = useTeamTemplates()
  return (
    <>
      <Header
        compact
        title={id === 'yeni' ? 'Yeni takım şablonu' : 'Takım şablonunu düzenle'}
        back={
          <Link to="/takim-sablonlari" aria-label="Şablonlara dön" title="Şablonlara dön" className="grid size-10 shrink-0 place-items-center rounded-full bg-surface-2 hover:bg-surface-3">
            <ArrowLeft size={20} />
          </Link>
        }
      />
      <Loaded query={query}>
        {(list) => {
          const saved = id === 'yeni' ? blank : list.find((t) => t.id === id)
          return saved ? <TemplateForm key={id} id={id === 'yeni' ? null : id} saved={saved} /> : <Notice>Bu şablon silinmiş veya hiç oluşturulmamış.</Notice>
        }}
      </Loaded>
    </>
  )
}

function TemplateForm({ id, saved }: { id: string | null; saved: Draft }) {
  const [t, setT] = useState(saved)
  const [dirty, setDirty] = useState(false)
  const [done, setDone] = useState(false)
  const navigate = useNavigate()
  const save = useSave((body: Draft) => (id ? api('PUT', `/team-templates/${id}`, body) : api('POST', '/team-templates', body)), 'team-templates')
  const errors = fieldErrors(save.error)
  const change = (next: Partial<Draft>) => {
    setDirty(true)
    setT({ ...t, ...next })
  }
  const setAgent = (i: number, next: Agent) => change({ agents: t.agents.map((a, j) => (j === i ? next : a)) })
  const move = (i: number, by: number) => {
    const agents = [...t.agents]
    agents.splice(i + by, 0, ...agents.splice(i, 1))
    change({ agents })
  }
  // Yönlendirme, "kaydedilmemiş değişiklik" uyarısı kapandıktan sonra yapılır.
  useEffect(() => {
    if (done) navigate('/takim-sablonlari')
  }, [done, navigate])

  return (
    <div className="space-y-10">
      <UnsavedGuard dirty={dirty && !done} />
      <div className="max-w-2xl space-y-6">
        <Field label="Şablon adı" required error={errors.name}>
          <Input value={t.name} onChange={(e) => change({ name: e.target.value })} />
        </Field>
        <Field label="Açıklama" hint="“Otomatik oluştur” hangi konuda bu şablonu seçeceğine buna bakarak karar verir.">
          <Textarea rows={2} value={t.description} onChange={(e) => change({ description: e.target.value })} />
        </Field>
        <Field label="Takımın varsayılan modeli" hint="Münazarada veya rolde başka bir model seçilmezse kullanılır.">
          <ModelPicker kind="chat" needsTools value={t.model} onChange={(model) => change({ model })} empty="Münazarada seçilir" />
        </Field>
      </div>

      <Section title="Lider">
        <AgentFields agent={t.leader} onChange={(leader) => change({ leader })} errors={errors} path="leader" leader />
      </Section>

      <Section title={`Alt agent’lar (${t.agents.length})`}>
        {errors.agents && (
          <div className="mb-4" data-error>
            <Notice tone="danger">{errors.agents}</Notice>
          </div>
        )}
        <div className="space-y-4">
          {t.agents.map((a, i) => (
            <AgentFields
              key={i}
              agent={a}
              onChange={(next) => setAgent(i, next)}
              errors={errors}
              path={`agents.${i}`}
              actions={
                <>
                  <IconButton label="Yukarı taşı" disabled={i === 0} onClick={() => move(i, -1)}>
                    <ArrowUp size={18} />
                  </IconButton>
                  <IconButton label="Aşağı taşı" disabled={i === t.agents.length - 1} onClick={() => move(i, 1)}>
                    <ArrowDown size={18} />
                  </IconButton>
                  <IconButton label="Kopyala" onClick={() => change({ agents: t.agents.toSpliced(i + 1, 0, { ...a, name: `${a.name} (kopya)` }) })}>
                    <Copy size={18} />
                  </IconButton>
                  <IconButton label="Çıkar" disabled={t.agents.length === 1} onClick={() => change({ agents: t.agents.toSpliced(i, 1) })}>
                    <Trash2 size={18} />
                  </IconButton>
                </>
              }
            />
          ))}
        </div>
        <Button className="mt-4" disabled={t.agents.length >= 10} onClick={() => change({ agents: [...t.agents, newAgent()] })}>
          <Plus size={18} /> Alt agent ekle
        </Button>
      </Section>

      <ErrorNotice error={save.error} />
      <ActionBar>
        <span className="mr-auto text-sm text-ink-2">Değişiklikler yalnızca yeni münazaraları etkiler.</span>
        <Button look="primary" disabled={!dirty} busy={save.isPending} onClick={() => save.mutate(t, { onSuccess: () => setDone(true), onError: showFirstError })}>
          Kaydet
        </Button>
      </ActionBar>
    </div>
  )
}

function AgentFields({ agent: a, onChange, errors, path, leader, actions }: { agent: Agent; onChange: (a: Agent) => void; errors: Record<string, string>; path: string; leader?: boolean; actions?: React.ReactNode }) {
  return (
    <div className="card space-y-5">
      {actions && (
        <div className="flex items-center justify-between">
          <span className="font-bold">{a.name || 'Yeni agent'}</span>
          <div className="flex">{actions}</div>
        </div>
      )}
      <div className="grid gap-5 md:grid-cols-2">
        <Field label={leader ? 'Ad' : 'Rol adı'} required error={errors[`${path}.name`]}>
          <Input value={a.name} onChange={(e) => onChange({ ...a, name: e.target.value })} />
        </Field>
        <Field label="Model">
          <ModelPicker kind="chat" needsTools={a.tools.length > 0 || !!a.mcp?.length} value={a.model} onChange={(model) => onChange({ ...a, model })} empty="Takımın modelini kullanır" />
        </Field>
      </div>
      <PromptEditor value={a.prompt} onChange={(prompt) => onChange({ ...a, prompt })} error={errors[`${path}.prompt`]} />
      <ToolFields agent={a} onChange={onChange} leader={leader} />
      <McpFields agent={a} onChange={onChange} />
    </div>
  )
}

function ToolFields({ agent: a, onChange, leader }: { agent: Agent; onChange: (a: Agent) => void; leader?: boolean }) {
  const { data: tools, error } = useTools()
  return (
    <fieldset>
      <legend className="mb-1 font-semibold">Araçlar</legend>
      <ErrorNotice error={error} />
      <div className="flex flex-wrap gap-x-6">
        {tools?.map((t) => (
          <Checkbox key={t.id} checked={a.tools.includes(t.id)} onChange={(on) => onChange({ ...a, tools: on ? [...a.tools, t.id] : a.tools.filter((x) => x !== t.id) })}>
            <span>
              {t.name} {!t.ready && <span className="text-sm text-warning">({toolStatus(t).text.toLocaleLowerCase('tr')})</span>}
            </span>
          </Checkbox>
        ))}
      </div>
      {leader && (a.tools.length > 0 || !!a.mcp?.length) && (
        <p className="mt-1 text-sm text-ink-2">Lider araçlarını plan yapmadan önce ve sunumu yazarken kullanır; her tur bir model çağrısı eklenir.</p>
      )}
    </fieldset>
  )
}

function McpFields({ agent: a, onChange }: { agent: Agent; onChange: (a: Agent) => void }) {
  const { data: servers, error } = useMcp()
  const used = a.mcp ?? []
  return (
    <fieldset>
      <legend className="mb-1 font-semibold">MCP sunucuları</legend>
      <ErrorNotice error={error} />
      {servers?.length === 0 && (
        <p className="text-sm text-ink-2">
          Bağlı sunucu yok.{' '}
          <Link to="/mcp" className="font-semibold underline underline-offset-2">
            MCP ve Araçlar sekmesinden ekle
          </Link>
        </p>
      )}
      {!!servers?.length && (
        <>
          <div className="flex flex-wrap gap-x-6">
            {servers.map((s) => (
              <Checkbox key={s.id} checked={used.some((x) => x.id === s.id)} onChange={(on) => onChange({ ...a, mcp: on ? [...used, { id: s.id }] : used.filter((x) => x.id !== s.id) })}>
                <span>
                  {s.name}{' '}
                  <span className={`text-sm ${s.status === 'ok' && openTools(s).length > 0 ? 'text-ink-2' : 'text-warning'}`}>
                    ({s.status === 'ok' ? (openTools(s).length ? `${openTools(s).length} araç` : 'açık araç yok') : mcpStatuses[s.status].text.toLocaleLowerCase('tr')})
                  </span>
                </span>
              </Checkbox>
            ))}
          </div>
        </>
      )}
    </fieldset>
  )
}

const variables = {
  konu: 'Konu',
  baglam: 'Bağlam',
  taraf: 'Savunulan görüş',
  tur: 'Tur numarası',
  rakip_raporlari: 'Rakip raporları',
  juri_yorumlari: 'Jüri yorumları',
  kullanici_yorumu: 'Kullanıcı yorumu',
}

function PromptEditor({ value, onChange, error }: { value: string; onChange: (v: string) => void; error?: string }) {
  const [large, setLarge] = useState(false)
  const editor = (rows: number) => <PromptArea value={value} onChange={onChange} rows={rows} />
  return (
    <>
      <Field
        label="Sistem prompt’u"
        required
        error={error}
        aside={
          <IconButton label="Büyüt" onClick={() => setLarge(true)}>
            <Maximize2 size={16} />
          </IconButton>
        }
      >
        {editor(7)}
      </Field>
      {large && (
        <Dialog title="Sistem prompt’u" wide onClose={() => setLarge(false)}>
          <Field label="Prompt">{editor(18)}</Field>
          <div className="mt-4 flex justify-end">
            <Button look="primary" onClick={() => setLarge(false)}>
              Tamam
            </Button>
          </div>
        </Dialog>
      )}
    </>
  )
}

function PromptArea({ value, onChange, rows }: { value: string; onChange: (v: string) => void; rows: number }) {
  const box = useRef<HTMLDivElement>(null)
  const insert = (name: string) => {
    const area = box.current!.querySelector('textarea')!
    const text = `{{${name}}}`
    const at = area.selectionStart
    onChange(value.slice(0, at) + text + value.slice(area.selectionEnd))
    requestAnimationFrame(() => {
      area.focus()
      area.setSelectionRange(at + text.length, at + text.length)
    })
  }
  return (
    <div ref={box}>
      <Textarea rows={rows} value={value} onChange={(e) => onChange(e.target.value)} />
      <div className="mt-2 flex flex-wrap items-center gap-1.5 text-sm">
        <span className="mr-1 text-ink-2">Değişken ekle:</span>
        {Object.entries(variables).map(([name, label]) => (
          <button key={name} type="button" title={`{{${name}}}`} onClick={() => insert(name)} className="rounded-full bg-surface-2 px-3 py-1 font-medium text-ink-2 hover:bg-surface-3 hover:text-ink">
            {label}
          </button>
        ))}
      </div>
    </div>
  )
}
