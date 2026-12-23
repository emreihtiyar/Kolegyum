import { useQueryClient } from '@tanstack/react-query'
import { Check, Pencil, Trash2, WifiOff, X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { api, useDebate, useSave, type Comment, type Debate } from '../api'
import { RoundView } from '../debate/RoundView'
import { ScoreBoard } from '../debate/ScoreBoard'
import { duration, money, percent, stepNames, steps } from '../format'
import { ActionBar, Badge, Button, buttonClass, Confirm, ErrorNotice, Field, IconButton, Loaded, Notice, Textarea, useNow } from '../ui'

export function Live() {
  const { id = '' } = useParams()
  const query = useDebate(id)
  const connected = useLiveUpdates(id, query.data?.status === 'running')
  return <Loaded query={query}>{(d) => <LiveDebate debate={d} connected={connected} />}</Loaded>
}

/** Sunucudan gelen "değişti" bildirimleriyle münazarayı yeniler. Bağlantı durumunu döndürür. */
function useLiveUpdates(id: string, active: boolean) {
  const client = useQueryClient()
  const [connected, setConnected] = useState(true)
  useEffect(() => {
    if (!active) return
    let source: EventSource
    let timer: ReturnType<typeof setTimeout>
    const open = () => {
      source = new EventSource(`/api/debates/${id}/events`)
      source.onopen = () => setConnected(true)
      source.onmessage = () => client.invalidateQueries({ queryKey: ['debate', id] })
      source.onerror = () => {
        setConnected(false)
        // Tarayıcı ağ kopmasında kendisi dener; sunucu hata döndürdüyse (ör. dağıtım sırasında) bırakır.
        if (source.readyState === EventSource.CLOSED) timer = setTimeout(open, 3000)
      }
    }
    open()
    return () => {
      clearTimeout(timer)
      source.close()
    }
  }, [id, active, client])
  return connected
}

const stepSentences = {
  research: 'Liderler görev dağıtıyor, alt agent’lar araştırıyor.',
  presentation: 'Liderler raporları takım sunumuna dönüştürüyor.',
  audit: 'Denetçi, sunumlardaki kaynakların iddiaları destekleyip desteklemediğine bakıyor.',
  jury: 'Jüri takımları puanlıyor ve yorum yazıyor.',
  decision: 'Yüzdeler hesaplandı, karar hazırlanıyor.',
}

function LiveDebate({ debate: d, connected }: { debate: Debate; connected: boolean }) {
  const [picked, setPicked] = useState<number | null>(null) // null: canlı tur
  const [stopping, setStopping] = useState(false)
  const navigate = useNavigate()
  const running = d.status === 'running'
  const now = useNow(running)
  const round = picked ?? d.current_round
  const max = d.setup.rules.max_rounds
  const path = `/debates/${d.id}`
  const stop = useSave(() => api('POST', `${path}/stop`), 'debate', 'debates')
  const later = useSave((on: boolean) => api(on ? 'PUT' : 'DELETE', `${path}/stop-at-round-end`), 'debate', 'debates')
  const retry = useSave(() => api('POST', `${path}/retry`), 'debate', 'debates')
  useEffect(() => {
    document.title = `Tur ${d.current_round}: ${d.topic} · Kolegyum`
  }, [d.current_round, d.topic])

  return (
    <div className="space-y-6">
      <header className="flex items-start gap-3">
        <Link to="/" aria-label="Münazaralara dön" title="Münazaralara dön" className="grid size-10 shrink-0 place-items-center rounded-full bg-surface-2 hover:bg-surface-3">
          <X size={20} />
        </Link>
        <div className="min-w-0 flex-1">
          <h1 className="text-xl leading-snug font-bold break-words md:text-2xl">{d.topic}</h1>
          <p className="mt-1 flex flex-wrap gap-x-3 text-sm text-ink-2 tabular-nums">
            <span>
              Tur {d.current_round} / en fazla {max}
            </span>
            <span>{duration(d.created_at, d.finished_at ?? now)}</span>
            <span>{money(d.cost, d.cost_partial)}</span>
            {running && !connected && (
              <span role="status" className="flex items-center gap-1.5 text-warning">
                <WifiOff size={14} aria-hidden /> Bağlantı koptu, yeniden bağlanılıyor
              </span>
            )}
          </p>
        </div>
      </header>

      <nav aria-label="Turlar" className="flex gap-1.5">
        {Array.from({ length: max }, (_, i) => i + 1).map((n) => (
          <button
            key={n}
            type="button"
            disabled={n > d.current_round}
            aria-current={n === round ? 'true' : undefined}
            onClick={() => setPicked(n === d.current_round ? null : n)}
            className="group flex-1 text-left text-xs font-medium text-ink-2 aria-[current]:text-ink disabled:text-ink-3"
          >
            <span className={`mb-1.5 block h-1.5 rounded-full ${n < d.current_round || !running && n === d.current_round ? 'bg-primary' : n === d.current_round ? 'animate-pulse bg-primary' : 'bg-surface-3'}`} />
            <span className="group-aria-[current]:font-bold">Tur {n}</span>
          </button>
        ))}
      </nav>

      {picked !== null ? (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl bg-surface-2 px-4 py-3">
          <p className="font-semibold">Tur {picked} inceleniyor</p>
          <Button look="primary" size="sm" onClick={() => setPicked(null)}>
            {running ? 'Canlı tura dön' : 'Son tura dön'}
          </Button>
        </div>
      ) : (
        <div role="status">
          {d.status === 'completed' && (
            <div className="flex flex-wrap items-center justify-between gap-4 rounded-[20px] bg-success-soft p-5">
              <p className="text-lg font-bold text-success">Münazara bitti: {d.teams[d.winner ?? 0]?.name} kazandı</p>
              <Link to={`/munazara/${d.id}`} className={buttonClass('primary')}>
                Sonucu gör
              </Link>
            </div>
          )}
          {d.status === 'stopped' && (
            <div className="flex flex-wrap items-center justify-between gap-4 rounded-[20px] bg-surface-2 p-5">
              <p className="text-lg font-bold">Karar verilmeden durduruldu</p>
              <Link to={`/munazara/${d.id}`} className={buttonClass('primary')}>
                Kaydı gör
              </Link>
            </div>
          )}
          {d.status === 'error' && (
            <Notice tone="danger">
              <p className="font-semibold">Münazara durdu, devam edilemiyor</p>
              <p className="mt-1 break-words whitespace-pre-wrap first-letter:uppercase">{d.error}</p>
              <p className="mt-1">Sorunu giderdikten sonra yeniden dene; tamamlanan işler tekrarlanmaz.</p>
              <div className="mt-3">
                <Button look="primary" size="sm" busy={retry.isPending} onClick={() => retry.mutate()}>
                  Yeniden dene
                </Button>
              </div>
            </Notice>
          )}
          {running && (
            <>
              <h2 className="text-3xl font-extrabold tracking-tight">{stepNames[d.step]}</h2>
              <p className="mt-1 text-ink-2">{stepSentences[d.step]}</p>
              <Steps debate={d} />
            </>
          )}
        </div>
      )}

      {d.stop_requested && running && (
        <Notice tone="info">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <span>Bu tur tamamlanınca jüri nihai kararını verecek ve münazara bitecek.</span>
            {d.step !== 'decision' && (
              <Button size="sm" busy={later.isPending} onClick={() => later.mutate(false)}>
                Geri al
              </Button>
            )}
          </div>
        </Notice>
      )}
      <ErrorNotice error={later.error ?? retry.error} />

      <ScoreBoard debate={d} round={round} />
      <RoundOutcome debate={d} round={round} />
      <RoundView debate={d} round={round} />

      {running && (
        <>
          <CommentBox debate={d} />
          <ActionBar>
            <Button look="danger" onClick={() => setStopping(true)}>
              Hemen kes
            </Button>
            <Button disabled={d.stop_requested || d.step === 'decision'} busy={later.isPending} onClick={() => later.mutate(true)}>
              {d.stop_requested ? 'Tur sonunda bitecek' : 'Tur sonunda kes'}
            </Button>
          </ActionBar>
        </>
      )}
      {stopping && (
        <Confirm
          title="Münazara hemen kesilsin mi?"
          action="Hemen kes"
          busy={stop.isPending}
          error={stop.error}
          onClose={() => setStopping(false)}
          onConfirm={() => stop.mutate(undefined, { onSuccess: () => navigate(`/munazara/${d.id}`) })}
        >
          Çalışan tüm agent’lar durur ve kazanan belirlenmez. Şimdiye kadarki raporlar ve puanlar saklanır. Bir karar istiyorsan “Tur sonunda kes” seçeneğini kullan.
        </Confirm>
      )}
    </div>
  )
}

function Steps({ debate: d }: { debate: Debate }) {
  const current = steps.indexOf(d.step)
  return (
    <ol className="mt-4 flex flex-wrap gap-2">
      {steps.map((s, i) => (
        <li key={s} aria-current={i === current ? 'step' : undefined}>
          <Badge tone={i < current ? 'success' : i === current ? 'info' : 'neutral'}>
            {i < current ? <Check size={13} aria-label="Tamamlandı" /> : <span>{i + 1}</span>}
            {stepNames[s]}
          </Badge>
        </li>
      ))}
    </ol>
  )
}

/** Tamamlanan turun sonunda verilen karar. */
function RoundOutcome({ debate: d, round }: { debate: Debate; round: number }) {
  const r = d.rounds.find((x) => x.number === round)
  if (!r?.percents || round >= d.current_round) return null
  const top = Math.max(...r.percents.map((p) => p ?? 0))
  const text =
    r.threshold != null && top >= r.threshold
      ? `Eşik aşıldı ama en az ${d.setup.rules.min_rounds} tur gerektiği için Tur ${round + 1} oynandı.`
      : `En yüksek yüzde ${percent(top, 1)}, eşik ${percent(r.threshold)}. Eşik aşılmadığı için Tur ${round + 1} başladı.`
  return <Notice tone="neutral">{text}</Notice>
}

function CommentBox({ debate: d }: { debate: Debate }) {
  const [text, setText] = useState('')
  const send = useSave((body: string) => api('POST', `/debates/${d.id}/comments`, { body }), 'debate')
  const pending = d.comments.filter((c) => c.round > d.current_round)
  const closed = d.stop_requested
    ? 'Münazara bu tur sonunda biteceği için yorum gönderilemez.'
    : d.current_round >= d.setup.rules.max_rounds
      ? 'Bu son tur olduğu için yorum gönderilemez.'
      : null
  return (
    <section className="card space-y-4">
      <form
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault()
          if (text.trim()) send.mutate(text, { onSuccess: () => setText('') })
        }}
      >
        <Field label="Yorum gönder" hint={closed ?? `Yorumun Tur ${d.current_round + 1} başlarken bütün takımlara ve jüriye iletilir.`}>
          <Textarea rows={3} maxLength={4000} disabled={!!closed} value={text} onChange={(e) => setText(e.target.value)} placeholder="Örneğin: Üç yıllık toplam maliyeti de karşılaştırın." />
        </Field>
        <ErrorNotice error={send.error} />
        <div className="flex justify-end">
          <Button type="submit" look="primary" size="sm" busy={send.isPending} disabled={!!closed || !text.trim()}>
            Gönder
          </Button>
        </div>
      </form>
      {pending.map((c) => (
        <PendingComment key={c.id} comment={c} />
      ))}
    </section>
  )
}

