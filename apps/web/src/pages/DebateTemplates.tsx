import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { api, useDebateTemplates, useSave, type DebateTemplate } from '../api'
import { TeamMark } from '../debate/team'
import { Header } from '../Layout'
import { Button, buttonClass, Confirm, Dialog, Empty, ErrorNotice, Field, Input, Loaded, Menu, Textarea } from '../ui'

export function DebateTemplates() {
  const navigate = useNavigate()
  const [deleting, setDeleting] = useState<DebateTemplate | null>(null)
  const [renaming, setRenaming] = useState<DebateTemplate | null>(null)
  const remove = useSave((id: string) => api('DELETE', `/debate-templates/${id}`), 'debate-templates')
  const create = (
    <Link to="/yeni" className={buttonClass('primary')}>
      Yeni kurulum hazırla
    </Link>
  )
  return (
    <>
      <Header title="Münazara Şablonları" />
      <Loaded query={useDebateTemplates()}>
        {(list) =>
          list.length === 0 ? (
            <Empty title="Kayıtlı kurulum yok" action={create}>
              Sık kullandığın takım, jüri ve kural kurulumunu bir kez hazırla, “Şablon olarak kaydet” ile sakla. Sonraki münazaralar bu kurulumla dolu açılır.
            </Empty>
          ) : (
            <div className="space-y-6">
              <div className="flex flex-wrap items-center justify-between gap-4">
                <p className="text-ink-2">Kayıtlı takım, jüri ve kural kurulumların.</p>
                {create}
              </div>
              <ul className="divide-y divide-line">
                {list.map((t) => (
                  <li key={t.id} className="relative flex items-start gap-3 py-5">
                    <div className="min-w-0 flex-1">
                      <Link to={`/yeni?sablon=${t.id}`} className="text-lg font-semibold after:absolute after:inset-0">
                        {t.name}
                      </Link>
                      {t.description && <p className="mt-0.5 text-ink-2">{t.description}</p>}
                      <ul className="mt-2.5 flex flex-wrap gap-x-4 gap-y-1.5 text-sm text-ink-2">
                        {t.setup.teams.map((team, i) => (
                          <li key={i} className="flex items-center gap-2">
                            <TeamMark idx={i} small /> {team.name || 'Adsız takım'}
                          </li>
                        ))}
                      </ul>
                      <p className="mt-2 text-sm text-ink-2">
                        {t.setup.jury.length} jüri üyesi · en fazla {t.setup.rules.max_rounds} tur
                      </p>
                    </div>
                    <div className="relative z-[1]">
                      <Menu
                        label={`İşlemler: ${t.name}`}
                        items={[
                          { label: 'Kullan veya düzenle', onSelect: () => navigate(`/yeni?sablon=${t.id}`) },
                          { label: 'Adını değiştir', onSelect: () => setRenaming(t) },
                          { label: 'Sil', danger: true, onSelect: () => setDeleting(t) },
                        ]}
                      />
                    </div>
                  </li>
                ))}
              </ul>
            </div>
          )
        }
      </Loaded>
      {renaming && <SaveTemplateDialog template={renaming} setup={renaming.setup} onClose={() => setRenaming(null)} />}
      {deleting && (
        <Confirm title="Şablon silinsin mi?" action="Sil" busy={remove.isPending} error={remove.error} onClose={() => setDeleting(null)} onConfirm={() => remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}>
          “{deleting.name}” kalıcı olarak silinir. Bu şablonla başlatılmış münazaralar etkilenmez.
        </Confirm>
      )}
    </>
  )
}

/** Kurulumu yeni şablon olarak kaydeder; template verilirse onu günceller. */
export function SaveTemplateDialog({ template, setup, onClose, onSaved }: { template?: DebateTemplate; setup: DebateTemplate['setup']; onClose: () => void; onSaved?: () => void }) {
  const [name, setName] = useState(template?.name ?? '')
  const [description, setDescription] = useState(template?.description ?? '')
  const save = useSave(
    (asNew: boolean) => {
      const body = { name, description, setup }
      return template && !asNew ? api('PUT', `/debate-templates/${template.id}`, body) : api('POST', '/debate-templates', body)
    },
    'debate-templates',
  )
  const submit = (asNew: boolean) =>
    save.mutate(asNew, {
      onSuccess: () => {
        onSaved?.()
        onClose()
      },
    })
  return (
    <Dialog title={template ? 'Münazara şablonu' : 'Şablon olarak kaydet'} onClose={onClose}>
      <form
        className="space-y-5"
        onSubmit={(e) => {
          e.preventDefault()
          submit(!template)
        }}
      >
        <Field label="Şablon adı" required>
          <Input data-autofocus value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        <Field label="Açıklama">
          <Textarea rows={2} value={description} onChange={(e) => setDescription(e.target.value)} />
        </Field>
        <ErrorNotice error={save.error} />
        <div className="flex flex-wrap justify-end gap-3">
          {template && onSaved && (
            <Button disabled={!name.trim() || save.isPending} onClick={() => submit(true)}>
              Yeni şablon olarak kaydet
            </Button>
          )}
          <Button type="submit" look="primary" busy={save.isPending} disabled={!name.trim()}>
            {template ? 'Şablonu güncelle' : 'Kaydet'}
          </Button>
        </div>
      </form>
    </Dialog>
  )
}
