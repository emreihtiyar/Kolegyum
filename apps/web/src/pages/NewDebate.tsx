import { Plus, Sparkles, Trash2 } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router'
import {
  api,
  fieldErrors,
  useDebate,
  useDebateTemplates,
  openTools,
  useJury,
  useMcp,
  useModels,
  useProviders,
  useSave,
  useSettings,
  useTeamTemplates,
  type DebateTemplate,
  type FieldErrors,
  type Jury,
  type Model,
  type Settings,
  type Setup,
  type TeamSetup,
  type TeamTemplate,
} from '../api'
import { TeamMark } from '../debate/team'
import { percent } from '../format'
import { Header } from '../Layout'
import { ModelPicker } from '../ModelPicker'
import { ActionBar, Button, buttonClass, Confirm, Empty, ErrorNotice, Field, IconButton, Input, Loading, Notice, NumberInput, Section, Select, showFirstError, Switch, Textarea } from '../ui'
import { SaveTemplateDialog } from './DebateTemplates'
import { JuryFields } from './JuryFields'

const draftKey = 'yeni-munazara'

/** Seçilen şablonun kullandığı MCP sunucularından biri şu an çalışmayacaksa başlatmadan önce uyarır. */
function McpWarning({ template }: { template: TeamTemplate }) {
  const servers = useMcp().data
  if (!servers) return null
  const used = new Set([template.leader, ...template.agents].flatMap((a) => a.mcp ?? []).map((x) => x.id))
  const broken = servers.filter((s) => used.has(s.id) && (s.status !== 'ok' || openTools(s).length === 0))
  if (broken.length === 0) return null
  return (
    <Notice>
      Bu şablondaki agent’lar şu MCP sunucularını şu an kullanamaz: {broken.map((s) => s.name).join(', ')}.{' '}
      <Link to="/mcp" className="font-semibold underline underline-offset-2">
        MCP sekmesini aç
      </Link>
    </Notice>
  )
}

/** Formu gerekli tüm veriler geldikten sonra açar; başlangıç değeri adresteki kaynağa göre seçilir. */
export function NewDebate() {
  const [params] = useSearchParams()
  const debateId = params.get('munazara') ?? ''
  const templateId = params.get('sablon') ?? ''
  const settings = useSettings()
  const jury = useJury()
  const models = useModels()
  const providers = useProviders()
  const templates = useTeamTemplates()
  const saved = useDebateTemplates()
  const source = useDebate(debateId)
  const queries = [settings, jury, models, providers, templates, saved]
  const error = queries.find((q) => q.error && !q.data)?.error ?? (debateId ? source.error : null)

  let content = <Loading />
  if (error) content = <ErrorNotice error={error} />
  else if (providers.data?.length === 0)
    content = (
      <Empty
        title="Önce bir sağlayıcı ekle"
        action={
          <Link to="/saglayicilar" className={buttonClass('primary')}>
            Sağlayıcı ekle
          </Link>
        }
      >
        Takımların ve jürinin çalışması için en az bir model sağlayıcısı gerekir.
      </Empty>
    )
  else if (settings.data && jury.data && models.data && templates.data && saved.data && (!debateId || source.data)) {
    const template = saved.data.find((t) => t.id === templateId)
    content = (
      <DebateForm
        key={debateId || templateId}
        source={source.data?.setup ?? template?.setup}
        template={template}
        settings={settings.data.settings}
        jury={jury.data}
        models={models.data}
        templates={templates.data}
      />
    )
  }
  return (
    <>
      <Header title="Yeni Münazara" compact />
      {content}
    </>
  )
}

const emptyTeam = (i: number, templates: TeamTemplate[]): TeamSetup => ({ name: `Takım ${String.fromCharCode(65 + i)}`, side: '', template_id: templates[0]?.id ?? '', model: null })

/** Karar modeli hiç yoksa kadro yalnızca LLM'lerle kurulur. */
function adaptJury(jury: Jury, models: Model[]): Jury {
  if (models.some((m) => m.kind === 'decision')) return jury
  const auditor = jury.auditor.kind === 'decision' ? { ...jury.auditor, kind: 'chat' as const, model: null } : jury.auditor
  return { members: jury.members.filter((m) => m.kind === 'chat'), auditor }
}

