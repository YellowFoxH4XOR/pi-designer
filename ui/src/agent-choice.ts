import type { Agent } from './api';

/** The user's choice while it is installed, otherwise pi, otherwise whatever is there. */
export function chosenAgent(agents: Agent[], preferred: string): Agent | undefined {
  const installed = agents.filter((a) => a.installed);
  return installed.find((a) => a.id === preferred) || installed.find((a) => a.id === 'pi') || installed[0];
}
