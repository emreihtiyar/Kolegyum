import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { createBrowserRouter, Link } from 'react-router'
import { RouterProvider } from 'react-router/dom'
import { ApiError } from './api'
import './index.css'
import { Header, Layout } from './Layout'
import { DebateTemplates } from './pages/DebateTemplates'
import { Debates } from './pages/Debates'
import { JuryPage } from './pages/JuryPage'
import { Live } from './pages/Live'
import { Mcp } from './pages/Mcp'
import { NewDebate } from './pages/NewDebate'
import { Providers } from './pages/Providers'
import { ReportPage } from './pages/ReportPage'
import { Result } from './pages/Result'
import { SettingsPage } from './pages/SettingsPage'
import { TeamTemplateEdit } from './pages/TeamTemplateEdit'
import { TeamTemplates } from './pages/TeamTemplates'
import { buttonClass, Empty } from './ui'

const queryClient = new QueryClient({
  // Bulunamayan kayıt veya hatalı istek yeniden denenmez; yalnızca geçici hatalar denenir.
  defaultOptions: { queries: { retry: (count, e) => count < 2 && (!(e instanceof ApiError) || e.status === 0 || e.status >= 500) } },
})

const Problem = ({ title, text }: { title: string; text: string }) => (
  <>
    <Header title={title} compact />
    <Empty
      title={title}
      action={
        <Link to="/" className={buttonClass('primary')}>
          Münazaralara dön
        </Link>
      }
    >
      {text}
    </Empty>
  </>
)

const router = createBrowserRouter([
  {
    element: <Layout />,
    children: [
      {
        errorElement: <Problem title="Bir şeyler ters gitti" text="Bu sayfa gösterilemedi. Sayfayı yenilemeyi dene." />,
        children: [
          { index: true, element: <Debates /> },
          { path: 'yeni', element: <NewDebate /> },
          { path: 'munazara/:id', element: <Result /> },
          { path: 'munazara/:id/canli', element: <Live /> },
          { path: 'munazara/:id/rapor/:runId', element: <ReportPage /> },
          { path: 'munazara-sablonlari', element: <DebateTemplates /> },
          { path: 'takim-sablonlari', element: <TeamTemplates /> },
          { path: 'takim-sablonlari/:id', element: <TeamTemplateEdit /> },
          { path: 'juri', element: <JuryPage /> },
          { path: 'saglayicilar', element: <Providers /> },
          { path: 'mcp', element: <Mcp /> },
          { path: 'ayarlar', element: <SettingsPage /> },
          { path: '*', element: <Problem title="Sayfa bulunamadı" text="Bu adreste bir sayfa yok." /> },
        ],
      },
    ],
  },
])

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </StrictMode>,
)
