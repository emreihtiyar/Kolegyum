import { useState } from 'react'
import { api, fieldErrors, useSave, useSettings, type Settings } from '../api'
import { Header } from '../Layout'
import { ModelPicker } from '../ModelPicker'
import { ActionBar, Button, ErrorNotice, Loaded, Notice, NumberInput, Row, Section, showFirstError, Switch, UnsavedGuard } from '../ui'

export function SettingsPage() {
  return (
    <>
      <Header title="Ayarlar" />
      <Loaded query={useSettings()}>{(data) => <SettingsForm saved={data.settings} defaults={data.defaults} />}</Loaded>
    </>
  )
}

function SettingsForm({ saved, defaults }: { saved: Settings; defaults: Settings }) {
  const [draft, setDraft] = useState<Settings | null>(null)
  const s = draft ?? saved
  const set = (change: Partial<Settings>) => setDraft({ ...s, ...change })
  const save = useSave((body: Settings) => api('PUT', '/settings', body), 'settings')
  const errors = fieldErrors(save.error)
  const number = (label: string, value: number, onChange: (v: number) => void) => <NumberInput aria-label={label} value={value} onChange={onChange} className="sm:w-28 sm:text-right" />
  return (
    <div className="space-y-8">
      <UnsavedGuard dirty={draft !== null} />
      <Section title="Modeller">
        <div className="card space-y-1 py-1">
          <Row title="Web araması modeli" hint="OpenRouter'daki bir model seç. Agent'ların aramaları bu model üzerinden yapılır." error={errors.search_model}>
            <div className="sm:w-80">
              <ModelPicker kind="chat" value={s.search_model} onChange={(search_model) => set({ search_model })} label="Web araması modeli" />
            </div>
          </Row>
          <Row title="“Otomatik oluştur” modeli" hint="Konuya göre takım ve görüş önerir. Seçilmezse münazaradaki ortak model kullanılır." error={errors.suggest_model}>
            <div className="sm:w-80">
              <ModelPicker kind="chat" value={s.suggest_model} onChange={(suggest_model) => set({ suggest_model })} label="Otomatik oluşturma modeli" />
            </div>
          </Row>
        </div>
        {!s.search_model && (
          <div className="mt-3">
            <Notice>Web araması modeli seçilmediği için agent'lar arama yapamaz; yalnızca adresini bildikleri sayfaları okuyabilirler.</Notice>
          </div>
        )}
      </Section>
      <Section title="Turlar ve takımlar">
        <div className="card py-1">
          <Row title="En az tur" hint="Eşik daha erken aşılsa bile bu kadar tur oynanır. 2'den az olamaz." error={errors.min_rounds}>
            {number('En az tur', s.min_rounds, (min_rounds) => set({ min_rounds }))}
          </Row>
          <Row title="En fazla tur" hint="Bu tura gelindiğinde öndeki takım kazanır." error={errors.max_rounds}>
            {number('En fazla tur', s.max_rounds, (max_rounds) => set({ max_rounds }))}
          </Row>
          <Row title="Takım sayısı üst sınırı" hint="En fazla 8." error={errors.max_teams}>
            {number('Takım sayısı üst sınırı', s.max_teams, (max_teams) => set({ max_teams }))}
          </Row>
        </div>
      </Section>
      <Section title="Kazanma eşikleri">
        <div className="card py-1">
          {Object.keys(s.thresholds).map((n) => (
            <Row key={n} title={`${n} takım`} error={errors[`thresholds.${n}`]}>
              <div className="flex items-center gap-2">
                <span className="text-ink-2">%</span>
                {number(`${n} takım için eşik`, s.thresholds[n]!, (v) => set({ thresholds: { ...s.thresholds, [n]: v } }))}
              </div>
            </Row>
          ))}
        </div>
      </Section>
      <Section title="Tıkanma kuralı">
        <div className="card py-1">
          <Row title="Puanlar değişmiyorsa bitir" hint="Art arda iki turda yüzdeler neredeyse aynı kalırsa öndeki takım kazanır.">
            <Switch label="Puanlar değişmiyorsa bitir" checked={s.stagnation} onChange={(stagnation) => set({ stagnation })} />
          </Row>
          {s.stagnation && (
            <Row title="Değişim sınırı" hint="Her takımın yüzdesi bundan az değişirse tıkanma sayılır." error={errors.stagnation_points}>
              <div className="flex items-center gap-2">
                {number('Değişim sınırı', s.stagnation_points, (stagnation_points) => set({ stagnation_points }))}
                <span className="text-ink-2">puan</span>
              </div>
            </Row>
          )}
        </div>
      </Section>
      <ErrorNotice error={save.error} />
      <ActionBar>
        <Button look="ghost" onClick={() => setDraft({ ...defaults, suggest_model: s.suggest_model, search_model: s.search_model })}>
          Varsayılan kurallara dön
        </Button>
        <Button disabled={!draft || save.isPending} onClick={() => (setDraft(null), save.reset())}>
          Değişiklikleri geri al
        </Button>
        <Button look="primary" disabled={!draft} busy={save.isPending} onClick={() => save.mutate(s, { onSuccess: () => setDraft(null), onError: showFirstError })}>
          Kaydet
        </Button>
      </ActionBar>
    </div>
  )
}
