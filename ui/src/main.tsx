import { render } from 'preact';
import { App } from './App';
import { AgentProvider } from './agent-context';
import './styles.css';
import './models.css';
import './activity.css';
import './terminal.css';

render(<AgentProvider><App /></AgentProvider>, document.getElementById('app')!);
