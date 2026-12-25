import type { ComponentChildren } from 'preact';
import { lazy, Suspense } from 'preact/compat';
import { useCallback, useEffect, useMemo, useRef, useState } from 'preact/hooks';
import { AgentIcon, useAgents } from '../agent-context';
import { api, type ArtifactVersion, type Conversation, type DesignSystem, type FileEntry, type Message, type Project, type TerminalStatus } from '../api';
import { ArtifactCard } from '../components/ArtifactCard';
import { AgentMessage } from '../components/AgentMessage';
import { Composer } from '../components/Composer';
import { Dialog, Empty, IconButton } from '../components/common';
import { AgentMark, Icon, Logo } from '../components/Icon';
import { RichText } from '../components/RichText';
import { PreviewPane, type FileChange } from '../components/PreviewPane';
import { MAX_TARGETS, refinementNote, sameTarget, targetPlace, targetTag, toggleTarget, type RefinementTarget } from '../refinement';
import { SystemPicker } from '../components/SystemPicker';
import { DeleteProjectDialog } from '../components/DeleteProject';
import { parseAssistantText, parseFormAnswers, type ParsedFormAnswers } from '../components/protocol';
import { canLeaveSource, skillNames, type Frame } from '../state';

const TerminalView = lazy(() => import('../components/TerminalView'));

