import { useQuery } from '@tanstack/react-query'
import { useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { useParams } from 'react-router'
import { api, type ToolCall } from './api'
import { Badge, Dialog, Loaded } from './ui'

/** Kaynak linki. mcp:// adresleri bir sayfa değil, münazarada saklanan araç sonucudur; pencerede açılır. */
export function SourceLink({ url, className, children }: { url: string; className?: string; children: ReactNode }) {
  const [open, setOpen] = useState(false)
  if (!url.startsWith('mcp://'))
    return (
      <a href={/^https?:/.test(url) ? url : undefined} target="_blank" rel="noopener noreferrer nofollow" className={className}>
        {children}
      </a>
    )
  return (
    <>
      <button type="button" onClick={() => setOpen(true)} className={className ?? 'text-left underline underline-offset-2'}>
        {children}
      </button>
      {/* Rapor metninin biçimi pencereye geçmesin diye gövdeye çizilir. */}
      {open && createPortal(<ToolCallDialog id={url.slice('mcp://'.length)} onClose={() => setOpen(false)} />, document.body)}
    </>
  )
}

function ToolCallDialog({ id, onClose }: { id: string; onClose: () => void }) {
  const { id: debateId } = useParams()
  const query = useQuery({ queryKey: ['tool-call', debateId, id], queryFn: () => api<ToolCall>('GET', `/debates/${debateId}/tool-calls/${encodeURIComponent(id)}`) })
  return (
    <Dialog title="MCP sonucu" wide onClose={onClose}>
      <Loaded query={query}>
        {(c) => (
          <div className="space-y-4 text-sm">
            <p className="flex flex-wrap items-center gap-2 text-base font-semibold">
              {c.server} · {c.tool} {c.failed && <Badge tone="danger">Hata verdi</Badge>}
            </p>
            <Block title="Agent’ın gönderdiği" text={c.arguments} />
            <Block title="Dönen sonuç" text={c.result} />
          </div>
        )}
      </Loaded>
    </Dialog>
  )
}

const Block = ({ title, text }: { title: string; text: string }) => (
  <div>
    <p className="text-ink-2">{title}</p>
    <pre className="mt-1 rounded-2xl bg-surface-2 p-4 break-words whitespace-pre-wrap">{text}</pre>
  </div>
)
