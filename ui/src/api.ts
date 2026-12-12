import type { Activity } from './activity';

export interface Project {
  id: string; name: string; slug: string; designSystemId?: string; skillId?: string;
  entryFile?: string; createdAt: string; updatedAt: string;
}
export interface FileEntry { name: string; path: string; size: number; kind: string; mime?: string }
export interface DesignSystem {
  id: string; name: string; category?: string; description?: string; slug: string;
  source?: string; hasPreview: boolean; files?: string[];
}
export interface SystemContext {
  id: string; name: string; designMd: string; tokensCss?: string; usageMd?: string;
}
export interface Skill { id: string; name: string; description?: string; mode?: string; hasScripts: boolean }
export interface Message { id: string; conversationId: string; role: string; content: string; createdAt: string }
export interface Conversation { id: string; title: string; projectId: string }
export type TodoStatus = 'pending' | 'in_progress' | 'completed';
export interface Todo { content: string; status: TodoStatus }
export interface Render {
  viewport: 'web' | 'desktop' | 'mobile' | string; path?: string; image: string;
  overflowX?: boolean; errors?: number; slide?: number; at?: number;
}
export type CritiqueRole = 'designer' | 'critic' | 'brand' | 'a11y' | 'copy';
export type CritiqueDecision = 'revise' | 'ship' | 'ship_with_issues';
export interface CritiquePanelist { role: CritiqueRole; score?: number; notes: string; mustFix: string[] }
export interface JuryReview { model: string; scores: { design: number; usability: number; creativity: number; content: number }; overall: number; verdict: string; issues: string[] }
export interface Critique { round: number; composite: number; selfComposite?: number; decision: CritiqueDecision; signatureMoment?: string; panelists: CritiquePanelist[]; jury?: JuryReview }
export interface Run {
  id: string; projectId: string; conversationId?: string;
  status: 'running' | 'succeeded' | 'failed' | 'canceled'; error?: string; startedAt: string;
  todos?: Todo[]; renders?: Render[]; critiques?: Critique[];
}
export interface PiRuntime { bin: string; version?: string; minVersion: string; supported: boolean; error?: string }
/** piBin is set only when the detected pi is supported; pi holds the details. */
export interface Health { ok: boolean; piBin: string; pi: PiRuntime; projectRoot: string; designSystems: number; skills: number }
/** One saved state of a project's files, recorded after each pi turn. */
export interface ArtifactVersion { n: number; runId?: string; messageId?: string; label?: string; entry?: string; createdAt: string; changed: string[]; removed?: string[]; files: string[] }
export interface AgentModel { id: string; provider: string; name: string; reasoning: boolean; contextWindow?: number }
export interface ModelCatalog { models: AgentModel[]; current?: AgentModel; thinkingLevels: string[] }
export interface Connection { available: boolean; config: Record<string, unknown> }
export interface KnowledgeSource { id: string; name: string; url: string; documentUrl?: string; note: string; group?: string; useFor?: string; license?: string; installedHash?: string; previousHash?: string; availableHash?: string; checkedAt?: string; updated: boolean; error?: string }
/** One entry in the refreshable gallery index. Browsing is an external link, never a local fetch. */
export interface ReferenceGallery { name: string; url: string }
export interface ReferenceGalleryIndex { galleries: ReferenceGallery[]; refreshedAt?: string }
/** A user-owned pin, kept separately from the gallery index. The server owns the preview raster. */
export interface SavedReference { id: string; title: string; url: string; source: string; note: string; hasPreview: boolean }
export interface SaveReferenceInput { title: string; url: string; source: string; note: string; preview?: string }
export interface AgentEvent {
  version?: number; contentIndex?: number; seq: number; runId: string; at: number; type: string; text?: string; tool?: string; toolCallId?: string; args?: Record<string, unknown>; isError?: boolean;
  output?: string; durationMs?: number; data?: any;
  todos?: Todo[]; render?: Render; critique?: Critique;
}

