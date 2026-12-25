import { createContext, type ComponentChildren } from 'preact';
import { useCallback, useContext, useEffect, useState } from 'preact/hooks';
import { api, type Agent } from './api';
import { chosenAgent } from './agent-choice';
import { CopyButton, Dialog } from './components/common';
import { AgentMark, Icon } from './components/Icon';

interface AgentContextValue {
  agents: Agent[]; selected?: Agent; ready: boolean; checking: boolean; error: string;
  select: (id: string) => Promise<void>; refresh: () => Promise<void>; open: () => void;
}
const AgentContext = createContext<AgentContextValue | null>(null);
export function useAgents() {
  const value = useContext(AgentContext);
  if (!value) throw new Error('agent controls require the agent provider');
  return value;
}

const message = (e: unknown) => String(e).replace(/^Error: /, '');

/** The agents installed on this Mac and the one that builds the next design. */
export function AgentProvider({ children }: { children: ComponentChildren }) {
  const [agents, setAgents] = useState<Agent[]>([]);
  const [preferred, setPreferred] = useState('');
  const [ready, setReady] = useState(false);
  const [checking, setChecking] = useState(false);
  const [error, setError] = useState('');
  const [opened, setOpened] = useState(false);
  const refresh = useCallback(async () => {
    setChecking(true); setError('');
    try { setAgents((await api.agents(true)).agents); }
    catch (e) { setError(message(e)); }
    finally { setChecking(false); }
  }, []);
  useEffect(() => {
    let active = true;
    Promise.all([api.agents(), api.preferences()]).then(([{ agents }, p]) => {
      if (!active) return;
      setAgents(agents); setPreferred(p.agent || ''); setReady(true);
    }).catch((e) => { if (active) setError(message(e)); });
    return () => { active = false; };
  }, []);
  const select = async (id: string) => {
    setError('');
    try { setPreferred((await api.saveAgent(id)).agent || ''); setOpened(false); }
    catch (e) { setError(message(e)); }
  };
  const selected = chosenAgent(agents, preferred);
  return <AgentContext.Provider value={{ agents, selected, ready, checking, error, select, refresh, open: () => setOpened(true) }}>
    {children}
    {opened && <Dialog title="Choose an agent" onClose={() => setOpened(false)} class="model-picker">
      <p class="dialog-intro">Any agent installed on this Mac can build your design. It uses its own sign-in and models.</p>
      <AgentList/>
    </Dialog>}
  </AgentContext.Provider>;
}

const icons: Record<string, string> = { claude: 'claude', codex: 'openai', antigravity: 'google-gemini', opencode: 'opencode' };
export function AgentIcon({ id, size = 24 }: { id?: string; size?: number }) {
  if (id === 'pi') return <AgentMark size={size}/>;
  return id && icons[id]
    ? <img class="model-icon" src={`/model-icons/${icons[id]}.svg`} width={size} height={size} alt=""/>
    : <span class="model-icon model-icon-fallback" style={{ width: size, height: size }}><Icon name="terminal" size={Math.max(14, size - 7)}/></span>;
}

export function AgentButton({ compact = false, disabled = false }: { compact?: boolean; disabled?: boolean }) {
  const { selected, open, ready } = useAgents();
  const name = selected?.name || 'Agent';
  return <button type="button" class={`agent-button ${compact ? 'compact' : ''}`} onClick={open} disabled={disabled || !ready} aria-haspopup="dialog" aria-label={`Agent: ${name}`} title={disabled ? `${name} is working. Close it to choose another agent.` : `Built by ${name}`}>
    <AgentIcon id={selected?.id} size={20}/>{!compact && <strong>{name}</strong>}<Icon name="chevron" size={compact ? 10 : 13} class="model-chevron"/>
  </button>;
}

/** Installed agents first, then the supported ones that could be added. */
export function AgentList() {
  const { agents, selected, select, refresh, checking, error } = useAgents();
  const installed = agents.filter((a) => a.installed);
  const missing = agents.filter((a) => !a.installed);
  return <div class="agent-list">
    <div class="model-picker-info"><span role="status">{checking ? 'Looking for agents…' : `${installed.length} ready on this Mac`}</span><button type="button" class="text-button" onClick={refresh} disabled={checking}><Icon name="refresh" size={13}/>Check again</button></div>
    {error && <p class="inline-error" role="alert">{error}</p>}
    {installed.map((a) => <button type="button" key={a.id} class={`model-row ${a.id === selected?.id ? 'selected' : ''}`} aria-pressed={a.id === selected?.id} onClick={() => void select(a.id)}>
      <AgentIcon id={a.id} size={27}/><span><strong>{a.name}</strong><small>Opens in Studio’s terminal<span class="model-id" title={a.bin}>{a.version}</span></small></span>{a.id === selected?.id && <Icon name="check" size={17}/>}
    </button>)}
    {missing.length > 0 && <><h3 class="agent-list-heading">Not installed</h3>{missing.map((a) => <div key={a.id} class="agent-missing">
      <AgentIcon id={a.id} size={27}/><span><strong>{a.name}</strong><code>{a.install}</code></span><CopyButton text={a.install} label="Copy"/>
    </div>)}</>}
  </div>;
}
