---
name: android-app
description: |
  A complete Android app prototype in Material 3: navigation bar, app bars,
  floating action button, bottom sheets, real data and dark theme. Use for
  Android and Google Play apps.
triggers:
  - "android app"
  - "material design"
  - "google play"
od:
  mode: app
  platform: mobile
  scenario: product
---

# Android app

Design for the Mobile frame (390 × 844) first. **That frame is the phone, so the app fills it edge to edge.** Never draw a device, punch-hole, clock, battery or gesture bar, and never lay several phones side by side. Leave 24px clear at the top and bottom, where Android puts its own. Then adapt: from 600px replace the navigation bar with a navigation rail, and from 840px show list and detail side by side.

## Before writing

Read `../iphone-app/references/screens.md` in the first batch: what each phone screen needs is the same, and the rules below decide how it looks here. Open `references/android-guidelines.md` only to settle a specific platform question, and read just that section; its Kotlin samples show intent, not code to copy.

## Structure

- **Navigation bar** for 3–5 destinations, 80px tall, always labelled. The selected icon is filled and sits in a pill-shaped indicator.
- **Top app bar:** title at the left, at most three actions, the rest in an overflow menu. It takes a surface tint when content scrolls beneath it.
- **Back** always works and follows the route. Going deeper hides the navigation bar only on screens with their own bottom action.
- **Floating action button** for the single most important action on a screen, or none. It clears the navigation bar.
- **Bottom sheet** (Base UI Drawer) for supplementary choices, **dialog** for decisions, **snackbar** for brief feedback with Undo. Only one at a time.

## Feel

- **Colour roles, not raw colours:** primary, on-primary, secondary container, surface and its container levels, outline, error. Derive light and dark from one seed colour and map them to the project's tokens. Dark surfaces are tinted, not pure black.
- **Type:** Roboto or the brand's own. Headline 32/28/24px, title 22/16/14px, body 16/14px, label 14/12/11px.
- **Touch:** targets at least 48 × 48px, 8px apart. A state layer or ripple on press.
- **Layout:** 16px margins, 8px gutters. Depth comes from surface tone before shadow.
- **Shape:** full for buttons and chips, 12px for cards, 16px for the floating button, 28px for sheets and dialogs.
- **Motion:** 200–400ms, emphasised easing, containers that grow into the screen they open. Fade when reduced motion is on.

## Do not

- Use iOS patterns: centred large titles, a text Back button, inset grouped lists, iOS switches.
- Use a dialog where a snackbar would do, or a floating button for a minor action.
- Ask for every permission at first launch.
