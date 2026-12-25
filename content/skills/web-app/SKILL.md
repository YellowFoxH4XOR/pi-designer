---
name: web-app
description: |
  A complete, working web application: sign-in, navigation, several real
  screens, data people can create, edit and delete, and every state in
  between. Use for dashboards, admin tools, SaaS products, boards, editors,
  trackers and marketplaces.
triggers:
  - "web app"
  - "dashboard"
  - "admin panel"
  - "saas"
  - "kanban"
  - "crm"
  - "internal tool"
od:
  mode: app
  platform: desktop
  scenario: product
---

# Web app

Build the product someone uses, not a picture of it or its marketing site. Open on the main screen with believable data already in it. Build a landing, pricing or sign-in page only when the brief asks for one, or when the app plainly needs it to make sense.

## Before writing

Read `references/patterns.md` in the first batch and use the one or two patterns nearest the brief. They describe what each kind of app needs, not how it should look.

## Shell

- **Up to five sections:** a top bar. **More, or nested ones:** a sidebar of 220–260px that collapses to icons and becomes a Base UI Drawer below 768px. Never both with the same links.
- One primary action per screen, in the same place on each.
- The current section, open record, filters and tab live in the route, so Back and a reload return to the same view.
- ⌘K opens a cmdk palette when the app has more than about four screens or a long list to search. `/` focuses search. Escape closes the top layer only.

## Screens

- **Lists and tables:** search, sort, at least one filter, multi-select with bulk actions, a row menu, and a count that follows the filter. Right-align numbers in tabular figures. Keep the header visible. At 390px show rows as compact list items, not a table that scrolls sideways.
- **Detail:** open beside the list when people move through many records; use a full page when they stay on one.
- **Forms:** label above the field, validate on blur, show the error under the field and keep what was typed. Disable submit only while saving.
- **Charts** answer a question the screen asks. Label axes and units, show exact values on hover and focus, and keep every number consistent with the tables and totals beside it.
- **Settings** change something visible: theme, density, name, notifications.

## Do not

- Wrap every block in an identical card, or open with four stat tiles because dashboards usually do. Lead with what the user came to act on.
- Add a marketing hero, testimonials or feature grid to a tool.
- Show controls that do nothing.
