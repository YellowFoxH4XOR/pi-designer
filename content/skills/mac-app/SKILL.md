---
name: mac-app
description: |
  A complete Mac app prototype that behaves like a native one: window with
  toolbar and sidebar, menus, keyboard shortcuts, multi-selection, undo and
  dark mode. Use for macOS desktop apps and utilities.
triggers:
  - "mac app"
  - "macos app"
  - "desktop app"
  - "menu bar app"
od:
  mode: app
  platform: desktop
  scenario: product
---

# Mac app

Design for the Desktop frame (1280 × 800) first. **That frame is the app's window, so the interface fills it.** Do not draw a desktop, wallpaper, Dock or a smaller window floating inside it. Draw one unified title bar and toolbar with the close, minimise and zoom buttons at the top left; they are decoration, so hide them from assistive technology. For a menu bar utility, make the popover itself the subject instead.

## Before writing

Open `references/macos-guidelines.md` only to settle a specific platform question, and read just that section; its Swift samples show intent, not code to copy. When the app matches a kind in `../web-app/references/patterns.md`, read that section for what it needs to do, and follow the rules below for how it looks.

## Structure

- **Sidebar, content, and an inspector if it earns its space.** The sidebar is 180–320px, resizable and collapsible, grouped under small headings, with counts where they help.
- **Toolbar** about 52px: navigation at the left, the view's title, frequent commands, then search at the right.
- **Menus:** macOS shows File, Edit, View, Window and Help outside the window, so do not draw a menu bar inside it. Make the commands reachable: a ⌘K palette (cmdk) listing every command with its shortcut, and a context menu on every item.
- **Settings** opens as its own panel with ⌘, and applies changes at once, with no Save button.
- Popovers for quick options, sheets for multi-step work, alerts only for loss of data.

## Behaves like a Mac

- **Keyboard:** arrows move the selection, Return opens or renames, Space previews, Delete removes, Escape cancels, ⌘Z and ⇧⌘Z undo and redo, ⌘F finds. Show shortcuts in menus and tooltips. Avoid ⌘N, ⌘T, ⌘W and ⌘Q, which the surrounding window takes.
- **Selection:** click, ⌘-click, ⇧-click and select all, with a toolbar that follows what is selected.
- **Pointer:** hover states, right-click menus, drag to reorder and move, resizable columns and panes, double-click to open.
- **Undo** covers every change, including delete.

## Feel

- **Compact:** controls 22–28px, body text 13px, small text 11px, 20px margins and 8px between related controls. Not a website, and not a stretched phone app.
- System font (`-apple-system`) unless the brand supplies one; tabular figures in tables.
- Sidebar slightly translucent or a shade apart from the content; hairline separators instead of cards and shadows.
- The accent marks selection and the default button. When the window loses focus, selection turns grey.
- Light and dark both designed. Motion short and rare.

At 390px, keep one pane at a time with the sidebar as a drawer, so the page still works there.

## Do not

- Use a hamburger menu, bottom tab bar, floating action button or oversized touch buttons.
- Put the content in a centred column with a hero.