async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, { ...init, headers: { 'Content-Type': 'application/json', ...init?.headers } });
  const contentType = res.headers.get('content-type') || '';
  if (!contentType.includes('application/json')) throw new Error('The workspace is unavailable. Reopen the app and try again.');
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || `Request failed (${res.status}). Please try again.`);
  return data as T;
}
const json = (body: unknown, method = 'POST') => ({ method, body: JSON.stringify(body) });
const projectPath = (id: string) => `/api/projects/${encodeURIComponent(id)}`;
export const api = {
  health: (recheck = false) => req<Health>(`/api/health${recheck ? '?recheck=1' : ''}`),
  activity: () => req<{ activities: Activity[]; projects: string }>('/api/activity'),
  runLog: (id: string, after = 0) => req<{ events: AgentEvent[] }>(`/api/runs/${encodeURIComponent(id)}/log?after=${after}`),
  runActivity: (id: string) => req<{ activity: Activity }>(`/api/runs/${encodeURIComponent(id)}/activity`),
  respondUI: (id: string, body: { id: string; value?: string; confirmed?: boolean; cancelled?: boolean }) => req(`/api/runs/${encodeURIComponent(id)}/ui-response`, json(body)),
  connection: () => req<Connection>('/api/connection'),
  knowledge: () => req<{ sources: KnowledgeSource[] }>('/api/knowledge'),
  syncKnowledge: () => req<{ sources: KnowledgeSource[] }>('/api/knowledge/sync', { method: 'POST' }),
  rollbackKnowledge: (id: string) => req<KnowledgeSource>(`/api/knowledge/${encodeURIComponent(id)}/rollback`, { method: 'POST' }),
  referenceGalleries: () => req<ReferenceGalleryIndex>('/api/reference-galleries'),
  refreshReferenceGalleries: () => req<ReferenceGalleryIndex>('/api/reference-galleries/refresh', { method: 'POST' }),
  savedReferences: () => req<{ references: SavedReference[] }>('/api/saved-references'),
  saveReference: (body: SaveReferenceInput) => req<SavedReference>('/api/saved-references', json(body)),
  deleteReference: (id: string) => req<{ ok: true }>(`/api/saved-references/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  preferences: () => req<{ model: string; thinking: string }>('/api/preferences'),
  savePreferences: (p: { model: string; thinking: string }) => req<{ model: string; thinking: string }>('/api/preferences', json(p, 'PUT')),
  models: (refresh = false) => req<ModelCatalog>(`/api/models${refresh ? '?refresh=1' : ''}`),
  thinkingLevels: (model: string) => req<{ levels: string[] }>(`/api/models/thinking?model=${encodeURIComponent(model)}`),
  projects: () => req<{ projects: Project[] }>('/api/projects'),
  selectProject: (projectId: string) => req<{ projectId: string }>('/api/active-project', json({ projectId }, 'PUT')),
  createProject: (body: { name: string; designSystemId?: string; skillId?: string; template?: { html: string; canReuse: boolean } }) =>
    req<{ project: Project; conversationId: string }>('/api/projects', json(body)),
  project: (id: string) => req<{ project: Project; conversations: Conversation[] }>(projectPath(id)),
  updateProject: (p: Project) => req<{ project: Project }>(projectPath(p.id), json(pickProject(p), 'PATCH')),
  deleteProject: (id: string) => req<{ deleted: string }>(projectPath(id), { method: 'DELETE' }),
  files: (id: string) => req<{ files: FileEntry[] }>(`${projectPath(id)}/files`),
  versions: (id: string) => req<{ versions: ArtifactVersion[] }>(`${projectPath(id)}/versions`),
  restoreVersion: (id: string, n: number) => req<{ version: ArtifactVersion }>(`${projectPath(id)}/versions/${n}/restore`, { method: 'POST' }),
  file: (id: string, path: string) => req<{ content: string }>(`${projectPath(id)}/file?path=${encodeURIComponent(path)}`),
  writeFile: (id: string, path: string, content: string) => req(`${projectPath(id)}/file`, json({ path, content }, 'PUT')),
  conversations: (id: string) => req<{ conversations: Conversation[] }>(`${projectPath(id)}/conversations`),
  createConversation: (id: string) => req<{ conversation: Conversation }>(`${projectPath(id)}/conversations`, json({ title: 'New conversation' })),
  messages: (id: string) => req<{ messages: Message[] }>(`/api/conversations/${encodeURIComponent(id)}/messages`),
  chat: (id: string, body: Record<string, unknown>) => req<{ runId: string }>(`${projectPath(id)}/chat`, json(body)),
  runs: (id: string) => req<{ runs: Run[] }>(`${projectPath(id)}/runs`),
  run: (id: string) => req<{ run: Run }>(`/api/runs/${encodeURIComponent(id)}`),
  cancelRun: (id: string) => req(`/api/runs/${encodeURIComponent(id)}/cancel`, { method: 'POST' }),
  systems: () => req<{ designSystems: DesignSystem[] }>('/api/design-systems'),
  system: (id: string) => req<SystemContext>(`/api/design-systems/${encodeURIComponent(id)}/context`),
  skills: () => req<{ skills: Skill[] }>('/api/skills'),
  skillDocument: (id: string) => req<{ content: string }>(`/api/skills/${encodeURIComponent(id)}/document`),
};
function pickProject(p: Project) { return { name: p.name, designSystemId: p.designSystemId || '', skillId: p.skillId || '' }; }

export function subscribeRun(runId: string, after: number, onEvent: (event: AgentEvent) => void, onSnapshot: (a: Activity) => void, onConnection: (connected: boolean) => void) {
  const es = new EventSource(`/api/runs/${encodeURIComponent(runId)}/events?after=${after}`);
  es.onopen = () => onConnection(true); es.onerror = () => onConnection(false);
  for (const type of ['starting', 'finishing', 'context', 'design_route', 'text', 'message_start', 'message_end', 'thinking', 'tool', 'tool_update', 'tool_end', 'turn', 'model', 'done', 'run_failed', 'error', 'canceled', 'stderr', 'todos', 'render', 'critique', 'retry', 'retry_end', 'compaction_start', 'compaction_end', 'attention', 'attention_resolved', 'extension_ui', 'session_update']) {
    es.addEventListener(type, ((e: MessageEvent) => { if (e.data) { try { onEvent(JSON.parse(e.data)); } catch { /* native transport error, not a protocol event */ } } }) as EventListener);
  }
  es.addEventListener('snapshot', ((e: MessageEvent) => { try { onSnapshot(JSON.parse(e.data)); } catch { /* reconnect retrieves a fresh projection */ } }) as EventListener);
  es.addEventListener('stream_end', () => es.close());
  return () => es.close();
}

export function previewURL(id: string, entry = 'index.html') {
  return `/preview/${encodeURIComponent(id)}/${entry.split('/').map(encodeURIComponent).join('/')}`;
}
/** A saved version is served beside the live preview, so relative links stay inside it. */
export function versionPreviewURL(id: string, n: number, entry = 'index.html') {
  return `/preview/${encodeURIComponent(id)}/@v/${n}/${entry.split('/').map(encodeURIComponent).join('/')}`;
}
export function versionDownloadURL(id: string, n: number) {
  return `/api/projects/${encodeURIComponent(id)}/versions/${n}/download`;
}
export function projectExportURL(id: string) { return `${projectPath(id)}/export`; }
export function referencePreviewURL(id: string) { return `/api/saved-references/${encodeURIComponent(id)}/preview`; }
