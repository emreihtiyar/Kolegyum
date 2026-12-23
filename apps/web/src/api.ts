import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

export type ModelRef = { provider_id: string; model_id: string; provider_name?: string }
export type ModelKind = 'chat' | 'decision'
export type McpRef = { id: string; name?: string }
export type Agent = { name: string; prompt: string; model: ModelRef | null; tools: string[]; mcp?: McpRef[] }
export type Juror = { name: string; kind: ModelKind; model: ModelRef | null; prompt: string }
export type Auditor = { kind: ModelKind; model: ModelRef | null; prompt: string; accept_limit: number }
export type Jury = { members: Juror[]; auditor: Auditor }

export type Settings = {
  min_rounds: number
  max_rounds: number
  max_teams: number
  thresholds: Record<string, number>
  stagnation: boolean
  stagnation_points: number
  suggest_model: ModelRef | null
  search_model: ModelRef | null
}

export type TeamSetup = {
  name: string
  side: string
  template_id: string
  model: ModelRef | null
  template_name?: string
  leader?: Agent
  agents?: Agent[]
}
export type Rules = { threshold: number; threshold_custom: boolean; min_rounds: number; max_rounds: number }
export type Setup = {
  topic: string
  context: string
  model: ModelRef | null
  teams: TeamSetup[]
  jury: Juror[]
  auditor: Auditor
  rules: Rules
  search_model?: ModelRef | null
}

export type Provider = {
  id: string
  name: string
  base_url: string
  kind: ModelKind | 'both'
  token_hint: string
  status: 'unknown' | 'ok' | 'bad_token' | 'unreachable' | 'unsupported'
  status_message: string
  models_refreshed_at: string | null
  model_count: number
}
export type Model = {
  provider_id: string
  provider_name: string
  model_id: string
  name: string
  kind: ModelKind
  context_length: number | null
  price_in: number | null
  price_out: number | null
  supports_tools: boolean | null
  manual: boolean
}

export type McpServer = {
  id: string
  name: string
  url: string
  auth: 'none' | 'token' | 'oauth'
  header: string
  client_id: string
  secret_hint: string
  status: 'unknown' | 'ok' | 'needs_login' | 'needs_auth' | 'bad_token' | 'error'
  status_message: string
  tools: { name: string; title: string; description: string; read_only: boolean; enabled: boolean }[]
  refreshed_at: string | null
}
export const openTools = (s: McpServer) => s.tools.filter((t) => t.enabled)
export type ToolCall = { id: string; server: string; tool: string; arguments: string; result: string; failed: boolean }

/** Sunucuda kod olarak tanımlı araç ve kullanıcının ayarları */
export type AccessKey = { id: string; name: string; hint: string; created_at: string; last_used_at: string | null }
export type Tool = {
  id: string
  name: string
  description: string
  limit: number
  key: { label: string; hint: string; url: string } | null
  options: { id: string; label: string; hint: string; choices: { value: string; label: string }[] }[]
  search_model: boolean
  ready: boolean
  values: Record<string, string>
  secret_hint: string
  status: 'unknown' | 'ok' | 'bad_key' | 'no_credit' | 'error'
  status_message: string
}

export type TeamTemplate = {
  id: string
  name: string
  description: string
  model: ModelRef | null
  leader: Agent
  agents: Agent[]
}
export type DebateTemplate = { id: string; name: string; description: string; setup: Setup; updated_at: string }

export type Team = {
  idx: number
  name: string
  side: string
  percent: number | null
  withdrawn_round: number | null
  withdraw_reason: string
}
export type Status = 'running' | 'completed' | 'stopped' | 'error'
export type Step = 'research' | 'presentation' | 'audit' | 'jury' | 'decision'
export type EndReason = 'threshold' | 'withdrawn' | 'stagnation' | 'max_rounds' | 'user' | 'stopped'

type DebateBase = {
  id: string
  topic: string
  status: Status
  step: Step
  current_round: number
  threshold: number
  stop_requested: boolean
  winner: number | null
  end_reason: EndReason | null
  error: string | null
  cost: number
  cost_partial: boolean
  created_at: string
  finished_at: string | null
  teams: Team[]
}
export type DebateItem = DebateBase

