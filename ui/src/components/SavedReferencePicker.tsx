import { useEffect, useState } from 'preact/hooks';
import { api, type SavedReference } from '../api';
import { Dialog } from './common';
import { Icon } from './Icon';

export function SavedReferencePicker({ selected, onSelect, onClose }: {
  selected?: string; onSelect: (reference: SavedReference) => void; onClose: () => void;
}) {
  const [references, setReferences] = useState<SavedReference[] | null>(null);
  const [failure, setFailure] = useState('');
  useEffect(() => {
    let active = true;
    api.savedReferences()
      .then((d) => { if (active) setReferences(d.references); })
      .catch((e) => { if (active) setFailure(e instanceof Error ? e.message : String(e)); });
    return () => { active = false; };
  }, []);
  return <Dialog title="Attach a saved reference" onClose={onClose} class="reference-picker">
    <p class="dialog-intro">Choose one example for this brief. Your pi model receives its source, URL, note, and any saved screenshot. πDesigner does not download the example site.</p>
    {failure ? <p class="inline-error" role="alert">{failure}</p> : references === null
      ? <div class="loading-state">Loading saved references…</div>
      : references.length
        ? <div class="picker-list">{references.map((reference) => <button key={reference.id} class={`picker-row ${selected === reference.id ? 'selected' : ''}`} onClick={() => onSelect(reference)} title={reference.url}>
          <Icon name="attach" size={17}/>
          <span><strong>{reference.title}</strong><small>{[reference.source, reference.note].filter(Boolean).join(' · ') || 'Saved reference'}</small></span>
          {reference.hasPreview && <span class="reference-snapshot">Snapshot</span>}
          {selected === reference.id && <Icon name="check" size={17}/>}
        </button>)}</div>
        : <p class="no-results">No saved references yet. Save one in Settings, then attach it to a brief here.</p>}
  </Dialog>;
}
