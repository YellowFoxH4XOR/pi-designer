import { useEffect, useRef, useState } from 'preact/hooks';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import { WebLinksAddon } from '@xterm/addon-web-links';
import '@xterm/xterm/css/xterm.css';
import { terminalSocketURL } from '../api';

// CLIs assume a dark terminal unless configured otherwise, so this surface
// stays dark inside the light workspace.
const theme = {
  background: '#1b1d22', foreground: '#e4e6eb', cursor: '#e4e6eb', cursorAccent: '#1b1d22', selectionBackground: '#4a5162',
  black: '#2a2d34', red: '#f07a72', green: '#7cc58f', yellow: '#e2b866', blue: '#7fa9f5', magenta: '#c79af0', cyan: '#6fc7cf', white: '#d3d6dd',
  brightBlack: '#7d8492', brightRed: '#ff968f', brightGreen: '#98dba9', brightYellow: '#f2cf86', brightBlue: '#a0c0ff', brightMagenta: '#dab6fa', brightCyan: '#8fdde4', brightWhite: '#ffffff',
};

function openLink(_: MouseEvent, uri: string) {
  if (!/^https?:\/\//i.test(uri)) return;
  // The Mac app hands link activations, not window.open, to the browser.
  const link = document.createElement('a');
  link.href = uri; link.target = '_blank'; link.rel = 'noopener noreferrer';
  link.click();
}

/** A live view of the project's terminal. The process belongs to the daemon and outlives this view. */
export default function TerminalView({ projectId, name, onExit }: { projectId: string; name: string; onExit: () => void }) {
  const host = useRef<HTMLDivElement>(null);
  const exited = useRef(onExit); exited.current = onExit;
  const [connected, setConnected] = useState(true);
  useEffect(() => {
    const term = new Terminal({
      theme, fontFamily: "SFMono-Regular, Menlo, Monaco, Consolas, monospace", fontSize: 12, lineHeight: 1.15, scrollback: 5000,
      cursorBlink: !matchMedia('(prefers-reduced-motion: reduce)').matches, linkHandler: { activate: openLink },
    });
    const fit = new FitAddon();
    term.loadAddon(fit); term.loadAddon(new WebLinksAddon(openLink));
    term.open(host.current!);
    const encoder = new TextEncoder();
    let socket: WebSocket | undefined;
    let disposed = false, finished = false, accepting = false;
    let retry: number | undefined;

    const resize = (rows = term.rows) => {
      if (socket?.readyState === WebSocket.OPEN) socket.send(JSON.stringify({ type: 'resize', cols: term.cols, rows }));
    };
    const refit = () => {
      // A hidden pane measures zero; keep the last real size.
      if (!host.current?.clientWidth || !host.current.clientHeight) return;
      const { cols, rows } = term;
      fit.fit();
      if (cols !== term.cols || rows !== term.rows) resize();
    };
    // Everything typed, and the emulator's own answers to capability queries.
    term.onData((data) => { if (accepting && socket?.readyState === WebSocket.OPEN) socket.send(encoder.encode(data)); });
    term.onBinary((data) => { if (accepting && socket?.readyState === WebSocket.OPEN) socket.send(Uint8Array.from(data, (c) => c.charCodeAt(0))); });

    const connect = () => {
      accepting = false;
      let fresh = false;
      socket = new WebSocket(terminalSocketURL(projectId));
      socket.binaryType = 'arraybuffer';
      socket.onmessage = (e) => {
        if (typeof e.data !== 'string') { term.write(new Uint8Array(e.data)); return; }
        const event = JSON.parse(e.data);
        if (event.type === 'hello') {
          setConnected(true);
          fresh = !!event.fresh; accepting = fresh;
          term.reset(); fit.fit(); resize();
        } else if (event.type === 'live') {
          // The replay repeats questions the program already had answered;
          // accept input only after the emulator has worked through them.
          term.write('', () => {
            accepting = true;
            if (fresh) return;
            // Nudge the size so a full-screen interface repaints itself.
            resize(term.rows - 1); window.setTimeout(resize, 60);
          });
        } else if (event.type === 'exit') { finished = true; accepting = false; exited.current(); }
      };
      socket.onclose = () => {
        if (disposed || finished) return;
        setConnected(false);
        retry = window.setTimeout(connect, 1000);
      };
    };
    connect();
    const observer = new ResizeObserver(refit);
    observer.observe(host.current!);
    term.focus();
    return () => { disposed = true; clearTimeout(retry); observer.disconnect(); socket?.close(); term.dispose(); };
  }, [projectId]);
  return <div class="terminal-surface" role="group" aria-label={`${name} terminal`}>
    <div class="terminal-host" ref={host}/>
    {!connected && <p class="terminal-reconnecting" role="status">Reconnecting to {name}…</p>}
  </div>;
}
