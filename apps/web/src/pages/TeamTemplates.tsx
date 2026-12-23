import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { api, useSave, useTeamTemplates, type TeamTemplate } from '../api'
import { modelName } from '../format'
import { Header } from '../Layout'
import { Button, buttonClass, Confirm, Empty, ErrorNotice, Loaded, Menu } from '../ui'

export function TeamTemplates() {
  const query = useTeamTemplates()
  const navigate = useNavigate()
  const [deleting, setDeleting] = useState<TeamTemplate | null>(null)
  const remove = useSave((id: string) => api('DELETE', `/team-templates/${id}`), 'team-templates')
  const copy = useSave((t: TeamTemplate) => api('POST', '/team-templates', { ...t, name: `${t.name} (kopya)` }), 'team-templates')
  const restore = useSave(() => api('POST', '/team-templates/restore'), 'team-templates')
  const create = (
    <Link to="/takim-sablonlari/yeni" className={buttonClass('primary')}>
      Yeni şablon
    </Link>
  )
  const restoreButton = (
    <Button busy={restore.isPending} onClick={() => restore.mutate()}>
      Hazır şablonları geri yükle
    </Button>
  )
  return (
    <>
      <Header title="Takım Şablonları" />
      <Loaded query={query}>
        {(list) =>
          list.length === 0 ? (
            <Empty title="Takım şablonu yok" action={<>{create}{restoreButton}</>}>
              Şablonlar bir takımın liderini, alt agent’larını ve prompt’larını belirler. Münazara başlatmak için en az bir şablon gerekir.
            </Empty>
          ) : (
            <div className="space-y-6">
              <div className="flex flex-wrap items-center justify-between gap-4">
                <p className="text-ink-2">Değişiklikler yalnızca yeni münazaraları etkiler.</p>
                <div className="flex flex-wrap gap-3">
                  {list.length < 4 && restoreButton}
                  {create}
                </div>
              </div>
              <ErrorNotice error={copy.error ?? restore.error} />
              <ul className="divide-y divide-line">
                {list.map((t) => (
                  <li key={t.id} className="relative flex items-start gap-3 py-5">
                    <div className="min-w-0 flex-1">
                      <Link to={`/takim-sablonlari/${t.id}`} className="text-lg font-semibold after:absolute after:inset-0">
                        {t.name}
                      </Link>
                      <p className="mt-0.5 text-ink-2">{t.description}</p>
                      <p className="mt-2 text-sm">
                        {t.agents.length} alt agent: {t.agents.map((a) => a.name).join(', ')}
                      </p>
                      <p className="mt-0.5 text-sm text-ink-2">Varsayılan model: {t.model ? modelName(t.model) : 'münazarada seçilir'}</p>
                    </div>
                    <div className="relative z-[1]">
                      <Menu
                        label={`İşlemler: ${t.name}`}
                        items={[
                          { label: 'Düzenle', onSelect: () => navigate(`/takim-sablonlari/${t.id}`) },
                          { label: 'Kopyala', onSelect: () => copy.mutate(t) },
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
      {deleting && (
        <Confirm title="Şablon silinsin mi?" action="Sil" busy={remove.isPending} error={remove.error} onClose={() => setDeleting(null)} onConfirm={() => remove.mutate(deleting.id, { onSuccess: () => setDeleting(null) })}>
          “{deleting.name}” kalıcı olarak silinir. Başlamış münazaralar kendi kopyalarını kullandığı için etkilenmez.
        </Confirm>
      )}
    </>
  )
}
