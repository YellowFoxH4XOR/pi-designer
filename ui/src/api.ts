import type { Activity } from './activity';

export interface Project {
  id: string; name: string; slug: string; designSystemId?: string; skillId?: string;
  entryFile?: string; createdAt: string; updatedAt: string;
}
/** Live preview of a bundler app (Vite) that the daemon runs on a loopback port. */
export type DevServerState = 'none' | 'waiting' | 'starting' | 'running' | 'failed';
export interface DevServerStatus { state: DevServerState; url?: string; dir?: string; message?: string; error?: string }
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
export interface Health { ok: boolean; projectRoot: string; designSystems: number; skills: number }
/** One saved state of a project's files, one per request to an agent. The latest is updated while the agent works. */
export interface ArtifactVersion { n: number; runId?: string; messageId?: string; label?: string; entry?: string; createdAt: string; changed: string[]; removed?: string[]; files: string[] }
/** A coding agent CLI πDesigner can open in Studio's terminal. */
export interface Agent { id: string; name: string; installed: boolean; bin?: string; version?: string; install: string; docs: string }
export interface TerminalStatus { state: 'none' | 'running' | 'exited'; agent?: string; agentName?: string; conversationId?: string; startedAt?: string; exitCode: number }
export interface Connection { available: boolean; config: Record<string, unknown> }
/** A component library's documentation stored for pi; ready lists the documents available offline. */
export interface LibraryStatus { id: string; name: string; url: string; license: string; note?: string; total: number; failed: number; ready: string[] }
export interface Knowledge { sources: KnowledgeSource[]; libraries: LibraryStatus[] }
export interface KnowledgeSource { id: string; name: string; url: string; documentUrl?: string; note: string; group?: string; useFor?: string; license?: string; installedHash?: string; previousHash?: string; availableHash?: string; checkedAt?: string; updated: boolean; error?: string }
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
  health: () => req<Health>('/api/health'),
  activity: () => req<{ activities: Activity[]; projects: string }>('/api/activity'),
  connection: () => req<Connection>('/api/connection'),
  knowledge: () => req<Knowledge>('/api/knowledge'),
  syncKnowledge: () => req<Knowledge>('/api/knowledge/sync', { method: 'POST' }),
  rollbackKnowledge: (id: string) => req<KnowledgeSource>(`/api/knowledge/${encodeURIComponent(id)}/rollback`, { method: 'POST' }),
  preferences: () => req<{ agent?: string }>('/api/preferences'),
  saveAgent: (agent: string) => req<{ agent?: string }>('/api/preferences', json({ agent }, 'PUT')),
  agents: (recheck = false) => req<{ agents: Agent[] }>(`/api/agents${recheck ? '?recheck=1' : ''}`),
  terminal: (id: string) => req<TerminalStatus>(`${projectPath(id)}/terminal`),
  startTerminal: (id: string, body: { agent: string; conversationId?: string; prompt?: string; viewport?: string }) => req<TerminalStatus>(`${projectPath(id)}/terminal`, json(body)),
  stopTerminal: (id: string) => req<TerminalStatus>(`${projectPath(id)}/terminal`, { method: 'DELETE' }),
  promptTerminal: (id: string, prompt: string) => req(`${projectPath(id)}/terminal/prompt`, json({ prompt })),
  projects: () => req<{ projects: Project[] }>('/api/projects'),
  selectProject: (projectId: string) => req<{ projectId: string }>('/api/active-project', json({ projectId }, 'PUT')),
  createProject: (body: { name: string; designSystemId?: string; skillId?: string }) =>
    req<{ project: Project; conversationId: string }>('/api/projects', json(body)),
  project: (id: string) => req<{ project: Project; conversations: Conversation[] }>(projectPath(id)),
  updateProject: (p: Project) => req<{ project: Project }>(projectPath(p.id), json(pickProject(p), 'PATCH')),
  deleteProject: (id: string) => req<{ deleted: string }>(projectPath(id), { method: 'DELETE' }),
  files: (id: string) => req<{ files: FileEntry[] }>(`${projectPath(id)}/files`),
  devServer: (id: string) => req<DevServerStatus>(`${projectPath(id)}/devserver`),
  versions: (id: string) => req<{ versions: ArtifactVersion[] }>(`${projectPath(id)}/versions`),
  restoreVersion: (id: string, n: number) => req<{ version: ArtifactVersion }>(`${projectPath(id)}/versions/${n}/restore`, { method: 'POST' }),
  file: (id: string, path: string) => req<{ content: string }>(`${projectPath(id)}/file?path=${encodeURIComponent(path)}`),
  writeFile: (id: string, path: string, content: string) => req(`${projectPath(id)}/file`, json({ path, content }, 'PUT')),
  conversations: (id: string) => req<{ conversations: Conversation[] }>(`${projectPath(id)}/conversations`),
  createConversation: (id: string) => req<{ conversation: Conversation }>(`${projectPath(id)}/conversations`, json({ title: 'New conversation' })),
  messages: (id: string) => req<{ messages: Message[] }>(`/api/conversations/${encodeURIComponent(id)}/messages`),
  systems: () => req<{ designSystems: DesignSystem[] }>('/api/design-systems'),
  system: (id: string) => req<SystemContext>(`/api/design-systems/${encodeURIComponent(id)}/context`),
  skills: () => req<{ skills: Skill[] }>('/api/skills'),
  skillDocument: (id: string) => req<{ content: string }>(`/api/skills/${encodeURIComponent(id)}/document`),
};
function pickProject(p: Project) { return { name: p.name, designSystemId: p.designSystemId || '', skillId: p.skillId || '' }; }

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
export function terminalSocketURL(id: string) { return `${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}${projectPath(id)}/terminal/ws`; }
export function projectExportURL(id: string) { return `${projectPath(id)}/export`; }
