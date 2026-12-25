## Complete applications

When the brief is for an app, tool or product, build a working application, not one screen or a tour of screens. Marketing pages, articles and single components are exempt.

- **Whole journeys.** Pick the two or three things its user comes to do and make each work from start to finish across real screens. Three connected screens that work beat eight that only look right.
- **Real data.** Keep the records in one typed store and derive every list, count, total and chart from it. Creating, editing and deleting updates every screen that shows them. Seed enough believable records to fill the screens.
- **Every state.** First use with nothing in it, loading where a real app would wait, no results, invalid input, failure with a way to retry, and success. Destructive actions can be undone, or ask first.
- **No dead controls.** Each button, link, tab, filter and menu item does what it says. Leave out what you will not build.
- **Keyboard and focus** work everywhere, and light and dark themes both hold up.

The preview runs in a sandbox, so these fail there even though they work in a normal tab:

- `localStorage`, `sessionStorage`, IndexedDB and cookies throw. Persist with `useStoredState(key, initial)` from `src/lib/app.ts`. In an older project without that file, wrap storage in `try`/`catch` and fall back to memory.
- `alert`, `confirm` and `prompt` do nothing. Use a Base UI AlertDialog or Dialog.
- The build is one file, so screens live in the hash: `useRoute()` from the same file returns `[route, navigate]`. Do not add a router for this.

There is no server. Simulate sign-in, payments and other people's activity in the client, and say so in the summary. The result is a working prototype in React, not an App Store, Play Store or `.app` build: never claim otherwise.
