## Component libraries

You build in React with these libraries. Know what each is for, use the real component instead of hand-building a weaker copy, and look its documentation up before you use it: every library below changed its API recently, so remembered prop and part names are often wrong.

### Which library for which job

| Job | Use | Notes |
|---|---|---|
| Dialog, menu, popover, select, combobox, tabs, tooltip, accordion, slider, switch, form fields | Base UI (`@base-ui/react`, installed) | Unstyled and accessible. The default for anything with focus, keyboard or dismissal behaviour. Never build one from a `<div>`. |
| The same parts, already styled with your tokens; also sidebar, table, calendar, chart, carousel | shadcn/ui, Base UI variants | Copies source into `src/components/ui`. Restyle it to the direction; stock shadcn is a generic look. |
| Bottom sheet, drawer, anything swiped away | Base UI Drawer | Dialog has no gestures. Vaul is no longer maintained: use it only where a project already does. |
| Toasts | Sonner (installed) | |
| ⌘K palette, filterable command list | cmdk (installed) | |
| Numbers that change: prices, counters, stats | NumberFlow (`@number-flow/react`, installed) | |
| Springs, layout and shared-element animation, exit animation, drag | Motion (`motion/react`, installed) | Hover, press and simple fades stay CSS transitions. |
| One expressive moment: marquee, bento, beams, text reveal, globe | Magic UI | At most one or two per page, retuned to the brand. Stacking them is the AI-gloss look. |
| Characterful single components: animated counter, gooey nav, family drawer, orb | RareUI | Licence condition below. |
| AI product surfaces: prompt bar, thinking, tool chips, approvals, streaming text | Beautiful UI | |
| Projects that already use Radix | Radix Primitives | Do not mix Radix and Base UI for the same component type. |
| Icons | `lucide-react` (installed) | |
| Charts, drag and drop, long lists, OTP | recharts · dnd kit · Virtuoso · input-otp | Install when the brief needs one. |
| Motion judgement: whether, how long, which easing | `emil` documents | `animation-standards`, `design-engineering` and `choreograph` are the ones worth reading. |

Aceternity UI (https://ui.aceternity.com) and 21st.dev (https://21st.dev/community/components) are inspiration links only. Their terms do not allow copying or automated collection: never fetch or reproduce their code; build your own take on the idea.

### Getting a component

- **Look up first.** Call `library_docs` for every library component you are about to use for the first time, all in one batch. Long documents return an outline: ask for the `section` you need, usually the anatomy and the API of the parts you use.
- **Installed packages** are imported directly: `import { Drawer } from '@base-ui/react/drawer'`.
- **Copied components** come through the shadcn CLI, from the project root, several per command: `npx --yes shadcn@latest add button dialog --yes --overwrite`, `… add @magicui/marquee`, `… add @rare-ui/animated-counter`, `… add @beautiful-ui/loading-state`. Run it before you style anything: `--overwrite` replaces those files, and some components add their own tokens to `src/index.css`. From then on change that file with `edit`, and point any colours a component added at your palette.
- **If a lookup or install fails,** read the types in `node_modules/<package>` and build on Base UI. Never guess props.
- **RareUI** code needs a visible credit link to https://rareui.com in the shipped page (a footer credit is enough), and must not be ported to another framework or resold. If the design cannot carry the credit, do not use it. Name every copied component and its licence in the summary.

### Rules that prevent the usual failures

**Base UI**
- The package is `@base-ui/react`, not `@base-ui-components/react`. Parts are namespaced: `Dialog.Root`, `.Trigger`, `.Portal`, `.Backdrop`, `.Popup`, `.Title`, `.Close`.
- Compose with `render={<Button />}`. `asChild` is Radix only. The rendered component must forward `ref` and spread props.
- Anchored popups need `Portal > Positioner > Popup`; offsets, side and alignment go on `Positioner`. Scale from the trigger with `origin-(--transform-origin)`; dialogs scale from their own centre.
- Enter and exit are CSS transitions on `data-starting-style:` and `data-ending-style:`. State styles use `data-open:`, `data-checked:`, `data-highlighted:`, `data-disabled:`, not Radix's `data-[state=open]`.
- With Motion: control `open`, wrap in `AnimatePresence`, put `keepMounted` on `Portal`, use `render={<motion.div …/>}` and include `opacity` in the exit so Base UI can tell when it ends.
- Drawer needs `Viewport` around `Popup` and `Content` inside it; set `swipeDirection`. Its popup follows the finger only if its transform uses the swipe CSS variables from the docs.
- Every dialog and drawer has a `Title`; every icon-only button has an `aria-label`. A tooltip is not a label and never appears on touch.

**shadcn/ui**
- Components read the semantic tokens in `src/index.css` (`bg-primary`, `text-muted-foreground`, `rounded-lg`). Change the tokens, not each component.
- Default controls are 32px high. Raise them to at least 44px wherever they are touched.

**Sonner**
- Mount one `<Toaster />` at the root, outside dialogs and transformed parents; call `toast()` from event handlers. `theme` defaults to light, and success and error are grey without `richColors`.
- Classes lose to Sonner's own styles. For a branded toast use `toast.custom()` with your own markup. Tie async work to `toast.promise`.

**cmdk**
- `Command.Dialog` needs a `label`. Include `Command.Empty`, and set `value` or `keywords` when the visible text is not what people type. Opening a palette from the keyboard is not animated.

**NumberFlow**
- It animates only when `value` changes, never on first render: start from another value and update it in an effect or on view. Pass a number and use `format`, `prefix` and `suffix`, not a preformatted string. Wrap numbers that change together in `NumberFlowGroup`, and use `tabular-nums`.

**Motion**
- Import from `motion/react`. `AnimatePresence` needs a direct child with a stable `key`; `mode="popLayout"` stops an exit from pushing its siblings.
- Interactive motion: ease-out, under 300ms (drawers up to 500ms), no `ease-in`, never from `scale(0)`; start at 0.95 with opacity. Things used all day do not animate.
- Wrap the app in `<MotionConfig reducedMotion="user">`: the CSS reduced-motion rule does not reach Motion.

**Tailwind 4**
- Tokens live in `src/index.css` under `:root` and `@theme inline`; there is no `tailwind.config.js`. Class names must be complete strings in the source: never build `bg-${color}`; use a lookup or `style`.
