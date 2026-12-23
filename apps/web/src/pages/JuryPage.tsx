import { useState } from 'react'
import { api, fieldErrors, useJury, useSave, type Jury } from '../api'
import { Header } from '../Layout'
import { ActionBar, Button, ErrorNotice, Loaded, Notice, Section, showFirstError, UnsavedGuard } from '../ui'
import { JuryFields } from './JuryFields'

export function JuryPage() {
  return (
    <>
      <Header title="Jüri ve Denetçi" />
      <Loaded query={useJury()}>{(jury) => <JuryForm saved={jury} />}</Loaded>
    </>
  )
}

function JuryForm({ saved }: { saved: Jury }) {
  const [draft, setDraft] = useState<Jury | null>(null)
  const jury = draft ?? saved
  const save = useSave((body: Jury) => api('PUT', '/jury', body), 'jury')
  return (
    <div className="space-y-8">
      <UnsavedGuard dirty={draft !== null} />
      <Notice tone="info">Yeni münazaralar bu kadroyla dolu gelir. Jürinin web erişimi yoktur ve bütün oylar eşittir.</Notice>
      <JuryFields jury={jury} onChange={setDraft} errors={fieldErrors(save.error)} prompts />
      <Section title="Puanlama ölçütleri">
        <table className="card block w-full overflow-hidden sm:table">
          <thead className="text-left text-sm text-ink-2">
            <tr>
              <th className="px-5 py-3 font-medium">Ölçüt</th>
              <th className="px-5 py-3 text-right font-medium">En yüksek puan</th>
            </tr>
          </thead>
          <tbody>
            {[
              ['Argümanın gücü ve mantığı', 35, ''],
              ['Kanıt', 25, ''],
              ['Rakibe verilen cevap', 25, '2. turdan itibaren'],
              ['Jürinin belirttiği eksikleri giderme', 15, '2. turdan itibaren'],
            ].map(([name, max, note]) => (
              <tr key={name} className="border-t border-line">
                <td className="px-5 py-3">
                  {name} {note && <span className="text-sm text-ink-2">({note})</span>}
                </td>
                <td className="px-5 py-3 text-right font-semibold tabular-nums">{max}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Section>
      <ErrorNotice error={save.error} />
      <ActionBar>
        <Button disabled={!draft || save.isPending} onClick={() => (setDraft(null), save.reset())}>
          Değişiklikleri geri al
        </Button>
        <Button look="primary" disabled={!draft} busy={save.isPending} onClick={() => save.mutate(jury, { onSuccess: () => setDraft(null), onError: showFirstError })}>
          Kaydet
        </Button>
      </ActionBar>
    </div>
  )
}