export function Studio({ projectId, systems, onHome, onDelete, onError, initialFrame = 'web', initialConversation = '', activityControl }: {
  projectId: string; systems: DesignSystem[];
  onHome: () => void; onDelete: (p: Project) => Promise<void>; onError: (s: string) => void; initialFrame?: Frame; initialConversation?: string; activityControl?: ComponentChildren;
}) {
  const [project, setProject] = useState<Project | null>(null);
  const [files, setFiles] = useState<FileEntry[]>([]);
  const [changes, setChanges] = useState<FileChange[]>([]);
  const [conversations, setConversations] = useState<Conversation[]>([]);
  const [conversationId, setConversationId] = useState('');
  const [messages, setMessages] = useState<Message[]>([]);
  const [frame, setFrame] = useState<Frame>(initialFrame);
  const [prompt, setPrompt] = useState('');
  const [targets, setTargetState] = useState<RefinementTarget[]>([]);
  const targetsRef = useRef(targets);
  const setTargets = useCallback((next: RefinementTarget[]) => { targetsRef.current = next; setTargetState(next); }, []);
  // Finding a picked element's source line takes a moment; sending waits for it.
  const report = useRef(onError);
  report.current = onError;
  const locating = useRef(new Set<Promise<void>>());
  const selectElement = useCallback((next: RefinementTarget, located?: Promise<Partial<RefinementTarget>>) => {
    const all = targetsRef.current, updated = toggleTarget(all, next);
    if (updated === all) { report.current(`You can refine up to ${MAX_TARGETS} elements at once.`); return; }
    setTargets(updated);
    if (!located || updated.length < all.length) return;
    const work = located.then((place) => setTargets(targetsRef.current.map((t) => sameTarget(t, next) ? { ...t, ...place } : t)), () => {}).finally(() => locating.current.delete(work));
    locating.current.add(work);
  }, []);
  const finishSelecting = useCallback(() => {
    if (!targetsRef.current.length) return;
    setCanvas('open');
    requestAnimationFrame(() => document.getElementById('studio-prompt')?.focus());
  }, []);
  useEffect(() => { setTargets([]); }, [conversationId]);
  const [pickingSystem, setPickingSystem] = useState(false);
  const [renaming, setRenaming] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [name, setName] = useState('');
  const [failure, setFailure] = useState('');
  const [connecting, setConnecting] = useState(false);
  const [versions, setVersions] = useState<ArtifactVersion[]>([]);
  // null shows the live project files; a number shows that saved version.
  const [viewing, setViewing] = useState<number | null>(null);
  const [canvas, setCanvas] = useState<'open' | 'closed' | 'expanded'>('open');
  const { selected: agent } = useAgents();
  const [terminal, setTerminal] = useState<TerminalStatus>({ state: 'none', exitCode: 0 });
  const [showChat, setShowChat] = useState(false);
  const [closing, setClosing] = useState(false);
  const terminalOpen = terminal.state === 'running';
  // An open terminal keeps the project even if another agent is chosen since.
  const terminalName = (terminalOpen ? terminal.agentName : agent?.name) || 'Agent';
  const refreshTerminal = useCallback(() => { api.terminal(projectId).then(setTerminal).catch(() => {}); }, [projectId]);
  useEffect(refreshTerminal, [refreshTerminal]);
  const messagesPane = useRef<HTMLDivElement>(null);
  const follow = useRef(true);
  const conversationTransition = useRef(false);
  const appliedInitialConversation = useRef('');

  // Listings overlap while an agent is writing; an older one must not replace a newer one.
  const listing = useRef({ asked: 0, shown: 0 });
  const loadFiles = useCallback(async () => {
    const list = listing.current, turn = ++list.asked;
    const { files } = await api.files(projectId);
    if (turn < list.shown) return;
    list.shown = turn; setFiles(files);
  }, [projectId]);

  useEffect(() => {
    let active = true;
    Promise.all([api.project(projectId), loadFiles()]).then(([p]) => {
      if (!active) return;
      setProject(p.project); setConversations(p.conversations);
      if (p.conversations[0]) setConversationId(p.conversations.find(c => c.id === initialConversation)?.id || p.conversations[0].id);
    }).catch((e) => { if (active) setFailure(e.message); });
    return () => { active = false; };
  }, [projectId]);

  useEffect(() => {
    if (!conversationId) return;
    let active = true;
    api.messages(conversationId).then((d) => { if (active) setMessages(d.messages); }).catch((e) => { if (active) onError(e.message); });
    return () => { active = false; };
  }, [conversationId]);

  useEffect(() => {
    if (!initialConversation) {
      appliedInitialConversation.current = '';
      return;
    }
    const key = `${projectId}\0${initialConversation}`;
    if (conversationTransition.current || appliedInitialConversation.current === key) return;
    if (conversations.some((c) => c.id === initialConversation)) {
      appliedInitialConversation.current = key;
      setConversationId(initialConversation);
    }
  }, [initialConversation, conversations, projectId, connecting]);
  useEffect(() => {
    let disposed = false, reconnect: number | undefined;
    let socket: WebSocket;
    const connect = () => {
      socket = new WebSocket(`${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}/api/projects/${encodeURIComponent(projectId)}/watch`);
      socket.onmessage = (e) => {
        try {
          const event = JSON.parse(e.data);
          // Files written before the watcher was listening are only found by listing on hello.
          if (event.type !== 'changed' && event.type !== 'hello') return;
          if (event.type === 'changed') setChanges(event.changes || []);
          loadFiles().catch(() => {});
        } catch { /* malformed or incomplete transport frame */ }
      };
      socket.onclose = () => { if (!disposed) reconnect = window.setTimeout(connect, 2000); };
    };
    connect();
    return () => { disposed = true; clearTimeout(reconnect); socket?.close(); };
  }, [projectId]);

  useEffect(() => {
    let active = true;
    api.versions(projectId).then((d) => { if (active) setVersions(d.versions); }).catch(() => {});
    return () => { active = false; };
  }, [projectId]);
  // The daemon saves one version per request and updates it while the agent works.
  useEffect(() => {
    if (terminal.state === 'none') return;
    let active = true;
    const load = () => api.versions(projectId).then((d) => { if (active) setVersions((old) => old.length === d.versions.length && old.at(-1)?.createdAt === d.versions.at(-1)?.createdAt ? old : d.versions); }).catch(() => {});
    void load();
    // The last version is saved just after the CLI exits.
    const timer = terminalOpen ? window.setInterval(load, 4000) : window.setTimeout(load, 1000);
    return () => { active = false; clearInterval(timer); clearTimeout(timer); };
  }, [projectId, terminal.state]);
  function openVersion(n: number | null) {
    if (n !== viewing && !canLeaveSource()) return;
    setViewing(n);
    if (canvas === 'closed') setCanvas('open');
  }
  async function restoreVersion(n: number) {
    if (!project) return;
    try {
      await api.restoreVersion(project.id, n);
      const d = await api.versions(project.id);
      setVersions(d.versions); setViewing(null);
      await loadFiles();
    } catch (e) { onError(e instanceof Error ? e.message : String(e)); }
  }
  useEffect(() => {
    const el = messagesPane.current;
    if (follow.current && el) el.scrollTop = el.scrollHeight;
  }, [messages]);

  async function sendText(value: string): Promise<boolean> {
    const text = value.trim();
    if (!project || !text || !agent && !terminalOpen || connecting || conversationTransition.current) return false;
    if (document.documentElement.dataset.unsavedChanges === 'true') {
      onError('Save or discard your source changes before asking your agent to edit the project.');
      return false;
    }
    conversationTransition.current = true;
    setConnecting(true);
    try {
      let id = conversationId;
      if (!id) {
        const c = await api.createConversation(project.id); id = c.conversation.id;
        setConversations((all) => [c.conversation, ...all]); setConversationId(id);
      }
      // A new prompt always builds on the latest files, so follow it.
      setShowChat(false); setViewing(null);
      if (terminalOpen) await api.promptTerminal(project.id, text);
      else setTerminal(await api.startTerminal(project.id, { agent: agent!.id, conversationId: id, prompt: text, viewport: frame }));
      setMessages((all) => [...all, { id: `local-${Date.now()}`, conversationId: id, role: 'user', content: text, createdAt: new Date().toISOString() }]);
      follow.current = true;
      return true;
    } catch (e) { onError(String(e)); return false; }
    finally {
      conversationTransition.current = false;
      setConnecting(false);
    }
  }
  async function send() {
    if (!prompt.trim()) return;
    const text = prompt;
    setPrompt('');
    await Promise.all(locating.current);
    const selected = targetsRef.current;
    const sent = await sendText(text + refinementNote(selected));
    if (!sent) setPrompt(text);
    else setTargets(targetsRef.current.filter((t) => !selected.includes(t)));
  }
  async function openTerminal() {
    if (!project || !agent || connecting) return;
    setConnecting(true);
    try { setTerminal(await api.startTerminal(project.id, { agent: agent.id, conversationId: conversationId || undefined, viewport: frame })); setShowChat(false); }
    catch (e) { onError(String(e)); }
    finally { setConnecting(false); }
  }
  async function closeTerminal() {
    setClosing(true);
    try { setTerminal(await api.stopTerminal(projectId)); }
    catch (e) { onError(String(e)); }
    finally { setClosing(false); }
  }
  async function newConversation() {
    if (!project || terminalOpen || connecting || conversationTransition.current) return;
    conversationTransition.current = true;
    setConnecting(true);
    try {
      const c = await api.createConversation(project.id);
      setConversations((all) => [c.conversation, ...all]);
      setConversationId(c.conversation.id);
      setMessages([]);
    } catch (e) { onError(String(e)); }
    finally {
      conversationTransition.current = false;
      setConnecting(false);
    }
  }
  const answeredAt = useMemo(() => {
    const positions = new Map<string, number>();
    messages.forEach((message, index) => {
      if (message.role !== 'user') return;
      const answers = parseFormAnswers(message.content);
      if (answers) positions.set(answers.id, index);
    });
    return positions;
  }, [messages]);

  if (failure) return <div class="studio-failure"><Empty icon="folder" title="This project couldn’t be opened"><p>{failure}</p><button class="button primary" onClick={onHome}>Back to workspace</button></Empty></div>;
  if (!project) return <div class="loading-state full">Opening your project…</div>;
  const system = systems.find((s) => s.id === project.designSystemId);
  const latestVersion = versions[versions.length - 1];
  const versionByMessage = new Map(versions.filter((v) => v.messageId).map((v) => [v.messageId!, v]));
  const shownVersion = viewing;

  function answeredFormsFor(index: number) {
    const message = messages[index];
    if (!message) return new Map<string, ParsedFormAnswers>();
    const forms = new Map<string, ParsedFormAnswers>();
    for (const form of parseAssistantText(message.content).forms) {
      const at = answeredAt.get(form.id);
      if (at === undefined || at <= index) continue;
      const answers = parseFormAnswers(messages[at].content);
      if (answers) forms.set(form.id, answers);
    }
    return forms;
  }

  return <div class={`studio-shell canvas-${canvas} ${showChat ? '' : 'with-terminal'}`}>
    <header class="studio-header"><IconButton icon="home" label="Back to home" onClick={onHome}/><Logo size={26}/><button class="project-title" onClick={() => { setName(project.name); setRenaming(true); }} title="Rename project" aria-label="Rename project">{project.name}<Icon name="chevron" size={14}/></button><span class="studio-workflow">{skillNames[project.skillId || ''] || 'Prototype'}</span><div class="studio-header-end">{activityControl}<span class="local-label"><span class="status-dot"/>Local workspace</span><button class="button secondary small" onClick={() => setPickingSystem(true)}><Icon name="palette" size={16}/>{system?.name || 'Design system'}</button>{canvas === 'closed' && <IconButton icon="panel" label="Show the canvas" onClick={() => setCanvas('open')}/>}<IconButton icon="trash" label="Delete project" onClick={() => setDeleting(true)}/></div></header>
    <div class="studio-content"><section class="conversation-pane" aria-label="Design conversation"><div class="conversation-toolbar"><label><span class="sr-only">Conversation</span><select value={conversationId} disabled={connecting || terminalOpen} onChange={(e) => { if (connecting || conversationTransition.current) return; setConversationId(e.currentTarget.value); follow.current = true; }}>{conversations.map((c, i) => <option key={c.id} value={c.id}>{c.title === 'Main' ? 'Design conversation' : `${c.title} ${conversations.length - i}`}</option>)}</select></label><div class="segmented" role="group" aria-label="Conversation view"><button class={showChat ? '' : 'active'} aria-pressed={!showChat} onClick={() => setShowChat(false)}>Terminal</button><button class={showChat ? 'active' : ''} aria-pressed={showChat} onClick={() => setShowChat(true)}>History</button></div><IconButton icon="plus" label={terminalOpen ? 'Close the terminal to start a new conversation' : 'New conversation'} onClick={newConversation} disabled={connecting || terminalOpen}/></div>
      {!showChat && <div class="terminal-pane">
        <div class="terminal-bar"><AgentIcon id={terminal.state === 'none' || !terminalOpen ? agent?.id : terminal.agent} size={18}/><strong>{terminalName}</strong><span class="terminal-state" role="status"><span class={`status-dot ${terminalOpen ? '' : 'offline'}`}/>{closing ? 'Closing…' : terminalOpen ? 'Running' : terminal.state === 'exited' ? 'Closed' : 'Not started'}</span>
          {terminalOpen ? <button class="button secondary small" onClick={closeTerminal} disabled={closing}>Close terminal</button> : <button class="button secondary small" onClick={openTerminal} disabled={connecting || !agent}>{terminal.state === 'exited' ? 'Reopen' : 'Open terminal'}</button>}</div>
        {terminal.state === 'none'
          ? <div class="terminal-empty"><Icon name="terminal" size={30}/><h2>{terminalName} works here.</h2><p>Send a brief below, or open the terminal to use {terminalName} directly.</p></div>
          : <Suspense fallback={<div class="terminal-empty"><p>Opening the terminal…</p></div>}><TerminalView key={terminal.startedAt} projectId={projectId} name={terminal.agentName || terminalName} onExit={refreshTerminal}/></Suspense>}
      </div>}
      <div class="conversation-messages" hidden={!showChat} ref={messagesPane} onScroll={(e) => { const el = e.currentTarget; follow.current = el.scrollHeight - el.scrollTop - el.clientHeight < 100; }}>
        {!messages.length && <div class="conversation-welcome"><Logo size={36}/><h2>Nothing here yet.</h2><p>The prompts you send from πDesigner are kept here. Replies stay in the terminal.</p></div>}
        {messages.map((message, index) => {
          if (message.role === 'user') {
            const answers = parseFormAnswers(message.content);
            if (answers) {
              return <article key={message.id} class="message message-user message-form-answers">
                <div class="message-byline"><span>You</span></div>
                <div class="form-answer-summary">
                  <span class="form-answer-summary-title"><Icon name="check" size={13}/>Answered</span>
                  {answers.entries.length
                    ? <ul>{answers.entries.map((entry, entryIndex) => <li key={entryIndex}><span>{entry.label}</span><strong>{entry.display}</strong></li>)}</ul>
                    : <p>All questions skipped.</p>}
                </div>
              </article>;
            }
            return <article key={message.id} class="message message-user"><div class="message-byline"><span>You</span></div><RichText text={message.content}/></article>;
          }
          return <article key={message.id} class="message message-assistant">
            <div class="message-byline"><AgentMark size={20}/><strong>pi</strong></div>
            <AgentMessage text={message.content} answered={answeredFormsFor(index)}/>
            {versionByMessage.has(message.id) && (() => { const v = versionByMessage.get(message.id)!; return <ArtifactCard version={v} latest={v === latestVersion} active={canvas !== 'closed' && shownVersion === v.n} onOpen={() => openVersion(v.n)}/>; })()}
          </article>;
        })}
      </div>
      <div class="studio-composer">{targets.length > 0 && <div class="refinement-targets" role="group" aria-label="Selected elements">{targets.map((t, i) => <div class="refinement-target" key={`${t.page} ${t.selector}`}><b>{i + 1}</b><span title={[targetPlace(t), ...(t.via || []), t.selector, t.frame].join(' · ')}><strong>{targetTag(t)}</strong> {targetPlace(t).split('/').pop()}</span><IconButton icon="close" label={`Remove element ${i + 1}`} onClick={() => setTargets(targets.filter((other) => other !== t))}/></div>)}{targets.length > 1 && <button class="text-button" onClick={() => setTargets([])}>Clear all</button>}</div>}<Composer compact value={prompt} onChange={setPrompt} onSubmit={send} disabled={connecting || !agent && !terminalOpen} terminal={terminalOpen} systemName={system?.name} onSystem={() => setPickingSystem(true)} frame={frame} onFrame={setFrame}/><p>{agent || terminalOpen ? `Prompts go to ${terminalName} in the terminal. It can edit project files and run commands on your Mac.` : 'No agent is installed. Open Settings to add one.'}</p></div>
    </section>{canvas !== 'closed' && <PreviewPane project={project} files={files} frame={frame} onFrame={setFrame} changes={changes} agent={terminalOpen ? terminal.agentName : undefined} onError={onError} versions={versions} viewing={viewing} onView={openVersion} targets={targets} onPick={selectElement} onPicked={finishSelecting} onRestore={restoreVersion} expanded={canvas === 'expanded'} onExpand={() => setCanvas(canvas === 'expanded' ? 'open' : 'expanded')} onClose={() => setCanvas('closed')}/>}</div>
    {pickingSystem && <SystemPicker systems={systems} selected={project.designSystemId || ''} onClose={() => setPickingSystem(false)} onSelect={async (id) => { try { const d = await api.updateProject({ ...project, designSystemId: id }); setProject(d.project); setPickingSystem(false); } catch (e) { onError(String(e)); } }}/>}
    {renaming && <Dialog title="Rename project" onClose={() => setRenaming(false)}><form class="rename-form" onSubmit={async (e) => { e.preventDefault(); try { const d = await api.updateProject({ ...project, name }); setProject(d.project); setRenaming(false); } catch (e) { onError(String(e)); } }}><label>Project name<input autoFocus value={name} onInput={(e) => setName(e.currentTarget.value)} required/></label><button class="button primary" disabled={!name.trim()}>Save name</button></form></Dialog>}
    {deleting && <DeleteProjectDialog project={project} terminal={terminalOpen ? terminal.agentName : ''} onClose={() => setDeleting(false)} onDelete={onDelete}/>}
  </div>;
}
