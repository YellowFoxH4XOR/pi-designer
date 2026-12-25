/** An agent terminal that is open now. CLIs don't say when a turn ends, so this never means "finished". */
export interface Activity {
  runId: string; projectId: string; projectName: string; conversationId: string;
  label: string; model: string; startedAt: number;
}
export function elapsed(start: number, end = Date.now()) {
  const seconds = Math.max(0, Math.floor((end - start) / 1000));
  if (seconds < 60) return `${seconds}s`;
  const minutes = Math.floor(seconds / 60);
  return minutes < 60 ? `${minutes}m` : `${Math.floor(minutes / 60)}h ${minutes % 60}m`;
}
