import { Plus, Trash2 } from 'lucide-react'
import type { Auditor, FieldErrors, Juror, Jury, ModelKind } from '../api'
import { ModelPicker } from '../ModelPicker'
import { Badge, Button, Field, IconButton, Input, NumberInput, Notice, Select, Textarea } from '../ui'

const kinds: Record<ModelKind, string> = { chat: 'LLM', decision: 'Karar modeli' }

/** Jüri ve denetçi alanları. Yeni münazarada prompt'lar kapalı gelir, Jüri ekranında açıktır. */
export function JuryFields({ jury, onChange, errors, prompts }: { jury: Jury; onChange: (jury: Jury) => void; errors: FieldErrors; prompts: boolean }) {
  const { members, auditor } = jury
  const setMember = (i: number, change: Partial<Juror>) => onChange({ ...jury, members: members.map((m, j) => (j === i ? { ...m, ...change } : m)) })
  const setAuditor = (change: Partial<Auditor>) => onChange({ ...jury, auditor: { ...auditor, ...change } })
  const chatModels = members.filter((m) => m.kind === 'chat' && m.model).map((m) => m.model!.model_id)
  const add = () => {
    const sample = members.find((m) => m.kind === 'chat')
    let n = members.length + 1
    while (members.some((m) => m.name === `Jüri ${n}`)) n++
    onChange({ ...jury, members: [...members, { name: `Jüri ${n}`, kind: 'chat', model: null, prompt: sample?.prompt ?? 'Tarafsız bir münazara jürisisin. Takımların görüşlerini ne kadar iyi savunduğunu değerlendir.' }] })
  }
  return (
    <div className="space-y-4">
      {errors.jury && (
        <div data-error>
          <Notice tone="danger">{errors.jury}</Notice>
        </div>
      )}
      {chatModels.length > 1 && new Set(chatModels).size === 1 && <Notice tone="info">LLM jüri üyelerinin hepsi aynı modeli kullanıyor. Farklı modeller tek bir modelin eğilimini dengeler.</Notice>}
      <div className="grid gap-4 lg:grid-cols-2">
        {members.map((m, i) => (
          <div key={i} className="card space-y-4">
            <div className="flex items-center justify-between gap-2">
              <Badge>{m.kind === 'chat' ? 'LLM' : 'Karar modeli'}</Badge>
              <IconButton label={`${m.name} üyesini çıkar`} onClick={() => onChange({ ...jury, members: members.filter((_, j) => j !== i) })}>
                <Trash2 size={18} />
              </IconButton>
            </div>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field label="Ad" error={errors[`jury.${i}.name`]}>
                <Input value={m.name} onChange={(e) => setMember(i, { name: e.target.value })} />
              </Field>
              <Field label="Tür" error={errors[`jury.${i}.kind`]}>
                <Select value={m.kind} onChange={(e) => setMember(i, { kind: e.target.value as ModelKind, model: null })}>
                  {Object.entries(kinds).map(([k, text]) => (
                    <option key={k} value={k}>
                      {text}
                    </option>
                  ))}
                </Select>
              </Field>
            </div>
            <Field label="Model" error={errors[`jury.${i}.model`]}>
              <ModelPicker kind={m.kind} value={m.model} onChange={(model) => setMember(i, { model })} label={`${m.name} modeli`} />
            </Field>
            {prompts && (
              <Field label={m.kind === 'chat' ? 'Sistem prompt’u' : 'Puanlama talimatı'} error={errors[`jury.${i}.prompt`]}>
                <Textarea rows={6} value={m.prompt} onChange={(e) => setMember(i, { prompt: e.target.value })} />
              </Field>
            )}
          </div>
        ))}
      </div>
      <Button onClick={add} disabled={members.length >= 9}>
        <Plus size={18} /> Üye ekle
      </Button>

      <div className="card space-y-4">
        <h3 className="text-lg font-bold">Denetçi</h3>
        <p className="text-sm text-ink-2">Sunumlardaki her kaynağı açar ve iddiayı gerçekten destekleyip desteklemediğini kontrol eder.</p>
        <div className="grid gap-4 md:grid-cols-3">
          <Field label="Tür">
            <Select value={auditor.kind} onChange={(e) => setAuditor({ kind: e.target.value as ModelKind, model: null })}>
              <option value="decision">Karar modeli</option>
              <option value="chat">LLM</option>
            </Select>
          </Field>
          <Field label="Model" error={errors['auditor.model']}>
            <ModelPicker kind={auditor.kind} value={auditor.model} onChange={(model) => setAuditor({ model })} label="Denetçi modeli" />
          </Field>
          <Field label="Kaynak kabul sınırı (%)" error={errors['auditor.accept_limit']} hint="Destekleme olasılığı bunun altındaysa kaynak kabul edilmez.">
            <NumberInput value={auditor.accept_limit} onChange={(accept_limit) => setAuditor({ accept_limit })} />
          </Field>
        </div>
        {prompts && (
          <Field label="Talimat" error={errors['auditor.prompt']}>
            <Textarea rows={3} value={auditor.prompt} onChange={(e) => setAuditor({ prompt: e.target.value })} />
          </Field>
        )}
      </div>
    </div>
  )
}