function initialSetup(source: Setup | undefined, settings: Settings, jury: Jury, models: Model[], templates: TeamTemplate[]): Setup {
  if (source) {
    // Kopyadaki şablon silinmiş olabilir; seçim boş kalırsa kullanıcı yenisini seçer.
    const teams = source.teams.map((t) => ({ name: t.name, side: t.side, model: t.model, template_id: templates.some((x) => x.id === t.template_id) ? t.template_id : '' }))
    const { threshold, threshold_custom, min_rounds, max_rounds } = source.rules
    return { topic: source.topic, context: source.context, model: source.model, teams, jury: source.jury, auditor: source.auditor, rules: { threshold, threshold_custom, min_rounds, max_rounds } }
  }
  const { members, auditor } = adaptJury(jury, models)
  return {
    topic: '',
    context: '',
    model: null,
    teams: [emptyTeam(0, templates), emptyTeam(1, templates)],
    jury: members,
    auditor,
    rules: { threshold: settings.thresholds[2]!, threshold_custom: false, min_rounds: settings.min_rounds, max_rounds: settings.max_rounds },
  }
}

function readDraft(): Setup | null {
  try {
    return JSON.parse(sessionStorage.getItem(draftKey) ?? 'null')
  } catch {
    return null
  }
}

function DebateForm({ source, template, settings, jury, models, templates }: { source?: Setup; template?: DebateTemplate; settings: Settings; jury: Jury; models: Model[]; templates: TeamTemplate[] }) {
  const navigate = useNavigate()
  const [setup, setSetup] = useState<Setup>(() => (source ? null : readDraft()) ?? initialSetup(source, settings, jury, models, templates))
  const [perTeam, setPerTeam] = useState(setup.teams.some((t) => t.model))
  const [saving, setSaving] = useState(false)
  const [reason, setReason] = useState('')
  const [asking, setAsking] = useState<{ keepCount: boolean } | null>(null)
  const set = (change: Partial<Setup>) => setSetup((s) => ({ ...s, ...change }))
  const setTeam = (i: number, change: Partial<TeamSetup>) => set({ teams: setup.teams.map((t, j) => (j === i ? { ...t, ...change } : t)) })

  // Sağlayıcı eklemek için sayfadan çıkan kullanıcı yazdıklarını geri bulur.
  useEffect(() => {
    if (!source) sessionStorage.setItem(draftKey, JSON.stringify(setup))
  }, [source, setup])

  const count = setup.teams.length
  const usual = settings.thresholds[count] ?? 0
  const threshold = setup.rules.threshold_custom ? setup.rules.threshold : usual
  const ready: Setup = { ...setup, teams: perTeam ? setup.teams : setup.teams.map((t) => ({ ...t, model: null })), rules: { ...setup.rules, threshold } }

  const start = useSave(() => api<{ id: string }>('POST', '/debates', ready), 'debates')
  const suggest = useSave((keepCount: boolean) =>
    api<{ reason: string; teams: TeamSetup[] }>('POST', '/debates/suggest', { topic: setup.topic, context: setup.context, count: keepCount ? count : 0, model: setup.model }),
  )
  const errors: FieldErrors = { ...fieldErrors(suggest.error), ...fieldErrors(start.error) }
  const setCount = (n: number) => set({ teams: Array.from({ length: n }, (_, i) => setup.teams[i] ?? emptyTeam(i, templates)) })

  const runSuggest = (keepCount: boolean) => {
    setAsking(null)
    suggest.mutate(keepCount, {
      onSuccess: (s) => {
        setReason(s.reason)
        set({ teams: s.teams.map((t, i) => ({ ...t, model: setup.teams[i]?.model ?? null })) })
        document.getElementById('gorusler')?.scrollIntoView({ behavior: 'smooth' })
      },
      onError: showFirstError,
    })
  }
  const typed = setup.teams.some((t, i) => t.side.trim() !== '' || t.name !== `Takım ${String.fromCharCode(65 + i)}`)
  const askSuggest = (keepCount: boolean) => (typed ? setAsking({ keepCount }) : runSuggest(keepCount))

  const used = new Set(setup.teams.map((t) => (perTeam && t.model ? t.model.model_id : (setup.model?.model_id ?? ''))))
  const noDecision = !models.some((m) => m.kind === 'decision')
  const runs = useMemo(() => {
    const agents = setup.teams.reduce((n, t) => n + 2 + (templates.find((x) => x.id === t.template_id)?.agents.length ?? 0), 0)
    return agents + setup.jury.length
  }, [setup.teams, setup.jury.length, templates])

  return (
    <div className="space-y-12">
      {template && <Notice tone="info">“{template.name}” şablonuyla dolduruldu.</Notice>}
      {!settings.search_model && (
        <Notice>
          Web araması modeli seçilmediği için agent’lar arama yapamayacak.{' '}
          <Link to="/ayarlar" className="font-semibold underline">
            Ayarlar’dan seç
          </Link>
        </Notice>
      )}

      <Section title="Konu">
        <div className="max-w-3xl space-y-6">
          <Field label="Konu veya soru" required error={errors.topic} hint="Münazaranın odağını belirleyen ana soru.">
            <Textarea rows={3} maxLength={500} value={setup.topic} onChange={(e) => set({ topic: e.target.value })} placeholder="Şirketimiz yeni ürün için mikroservis mi, monolit mi kullanmalı?" />
          </Field>
          <Field label="Bağlam" error={errors.context} hint="İsteğe bağlı. Takımların ve jürinin bilmesi gereken koşullar.">
            <Textarea rows={5} value={setup.context} onChange={(e) => set({ context: e.target.value })} placeholder="Altı kişilik ekibiz, trafik son bir yılda %40 arttı…" />
          </Field>
        </div>
      </Section>

      <Section title="Takımlar ve görüşler">
        <div id="gorusler" className="scroll-mt-20 space-y-5">
          <div className="flex flex-wrap items-end gap-3">
            <div className="w-40">
              <Field label="Takım sayısı" error={errors.teams}>
                <Select value={count} onChange={(e) => setCount(Number(e.target.value))}>
                  {Array.from({ length: Math.max(settings.max_teams, count) - 1 }, (_, i) => i + 2).map((n) => (
                    <option key={n} value={n}>
                      {n} takım
                    </option>
                  ))}
                </Select>
              </Field>
            </div>
            <Button busy={suggest.isPending} onClick={() => askSuggest(true)}>
              {!suggest.isPending && <Sparkles size={18} />} {count} görüşü otomatik doldur
            </Button>
          </div>
          {suggest.isPending && <p role="status" className="text-ink-2">Konuya uygun takımlar hazırlanıyor…</p>}
          {reason && !suggest.isPending && <Notice tone="info">{reason} Önerinin tüm alanlarını değiştirebilirsin.</Notice>}
          {suggest.error && <ErrorNotice error={suggest.error} />}
          <div className="grid gap-4 lg:grid-cols-2">
            {setup.teams.map((t, i) => {
              const chosen = templates.find((x) => x.id === t.template_id)
              const field = `teams.${i}`
              return (
                <div key={i} className="card space-y-4">
                  <div className="flex items-center gap-3">
                    <TeamMark idx={i} />
                    <span className="min-w-0 flex-1 truncate font-bold">{t.name || 'Adsız takım'}</span>
                    <IconButton label={`${t.name} takımını çıkar`} disabled={count <= 2} onClick={() => set({ teams: setup.teams.toSpliced(i, 1) })}>
                      <Trash2 size={18} />
                    </IconButton>
                  </div>
                  <Field label="Takım adı" required error={errors[`${field}.name`]}>
                    <Input value={t.name} onChange={(e) => setTeam(i, { name: e.target.value })} />
                  </Field>
                  <Field label="Savunacağı görüş" required error={errors[`${field}.side`]}>
                    <Textarea rows={2} value={t.side} onChange={(e) => setTeam(i, { side: e.target.value })} />
                  </Field>
                  <Field label="Takım şablonu" error={errors[`${field}.template_id`]} hint={chosen && `Lider, ${chosen.agents.map((a) => a.name.toLocaleLowerCase('tr')).join(', ')}`}>
                    <Select value={t.template_id} onChange={(e) => setTeam(i, { template_id: e.target.value })}>
                      <option value="" disabled>
                        Şablon seç
                      </option>
                      {templates.map((x) => (
                        <option key={x.id} value={x.id}>
                          {x.name}
                        </option>
                      ))}
                    </Select>
                  </Field>
                  {chosen && <McpWarning template={chosen} />}
                  {perTeam ? (
                    <Field label="Model" error={errors[`${field}.model`]}>
                      <ModelPicker kind="chat" needsTools value={t.model} onChange={(model) => setTeam(i, { model })} empty="Ortak modeli kullanır" label={`${t.name} modeli`} />
                    </Field>
                  ) : (
                    errors[`${field}.model`] && (
                      <p className="text-sm text-danger">{errors[`${field}.model`]}: ortak modeli belirle veya şablondaki modeli düzelt.</p>
                    )
                  )}
                </div>
              )
            })}
          </div>
          {count < settings.max_teams && (
            <Button onClick={() => setCount(count + 1)}>
              <Plus size={18} /> Takım ekle
            </Button>
          )}
        </div>
      </Section>

      <Section title="Takım modeli">
        <div className="max-w-3xl space-y-5">
          <Field
            label="Ortak model"
            error={!setup.model && setup.teams.some((_, i) => errors[`teams.${i}.model`]) ? 'Model seç' : undefined}
            hint="Şablonunda ayrı model seçilmiş roller dışında bütün takımlar bunu kullanır."
          >
            <ModelPicker kind="chat" needsTools value={setup.model} onChange={(model) => set({ model })} empty="Şablonların modelini kullan" label="Ortak model" />
          </Field>
          <label className="flex items-center justify-between gap-4">
            <span className="font-semibold">Takımlara farklı model ver</span>
            <Switch label="Takımlara farklı model ver" checked={perTeam} onChange={setPerTeam} />
          </label>
          {used.size > 1 && <Notice>Takımlar farklı modeller kullanıyor. Sonuç, görüşlerin gücü kadar modellerin farkını da yansıtabilir.</Notice>}
        </div>
      </Section>

      <Section title="Jüri ve denetçi">
        {noDecision && (
          <div className="mb-4">
            <Notice tone="info">Sağlayıcılarında karar modeli yok. Jüri yalnızca LLM’lerden oluşur, kaynakları da bir LLM denetler.</Notice>
          </div>
        )}
        <JuryFields jury={{ members: setup.jury, auditor: setup.auditor }} onChange={(j) => set({ jury: j.members, auditor: j.auditor })} errors={errors} prompts={false} />
      </Section>

      <Section title="Kurallar">
        <div className="grid max-w-3xl gap-5 sm:grid-cols-3">
          <Field
            label="Kazanma eşiği (%)"
            error={errors['rules.threshold']}
            hint={
              setup.rules.threshold_custom ? (
                <button type="button" className="underline" onClick={() => set({ rules: { ...setup.rules, threshold_custom: false } })}>
                  Varsayılana dön ({percent(usual)})
                </button>
              ) : (
                `${count} takım için varsayılan`
              )
            }
          >
            <NumberInput value={threshold} onChange={(v) => set({ rules: { ...setup.rules, threshold: v, threshold_custom: true } })} />
          </Field>
          <Field label="En az tur" error={errors['rules.min_rounds']}>
            <NumberInput value={setup.rules.min_rounds} onChange={(min_rounds) => set({ rules: { ...setup.rules, min_rounds } })} />
          </Field>
          <Field label="En fazla tur" error={errors['rules.max_rounds']}>
            <NumberInput value={setup.rules.max_rounds} onChange={(max_rounds) => set({ rules: { ...setup.rules, max_rounds } })} />
          </Field>
        </div>
      </Section>

      <Section title="Özet">
        <div className="card max-w-3xl space-y-1">
          <p>
            {count} takım, {setup.jury.length} jüri üyesi, eşik {percent(threshold)}, en fazla {setup.rules.max_rounds} tur.
          </p>
          <p className="text-ink-2">
            Tur başına yaklaşık {runs}, en fazla {runs * setup.rules.max_rounds} agent çalışması. Kaynak denetimi ve web aramaları buna eklenir.
          </p>
        </div>
      </Section>

      {start.error && <ErrorNotice error={start.error} />}
      <ActionBar>
        <Button look="ghost" onClick={() => setSaving(true)}>
          Şablon olarak kaydet
        </Button>
        <Button busy={suggest.isPending} onClick={() => askSuggest(false)}>
          Otomatik oluştur
        </Button>
        <Button
          look="primary"
          busy={start.isPending}
          onClick={() =>
            start.mutate(undefined, {
              onSuccess: ({ id }) => {
                sessionStorage.removeItem(draftKey)
                navigate(`/munazara/${id}/canli`)
              },
              onError: showFirstError,
            })
          }
        >
          Münazarayı başlat
        </Button>
      </ActionBar>

      {saving && <SaveTemplateDialog template={template} setup={ready} onClose={() => setSaving(false)} onSaved={() => {}} />}
      {asking && (
        <Confirm title="Takım bilgilerinin üzerine yazılsın mı?" action="Üzerine yaz" onClose={() => setAsking(null)} onConfirm={() => runSuggest(asking.keepCount)}>
          Yazdığın takım adları, görüşler ve şablon seçimleri öneriyle değişecek.
        </Confirm>
      )}
    </div>
  )
}
