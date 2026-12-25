import { useEffect, useState } from "preact/hooks";

type Preferences = Record<
  "notch" | "completed" | "attention" | "failure" | "sound" | "previews",
  boolean
> & { authorization: "authorized" | "denied" | "notDetermined" };
declare global {
  interface Window {
    __pidesignerNative?: boolean;
    webkit?: {
      messageHandlers?: {
        pidesigner?: { postMessage: (message: unknown) => void };
      };
    };
  }
}
function send(action: string, preferences?: Partial<Preferences>) {
  window.webkit?.messageHandlers?.pidesigner?.postMessage({
    action,
    preferences,
  });
}
export function NativePreferences() {
  const [settings, setSettings] = useState<Preferences | null>(null);
  const native = !!window.__pidesignerNative;
  useEffect(() => {
    const receive = (e: Event) => {
      setSettings((e as CustomEvent<Preferences>).detail);
    };
    window.addEventListener("pidesigner:native-settings", receive);
    if (native) send("getSettings");
    return () =>
      window.removeEventListener("pidesigner:native-settings", receive);
  }, [native]);
  const labels: [keyof Omit<Preferences, "authorization">, string][] = [
    ["notch", "Show open agents in the notch when the workspace is in the background"],
  ];
  return (
    <section class="settings-section">
      <div class="settings-section-heading">
        <h2>Mac activity</h2>
        <p>
          Close or minimize the window without stopping your agents. Quit closes
          their terminals.
        </p>
      </div>
      {!native ? (
        <p class="native-permission">
          These controls are available in the πDesigner Mac app.
        </p>
      ) : !settings ? (
        <p class="native-permission" role="status">
          Reading Mac preferences…
        </p>
      ) : (
        <div class="native-preferences">
          {labels.map(([key, label]) => (
            <label key={key}>
              <input
                type="checkbox"
                checked={settings[key]}
                onChange={(e) => {
                  const checked = e.currentTarget.checked;
                  setSettings({ ...settings, [key]: checked });
                  send("updateSettings", { [key]: checked });
                }}
              />
              {label}
            </label>
          ))}
          <p class="native-permission">
            The menu bar always provides access. The notch panel stays below the
            camera/menu bar and appears only while an agent is open.
          </p>
        </div>
      )}
    </section>
  );
}
