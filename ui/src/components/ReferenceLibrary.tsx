import { useEffect, useRef, useState } from 'preact/hooks';
import { api, referencePreviewURL, type ReferenceGallery, type SavedReference } from '../api';
import { Dialog, IconButton, relativeDate } from './common';
import { Icon } from './Icon';

const MAX_PREVIEW_BYTES = 1024 * 1024;
const message = (e: unknown) => e instanceof Error ? e.message : String(e);

interface PinDraft {
  title: string;
  url: string;
  source: string;
  note: string;
  preview?: string;
  previewName?: string;
}

const host = (url: string) => {
  try { return new URL(url).hostname.replace(/^www\./, ''); } catch { return url; }
};

function PreviewImage({ reference }: { reference: SavedReference }) {
  const [failed, setFailed] = useState(false);
  if (failed) return <div class="ref-empty"><Icon name="eye" size={22}/><p>This preview could not be loaded. Open the original reference to view it.</p></div>;
  return <img class="ref-preview-image" src={referencePreviewURL(reference.id)} alt={`Saved screenshot of ${reference.title}`} onError={() => setFailed(true)}/>;
}

function PreviewDialog({ reference, onClose }: { reference: SavedReference; onClose: () => void }) {
  return <Dialog title={reference.title} onClose={onClose} class="ref-preview-dialog">
    <div class="ref-preview-stage"><PreviewImage reference={reference}/></div>
    {reference.source && <p class="dialog-intro">From {reference.source}</p>}
    {reference.note && <p class="ref-preview-note">{reference.note}</p>}
    <div class="dialog-actions"><a class="button secondary" href={reference.url} target="_blank" rel="noopener noreferrer" aria-label={`Open ${reference.title} in a new tab`}>Open reference<Icon name="external" size={13}/></a><button class="button secondary" onClick={onClose}>Close</button></div>
  </Dialog>;
}

function PinThumb({ reference, onOpen }: { reference: SavedReference; onOpen: () => void }) {
  const [failed, setFailed] = useState(false);
  if (!reference.hasPreview || failed) return <div class="ref-pin-thumb empty"><Icon name="eye" size={20}/><span>{failed ? 'Preview unavailable' : 'No screenshot'}</span></div>;
  return <button class="ref-pin-thumb" onClick={onOpen} aria-label={`View screenshot for ${reference.title}`}>
    <img src={referencePreviewURL(reference.id)} alt="" loading="lazy" onError={() => setFailed(true)}/>
    <span class="ref-pin-thumb-badge" aria-hidden="true"><Icon name="expand" size={13}/></span>
  </button>;
}

