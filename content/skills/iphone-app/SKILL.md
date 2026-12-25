---
name: iphone-app
description: |
  A complete iPhone app prototype that behaves like a native one: tab bar,
  push navigation, sheets, real data and dark mode. Use for iOS apps.
triggers:
  - "iphone app"
  - "ios app"
  - "app store"
od:
  mode: app
  platform: mobile
  scenario: product
---

# iPhone app

Design for the Mobile frame (390 × 844) first. **That frame is the phone, so the app fills it edge to edge.** Never draw a device, bezel, Dynamic Island, clock, battery or home indicator, and never lay several phones side by side. Leave 54px clear at the top and 34px at the bottom, where iOS puts its own. In the wider frames, centre the app in a 430px column on a plain background, or show a second column where an iPad would.

## Before writing

Read `references/screens.md` in the first batch. Open `references/ios-guidelines.md` only to settle a specific platform question, and read just that section; its Swift samples show intent, not code to copy.

## Structure

- **Tab bar** for 3–5 top-level sections, each with an icon and a label. No hamburger menu. Each tab keeps its own place and scroll position. Tapping the current tab returns to its root.
- **Push** for going deeper: the new screen slides in from the right, with Back at the top left, and dragging from the left edge goes back. The tab bar stays visible.
- **Sheet** for one self-contained task: Base UI Drawer, with a grabber, Cancel and Done, swipe to dismiss. Never stack sheets.
- **Alert** for a decision that cannot be undone. Two buttons, the destructive one in red and named for what it does.
- Large 34px title at the root of a tab, shrinking to a 17px centred title on scroll.

## Feel

- **Type:** the system font (`-apple-system`) unless the brand supplies one. Body 17px, secondary 15px, smallest 11px.
- **Touch:** targets at least 44 × 44px. Main action within reach of the thumb. Show the press on touch down.
- **Lists:** inset grouped, rows at least 44px, separators inset to the text. Swipe actions also appear in a menu.
- **Controls:** iOS switches, 2–5 part segmented controls, search under the title. Inputs at 16px or larger so Safari does not zoom, with the right `inputmode` and `autocomplete`.
- **Motion:** springs of about 0.35s that can be interrupted. Fade instead when reduced motion is on.
- **Colour:** one tint for everything tappable. Light and dark both designed.
- Ask for a permission at the moment it is needed, after saying why.

## Do not

- Use Android patterns: floating action button, snackbar, ripple, top tabs.
- Show a logo splash screen, or a full-screen spinner where a skeleton would do.
- Require an account before the app has shown anything useful.