function PendingComment({ comment: c }: { comment: Comment }) {
  const [draft, setDraft] = useState<string | null>(null)
  const save = useSave((body: string) => api('PUT', `/comments/${c.id}`, { body }), 'debate')
  const remove = useSave(() => api('DELETE', `/comments/${c.id}`), 'debate')
  return (
    <div className="rounded-2xl bg-surface-2 p-4">
      <div className="flex items-center justify-between gap-2">
        <Badge tone="info">Tur {c.round} başlayınca iletilecek</Badge>
        {draft === null && (
          <div className="flex">
            <IconButton label="Yorumu düzenle" onClick={() => setDraft(c.body)}>
              <Pencil size={16} />
            </IconButton>
            <IconButton label="Yorumu sil" disabled={remove.isPending} onClick={() => remove.mutate()}>
              <Trash2 size={16} />
            </IconButton>
          </div>
        )}
      </div>
      {draft === null ? (
        <p className="mt-2 break-words whitespace-pre-wrap">{c.body}</p>
      ) : (
        <div className="mt-3 space-y-3">
          <Textarea aria-label="Yorum" className="bg-surface" value={draft} onChange={(e) => setDraft(e.target.value)} />
          <div className="flex justify-end gap-2">
            <Button size="sm" look="ghost" onClick={() => setDraft(null)}>
              Vazgeç
            </Button>
            <Button size="sm" look="primary" busy={save.isPending} disabled={!draft.trim()} onClick={() => save.mutate(draft, { onSuccess: () => setDraft(null) })}>
              Kaydet
            </Button>
          </div>
        </div>
      )}
      <ErrorNotice error={save.error ?? remove.error} />
    </div>
  )
}