export function ReferenceLibrary() {
  const [galleries, setGalleries] = useState<ReferenceGallery[]>([]);
  const [refreshedAt, setRefreshedAt] = useState('');
  const [galleriesLoading, setGalleriesLoading] = useState(true);
  const [galleriesError, setGalleriesError] = useState('');
  const [refreshing, setRefreshing] = useState(false);
  const [references, setReferences] = useState<SavedReference[]>([]);
  const [referencesLoading, setReferencesLoading] = useState(true);
  const [referencesError, setReferencesError] = useState('');
  const [draft, setDraft] = useState<PinDraft | null>(null);
  const [rights, setRights] = useState(false);
  const [fileError, setFileError] = useState('');
  const [saveError, setSaveError] = useState('');
  const [saving, setSaving] = useState(false);
  const [previewing, setPreviewing] = useState<SavedReference | null>(null);
  const [confirming, setConfirming] = useState('');
  const [removing, setRemoving] = useState('');
  const [reading, setReading] = useState(false);
  const reader = useRef<FileReader | null>(null);
  const readToken = useRef(0);

  useEffect(() => {
    let active = true;
    api.referenceGalleries()
      .then((data) => { if (active) { setGalleries(data.galleries); setRefreshedAt(data.refreshedAt || ''); } })
      .catch((e) => { if (active) setGalleriesError(message(e)); })
      .finally(() => { if (active) setGalleriesLoading(false); });
    return () => { active = false; };
  }, []);

  const loadReferences = async () => {
    setReferencesLoading(true); setReferencesError('');
    try { setReferences((await api.savedReferences()).references); }
    catch (e) { setReferencesError(message(e)); }
    finally { setReferencesLoading(false); }
  };
  useEffect(() => {
    let active = true;
    api.savedReferences()
      .then((data) => { if (active) setReferences(data.references); })
      .catch((e) => { if (active) setReferencesError(message(e)); })
      .finally(() => { if (active) setReferencesLoading(false); });
    return () => { active = false; };
  }, []);

  const refreshGalleries = async () => {
    setRefreshing(true); setGalleriesError('');
    try {
      const data = await api.refreshReferenceGalleries();
      setGalleries(data.galleries); setRefreshedAt(data.refreshedAt || '');
    } catch (e) { setGalleriesError(message(e)); }
    finally { setRefreshing(false); }
  };

  useEffect(() => () => { readToken.current++; reader.current?.abort(); }, []);

  const cancelRead = () => {
    readToken.current++;
    reader.current?.abort();
    reader.current = null;
    setReading(false);
  };

  const openSave = (galleryName?: string) => {
    cancelRead();
    const empty: PinDraft = { title: '', url: '', source: galleryName || '', note: '' };
    setDraft(empty);
    setRights(false); setFileError(''); setSaveError('');
  };

  const closeSave = () => {
    if (saving) return;
    cancelRead();
    setDraft(null);
  };

  const pickFile = (input: HTMLInputElement) => {
    const file = input.files?.[0];
    input.value = '';
    setFileError('');
    if (!file) return;
    if (file.type !== 'image/png' && file.type !== 'image/jpeg') { setFileError('Choose a PNG or JPEG image.'); return; }
    if (file.size > MAX_PREVIEW_BYTES) { setFileError('That image is larger than 1 MiB. Choose a smaller screenshot.'); return; }
    cancelRead();
    const token = readToken.current;
    const active = new FileReader();
    reader.current = active;
    setReading(true);
    active.onload = () => {
      if (token !== readToken.current) return;
      reader.current = null;
      setReading(false);
      setRights(false);
      setDraft((current) => current && { ...current, preview: String(active.result), previewName: file.name });
    };
    active.onerror = () => {
      if (token !== readToken.current) return;
      reader.current = null;
      setReading(false);
      setFileError('That image could not be read. Try another file.');
    };
    active.readAsDataURL(file);
  };

  const submit = async (event: Event) => {
    event.preventDefault();
    if (!draft || reading) return;
    const title = draft.title.trim();
    const url = draft.url.trim();
    setSaveError('');
    if (!title) { setSaveError('Add a title for this pin.'); return; }
    let parsed: URL;
    try { parsed = new URL(url); } catch { setSaveError('Add a full URL, starting with https://.'); return; }
    if (parsed.protocol !== 'https:') { setSaveError('Only https links can be saved.'); return; }
    if (draft.preview && !rights) { setSaveError('Confirm that you may use this screenshot.'); return; }
    setSaving(true);
    try {
      const saved = await api.saveReference({ title, url: parsed.href, source: draft.source.trim(), note: draft.note.trim(), ...(draft.preview ? { preview: draft.preview } : {}) });
      setReferences((current) => [saved, ...current]);
      setReferencesError('');
      setDraft(null);
    } catch (e) { setSaveError(message(e)); }
    finally { setSaving(false); }
  };

  const remove = async (reference: SavedReference) => {
    setRemoving(reference.id); setReferencesError('');
    try {
      await api.deleteReference(reference.id);
      setReferences((current) => current.filter((r) => r.id !== reference.id));
      setConfirming('');
      if (previewing?.id === reference.id) setPreviewing(null);
    } catch (e) { setReferencesError(message(e)); }
    finally { setRemoving(''); }
  };

  const galleryStatus = galleriesLoading ? 'Loading gallery index…' : refreshing ? 'Refreshing gallery index…'
    : `${galleries.length} ${galleries.length === 1 ? 'gallery' : 'galleries'}${refreshedAt ? ` · updated ${relativeDate(refreshedAt)}` : ''}`;

  return <section class="settings-section" aria-labelledby="reference-library-heading">
    <div class="settings-section-heading"><h2 id="reference-library-heading">Galleries and pins</h2><p>Browse the refreshable index from <a class="ref-credit" href="https://mkdir.directory/" target="_blank" rel="noopener noreferrer">mkdir.directory</a>, and keep your own pins with notes and a permitted screenshot.</p></div>

    <div class="ref-galleries">
      <div class="ref-block-head">
        <div><h3 id="ref-galleries-heading">Galleries</h3><p role="status">{galleryStatus}</p></div>
        <button class="button secondary small" onClick={refreshGalleries} disabled={refreshing || galleriesLoading}><Icon name="refresh" size={14}/>{refreshing ? 'Refreshing galleries…' : 'Refresh galleries'}</button>
      </div>
      {galleriesError && <div class="ref-error" role="alert"><span>{galleries.length ? 'Couldn’t refresh the index. Showing the last loaded list. ' : ''}{galleriesError}</span><button class="text-button" onClick={refreshGalleries} disabled={refreshing}>Try again</button></div>}
      {galleriesLoading ? <p class="ref-empty">Loading galleries…</p>
        : galleries.length ? <ul class="ref-gallery-list" aria-labelledby="ref-galleries-heading">{galleries.map((gallery) => <li class="ref-gallery-row" key={gallery.url}>
          <a class="ref-gallery-link" href={gallery.url} target="_blank" rel="noopener noreferrer"><span class="ref-gallery-name">{gallery.name}</span><span class="ref-gallery-host">{host(gallery.url)}</span><Icon name="external" size={12}/></a>
          <button class="text-button" onClick={() => openSave(gallery.name)} aria-label={`Save an example from ${gallery.name}`}><Icon name="plus" size={12}/>Save example</button>
        </li>)}</ul>
        : !galleriesError && <div class="ref-empty"><p>The gallery index is empty. Refresh to look for collections.</p><button class="text-button" onClick={refreshGalleries} disabled={refreshing}>Refresh galleries</button></div>}
      {!galleriesLoading && galleries.length > 0 && <p class="settings-note">Gallery links from mkdir.directory open in your browser. πDesigner never fetches them or the pins you save.</p>}
    </div>

    <div class="ref-pins">
      <div class="ref-block-head">
        <div><h3 id="ref-pins-heading">Saved pins</h3><p>{referencesLoading ? 'Loading saved pins…' : `${references.length} ${references.length === 1 ? 'pin' : 'pins'} · kept in this workspace`}</p></div>
        <button class="button primary small" onClick={() => openSave()}><Icon name="plus" size={14}/>Save a pin</button>
      </div>
      {referencesError && <div class="ref-error" role="alert"><span>{referencesError}</span><button class="text-button" onClick={loadReferences} disabled={referencesLoading}>Try again</button></div>}
      {referencesLoading ? <p class="ref-empty">Loading saved pins…</p>
        : referencesError && !references.length ? null : references.length ? <ul class="ref-pin-grid" aria-labelledby="ref-pins-heading">{references.map((reference) => <li class="ref-pin-card" key={reference.id}>
          <PinThumb reference={reference} onOpen={() => setPreviewing(reference)}/>
          <div class="ref-pin-body">
            <div class="ref-pin-title"><strong>{reference.title}</strong>{reference.source && <span class="ref-pin-source">{reference.source}</span>}</div>
            {reference.note && <p>{reference.note}</p>}
          </div>
          <div class="ref-pin-foot">
            {confirming === reference.id ? <div class="ref-pin-confirm" role="group" aria-label={`Delete ${reference.title}`}><span>Delete this pin?</span><button class="button danger small" autoFocus onClick={() => remove(reference)} disabled={removing === reference.id}>{removing === reference.id ? 'Deleting…' : 'Delete'}</button><button class="text-button" onClick={() => setConfirming('')} disabled={removing === reference.id}>Cancel</button></div>
              : <><a class="text-button" href={reference.url} target="_blank" rel="noopener noreferrer" aria-label={`Open ${reference.title} in a new tab`}>Open reference<Icon name="external" size={11}/></a><IconButton icon="trash" label={`Delete ${reference.title}`} onClick={() => setConfirming(reference.id)}/></>}
          </div>
        </li>)}</ul>
        : <div class="ref-empty"><Icon name="eye" size={20}/><p>No saved pins yet. Save an example from a gallery, or any reference URL, with your own note.</p><button class="text-button" onClick={() => openSave()}>Save your first pin</button></div>}
    </div>

    {draft && <Dialog title="Save a reference pin" onClose={closeSave}>
      <form class="ref-form" onSubmit={submit}>
        <label class="ref-field"><span>Title</span><input value={draft.title} maxLength={120} required autoFocus onInput={(e) => setDraft({ ...draft, title: e.currentTarget.value })}/></label>
        <label class="ref-field"><span>Reference URL</span><small>Use a full https link. πDesigner never opens or fetches it for you.</small><input type="url" value={draft.url} required placeholder="https://…" onInput={(e) => setDraft({ ...draft, url: e.currentTarget.value })}/></label>
        <label class="ref-field"><span>Source or gallery</span><small>Optional. Where you found it; this does not add it to the gallery index.</small><input value={draft.source} list="ref-gallery-names" placeholder="e.g. Awwwards" onInput={(e) => setDraft({ ...draft, source: e.currentTarget.value })}/></label>
        <datalist id="ref-gallery-names">{galleries.map((gallery) => <option key={gallery.url} value={gallery.name}/>)}</datalist>
        <label class="ref-field"><span>Design note</span><small>Optional. What should you remember about this reference?</small><textarea rows={3} maxLength={600} value={draft.note} onInput={(e) => setDraft({ ...draft, note: e.currentTarget.value })}/></label>
        <div class="ref-field">
          <span>Screenshot</span><small>Optional PNG or JPEG up to 1 MiB, 4096 px per side and about 4 megapixels. Add one only if you have permission to use it.</small>
          {draft.preview ? <div class="ref-file-preview"><img src={draft.preview} alt="Selected screenshot preview"/><span>{draft.previewName || 'Selected image'}</span><button type="button" class="text-button" onClick={() => { cancelRead(); setDraft({ ...draft, preview: undefined, previewName: undefined }); setRights(false); }}>Remove</button></div>
            : <input type="file" accept="image/png,image/jpeg" aria-label="Screenshot PNG or JPEG, up to 1 MiB" onChange={(e) => pickFile(e.currentTarget)}/>}
          {reading && <small role="status">Reading image…</small>}
          {fileError && <p class="inline-error" role="alert">{fileError}</p>}
        </div>
        {draft.preview && <label class="ref-rights"><input type="checkbox" checked={rights} onChange={(e) => setRights(e.currentTarget.checked)}/> I have permission to use this screenshot. I understand it is stored locally with this pin and sent to the configured model when the pin is attached to a design request.</label>}
        {saveError && <p class="inline-error" role="alert">{saveError}</p>}
        <div class="dialog-actions"><button type="button" class="button secondary" onClick={closeSave} disabled={saving}>Cancel</button><button type="submit" class="button primary" disabled={saving || reading || (!!draft.preview && !rights)}>{saving ? 'Saving…' : 'Save pin'}</button></div>
      </form>
    </Dialog>}

    {previewing && <PreviewDialog reference={previewing} onClose={() => setPreviewing(null)}/>}
  </section>;
}
