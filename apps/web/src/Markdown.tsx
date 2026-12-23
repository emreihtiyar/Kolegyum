import { CircleCheck, CircleHelp, CircleX, Unlink } from 'lucide-react'
import ReactMarkdown, { defaultUrlTransform } from 'react-markdown'
import remarkGfm from 'remark-gfm'
import type { Check } from './api'
import { SourceLink } from './SourceLink'

export const checkInfo = {
  supported: { text: 'Destekliyor', icon: CircleCheck, className: 'text-success' },
  rejected: { text: 'Desteklemiyor', icon: CircleX, className: 'text-danger' },
  unreachable: { text: 'Sayfaya erişilemedi', icon: Unlink, className: 'text-warning' },
  unchecked: { text: 'Denetlenemedi', icon: CircleHelp, className: 'text-ink-3' },
}

/** Rapor görüntüleyici. checks verilirse her kaynağın yanına denetim sonucu konur. */
export function Markdown({ text, checks = [] }: { text: string; checks?: Check[] }) {
  // Aynı sayfa birden çok iddiada geçebilir; linkin sırası denetimdeki sırasıyla eşleştirilir.
  const checkAt = (url: string, offset: number) => {
    const own = checks.filter((c) => c.url === url)
    const before = text.slice(0, offset).split(`](${url}`).length - 1
    return own[Math.min(before, own.length - 1)]
  }
  return (
    <div className="markdown">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        urlTransform={(url) => (url.startsWith('mcp://') ? url : defaultUrlTransform(url))}
        components={{
          a({ node, href = '', children }) {
            const check = checkAt(href, node?.position?.start.offset ?? 0)
            const info = check && checkInfo[check.result]
            return (
              <>
                <SourceLink url={href}>{children}</SourceLink>
                {info && (
                  <span role="img" aria-label={`Kaynak denetimi: ${info.text}`} title={`Kaynak denetimi: ${info.text}`} className={`ml-1 inline-block align-[-2px] ${info.className}`}>
                    <info.icon size={15} />
                  </span>
                )}
              </>
            )
          },
          // Modelin yazdığı görsel adresleri okuyanın tarayıcısından istek çıkarmasın.
          img: ({ alt }) => <span>{alt}</span>,
          table: ({ children }) => (
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-sm">{children}</table>
            </div>
          ),
        }}
      >
        {text}
      </ReactMarkdown>
    </div>
  )
}
