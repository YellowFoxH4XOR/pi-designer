import { useCallback, useEffect, useRef, useState } from 'preact/hooks';
import { api, type DesignSystem, type Health, type Project, type Skill } from './api';
import { Home } from './pages/Home';
import { Projects, DesignSystems, Skills } from './pages/Library';
import { Settings } from './pages/Settings';
import { Studio } from './pages/Studio';
import { Icon, Logo, type IconName } from './components/Icon';
import { IconButton, Empty } from './components/common';
import { SystemPicker } from './components/SystemPicker';
import { useActivity, useRoute, workflows, type Frame } from './state';
import { useAgents } from './agent-context';
import { ActivityCenter, ProjectStatus } from './components/Activity';
import type { Activity } from './activity';

const navigation: { id: string; label: string; icon: IconName }[] = [
  { id: 'home', label: 'Home', icon: 'home' }, { id: 'projects', label: 'All projects', icon: 'projects' },
  { id: 'systems', label: 'Design systems', icon: 'palette' }, { id: 'skills', label: 'Skills', icon: 'skills' },
];
let activeProjectUpdate: Promise<unknown> = Promise.resolve();

export function App() {
  const [route, navigate] = useRoute();
  const [projects, setProjects] = useState<Project[]>([]);
  const [systems, setSystems] = useState<DesignSystem[]>([]);
  const [skills, setSkills] = useState<Skill[]>([]);
  const [health, setHealth] = useState<Health | null>(null);
  const { selected: agent, ready: agentsReady } = useAgents();
  const [systemId, setSystemId] = useState('');
  const [skillId, setSkillId] = useState('web-prototype');
  const [frame, setFrame] = useState<Frame>('web');
  const [pickingSystem, setPickingSystem] = useState(false);
  const [starting, setStarting] = useState(false);
  const [loading, setLoading] = useState(true);
  const [connectionError, setConnectionError] = useState('');
  const [error, setError] = useState('');
  const report = useCallback((e: string) => setError(e.replace(/^Error: /, '')), []);
  const projectLoad = useRef(0);
  const loadProjects = useCallback(async () => {
    const generation = ++projectLoad.current;
    const { projects } = await api.projects();
    if (generation === projectLoad.current) setProjects(projects);
  }, []);
  const refreshProjects = useCallback(() => { void loadProjects().catch((e) => report(e.message)); }, [loadProjects, report]);
  const { open, activityError } = useActivity(loadProjects);
  const projectId = route.startsWith('project/') ? route.slice('project/'.length).split('?')[0] : '';

  useEffect(() => {
    let active = true;
    Promise.all([loadProjects(), api.systems(), api.skills(), api.health()]).then(([, s, k, h]) => {
      if (!active) return;
      setSystems(s.designSystems); setSkills(k.skills); setHealth(h);
    }).catch((e) => { if (active) setConnectionError(e.message); }).finally(() => { if (active) setLoading(false); });
    return () => { active = false; projectLoad.current++; };
  }, [loadProjects]);
  useEffect(() => { setError(''); }, [route]);
  useEffect(() => {
    // Serialize selection updates so rapid navigation cannot leave the
    // daemon pointing at a project the user has already left.
    activeProjectUpdate = activeProjectUpdate.catch(() => {}).then(() => api.selectProject(projectId));
    activeProjectUpdate.catch((e) => report(e.message));
  }, [projectId]);
  useEffect(() => {
    const title = projectId ? projects.find((p) => p.id === projectId)?.name || 'Studio' : navigation.find((n) => n.id === route)?.label || 'Settings';
    document.title = `${title} — πDesigner`;
  }, [route, projects]);

  async function createAndStart(prompt: string) {
    if (starting) return;
    if (!agentsReady) { report('Still looking for the agents on this Mac. Try again in a moment.'); return; }
    if (!agent) { report('No agent is installed on this Mac. Open Settings to add one.'); return; }
    setStarting(true); setError('');
    try {
      const name = prompt.replace(/^(build|create|design)\s+(an?\s+)?/i, '').split(/[.!?\n]/)[0].trim().slice(0, 56) || 'Untitled prototype';
      const { project, conversationId } = await api.createProject({ name: name.charAt(0).toUpperCase() + name.slice(1), designSystemId: systemId, skillId });
      projectLoad.current++; // Earlier list responses must not hide this creation.
      setProjects((all) => [project, ...all]);
      // Open the terminal first so Studio finds it running.
      try { await api.startTerminal(project.id, { agent: agent.id, conversationId, prompt, viewport: frame }); }
      catch (e) { report(`The project was created, but ${agent.name} couldn’t start. ${String(e).replace(/^Error: /, '')}`); }
      navigate(`project/${project.id}`);
    } catch (e) { report(String(e)); }
    finally { setStarting(false); }
  }
  function newProject() { navigate('home'); requestAnimationFrame(() => document.getElementById('home-prompt')?.focus()); }
  async function deleteProject(project: Project) {
    try { await api.deleteProject(project.id); }
    finally { refreshProjects(); } // refresh the project list after success or failure
    setProjects((all) => all.filter((p) => p.id !== project.id));
    if (projectId === project.id) navigate('projects');
  }
  const openActivity = (a: Activity) => navigate(`project/${a.projectId}?conversation=${encodeURIComponent(a.conversationId)}`);
  const activityControl = <ActivityCenter open={open} error={activityError} onOpen={openActivity}/>;
  const errorBanner = error && <div class="error-banner" role="alert"><span>{error}</span><IconButton icon="close" label="Dismiss message" onClick={() => setError('')}/></div>;
  if (projectId) return <>{errorBanner}<Studio key={projectId} projectId={projectId} systems={systems} onHome={() => { refreshProjects(); navigate('home'); }} onDelete={deleteProject} onError={report} initialFrame={frame} initialConversation={new URLSearchParams(route.split('?')[1] || '').get('conversation') || ''} activityControl={activityControl}/></>;

  return <div class="workspace">
    <aside id="workspace-sidebar" class="sidebar" aria-label="Workspace navigation"><a class="brand" href="#home"><Logo size={35}/><span>πDesigner<small>Your local design studio</small></span></a>
      <button class="new-project-button" onClick={newProject}><Icon name="plus" size={17}/><span>New project</span></button>
      <nav class="primary-nav">{navigation.map((n) => <a key={n.id} class={route === n.id ? 'active' : ''} href={`#${n.id}`} aria-current={route === n.id ? 'page' : undefined}><Icon name={n.icon} size={19}/>{n.label}{n.id === 'systems' && systems.length > 0 && <span class="nav-count">{systems.length}</span>}</a>)}</nav>
      <div class="sidebar-recents"><div class="sidebar-section-label"><span>Recent projects</span><IconButton icon="plus" label="Create a project" onClick={newProject}/></div>{projects.length ? projects.slice(0, 6).map((p) => <a key={p.id} href={open[p.id] ? `#project/${p.id}?conversation=${encodeURIComponent(open[p.id].conversationId)}` : `#project/${p.id}`} title={p.name}><Icon name="folder" size={17}/><span>{p.name}</span><ProjectStatus activity={open[p.id]}/></a>) : <p class="sidebar-hint">Your ideas will live here.</p>}</div>
      <div class="sidebar-bottom"><a href="#settings" class="connect-editor"><Icon name="connect" size={19}/><span>Connect your editor<small>Bring your workspace to MCP</small></span><Icon name="chevron" size={14}/></a><a href="#settings" class={`settings-link ${route === 'settings' ? 'active' : ''}`} aria-current={route === 'settings' ? 'page' : undefined}><Icon name="settings" size={18}/>Settings</a><div class="workspace-identity"><span class="workspace-avatar"><Icon name="desktop" size={16}/></span><span>Personal workspace<small>On this Mac</small></span></div></div>
    </aside>
    <div class="workspace-body"><header class="workspace-header"><span class="workspace-breadcrumb">Workspace<Icon name="chevron" size={12}/><strong>{navigation.find((n) => n.id === route)?.label || 'Settings'}</strong></span><div class="workspace-health">{activityControl}<a href="#settings" class="agent-health" title={agent?.bin}><span class={`status-dot ${agent ? '' : 'offline'}`}/>{loading || !agentsReady ? 'Connecting…' : agent ? `${agent.name} ${agent.version || ''}` : 'No agent found'}</a><span class="header-rule"/><span class="local-only">Local workspace</span></div></header>
      {errorBanner}
      <main class="workspace-canvas" id="main-content">{loading ? <div class="loading-state full">Opening your workspace…</div> : connectionError ? <Empty icon="connect" title="The workspace isn’t connected"><p>{connectionError}</p><button class="button primary" onClick={() => location.reload()}>Try again</button></Empty> : route === 'home' ? <Home systems={systems} systemId={systemId} setSystemId={setSystemId} skillId={skillId} setSkillId={setSkillId} frame={frame} setFrame={setFrame} onSystem={() => setPickingSystem(true)} onStart={createAndStart} busy={starting} projects={projects} onProject={(id) => navigate(`project/${id}`)} onProjects={() => navigate('projects')}/> : route === 'projects' ? <Projects projects={projects} open={open} onOpen={(id) => open[id] ? openActivity(open[id]) : navigate(`project/${id}`)} onNew={newProject} onDelete={deleteProject}/> : route === 'systems' ? <DesignSystems systems={systems} onUse={(id) => { setSystemId(id); newProject(); }} onError={report}/> : route === 'skills' ? <Skills skills={skills} onUse={(id) => { setSkillId(id); const frame = workflows.find((w) => w.id === id)?.frame; if (frame) setFrame(frame); newProject(); }} onError={report}/> : <Settings health={health} onError={report}/>}</main>
      <footer class="workspace-footer"><Logo size={14}/><span>Made for the way you think.</span><span>Your agent does the building. You make it yours.</span></footer>
    </div>
    {pickingSystem && <SystemPicker systems={systems} selected={systemId} onClose={() => setPickingSystem(false)} onSelect={(id) => { setSystemId(id); setPickingSystem(false); }}/>}
  </div>;
}