export type Run = {
  id: string
  round: number
  team_idx: number
  kind: 'plan' | 'research' | 'presentation'
  agent_idx: number
  role: string
  model: string
  status: 'waiting' | 'running' | 'done' | 'failed'
  task: string
  activity: string
  summary: string
  plan: { decision: 'continue' | 'revise' | 'withdraw'; position: string; reason: string; briefing: string } | null
  searches: string[]
  source_count: number
  call_count: number
  error: string
}
export type Report = Omit<Run, 'source_count' | 'call_count'> & {
  tool_calls: ToolCall[]
  debate_id: string
  report: string
  sources: { url: string; title: string; read: boolean }[]
  finished_at: string | null
}
export type Round = { number: number; percents: (number | null)[] | null; threshold: number | null; cost: number; finished_at: string | null }
export type Check = {
  round: number
  team_idx: number
  idx: number
  claim: string
  url: string
  title: string
  result: 'supported' | 'rejected' | 'unreachable' | 'unchecked'
  probability: number | null
  note: string
}
export type Score = {
  team: number
  argument: number
  evidence: number
  rebuttal: number | null
  gaps: number | null
  total: number
  percent: number
  strengths: string
  weaknesses: string
}
export type Evaluation = { round: number; juror_idx: number; status: 'running' | 'done' | 'failed'; scores: Score[]; error: string }
export type Comment = { id: string; round: number; body: string; created_at: string }
export type Verdict = {
  why: string
  decisive: string[] | null
  teams: { team: number; strongest: string; weaknesses: string }[] | null
  disagreements: string
}
export type Debate = DebateBase & {
  setup: Setup & { rules: Rules }
  verdict: Verdict | null
  rounds: Round[]
  runs: Run[]
  checks: Check[]
  evaluations: Evaluation[]
  comments: Comment[]
}
export type Stats = {
  active: number
  cost: number
  cost_partial: boolean
  avg_rounds: number
  models: { model_id: string; played: number; won: number }[]
}

export type FieldErrors = Record<string, string>

export class ApiError extends Error {
  status: number
  fields: FieldErrors
  constructor(status: number, message: string, fields: FieldErrors = {}) {
    super(message)
    this.status = status
    this.fields = fields
  }
}

export async function api<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch('/api' + path, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, 'Sunucuya ulaşılamıyor. Bağlantını kontrol edip yeniden dene.')
  }
  const text = await res.text()
  let data: unknown
  try {
    data = text ? JSON.parse(text) : undefined
  } catch {
    // nginx'in HTML hata sayfası
  }
  if (!res.ok) {
    const e = data as { error?: string; fields?: { field: string; message: string }[] } | undefined
    const fields = Object.fromEntries((e?.fields ?? []).map((f) => [f.field, f.message]))
    throw new ApiError(res.status, e?.error ?? `Sunucu şu anda cevap veremiyor (${res.status})`, fields)
  }
  return data as T
}

/** Bir hatanın alan bazındaki açıklamaları; alan hatası değilse boş. */
export const fieldErrors = (e: unknown): FieldErrors => (e instanceof ApiError ? e.fields : {})

const query = <T,>(key: unknown[], path: string) => ({ queryKey: key, queryFn: () => api<T>('GET', path) })

export const useMeta = () => useQuery({ ...query<{ encryption_ready: boolean }>(['meta'], '/meta'), staleTime: Infinity })
export const useProviders = () => useQuery(query<Provider[]>(['providers'], '/providers'))
export const useModels = () => useQuery({ ...query<Model[]>(['models'], '/models'), staleTime: 60_000 })
export const useMcp = () => useQuery(query<McpServer[]>(['mcp'], '/mcp'))
export const useAccessKeys = () => useQuery(query<AccessKey[]>(['access-keys'], '/access-keys'))
export const useTools = () => useQuery(query<Tool[]>(['tools'], '/tools'))
export const useTeamTemplates = () => useQuery(query<TeamTemplate[]>(['team-templates'], '/team-templates'))
export const useDebateTemplates = () => useQuery(query<DebateTemplate[]>(['debate-templates'], '/debate-templates'))
export const useJury = () => useQuery(query<Jury>(['jury'], '/jury'))
export const useSettings = () => useQuery(query<{ settings: Settings; defaults: Settings }>(['settings'], '/settings'))
export const useStats = () => useQuery(query<Stats>(['debates', 'stats'], '/debates/stats'))
export const useReport = (id: string) => useQuery(query<Report>(['report', id], `/reports/${id}`))
export const useDebates = () => useQuery({ ...query<DebateItem[]>(['debates', 'list'], '/debates'), refetchInterval: 15_000 })
export const useDebate = (id: string) =>
  useQuery({
    ...query<Debate>(['debate', id], `/debates/${id}`),
    enabled: id !== '',
    // Canlı bildirim kaçarsa (ör. sunucu yenilenirken) ekran yine de güncel kalır.
    refetchInterval: (q) => (q.state.data?.status === 'running' ? 10_000 : false),
  })

/** Sunucuda değişiklik yapar ve verilen anahtarlardaki verileri yeniler. */
export function useSave<In, Out = void>(save: (input: In) => Promise<Out>, ...keys: string[]) {
  const client = useQueryClient()
  return useMutation({
    mutationFn: save,
    onSuccess: () => Promise.all(keys.map((key) => client.invalidateQueries({ queryKey: [key] }))),
  })
}
