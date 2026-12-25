# Web app patterns

What each kind of app needs to feel complete. Adapted from the Open Design templates (Apache-2.0, https://github.com/nexu-io/open-design), reworked for multi-screen React apps. Use the nearest one or two; ignore the rest.

## Analytics dashboard
- **Screens:** overview, one drill-down per main metric, saved views or reports.
- **Overview:** the metric that matters most, its change against the previous period and why it moved. Then a primary chart, a breakdown, and the rows behind it.
- **Works:** the date range changes every number and chart together; clicking a chart segment filters the table; CSV export contains exactly the filtered rows.
- **States:** no data for this range, partial data today, a source that failed to sync.

## Team and workspace admin
- **Screens:** members, roles, activity log, settings.
- **Members:** name, email, role, status, last active. Invite, change role, suspend and remove.
- **Works:** invitations stay pending until accepted; the last owner cannot be removed, and the app says why; every change is written to the activity log.

## Kanban and project tracker
- **Screens:** board, list view of the same data, task detail, "my work".
- **Card:** title, assignee, priority, due date, and progress only if there are subtasks.
- **Works:** drag between columns and reorder within one, with a "Move to" menu that does the same from the keyboard; inline add at the foot of a column; filter by person and label; overdue and blocked are visible without opening the card.
- **At 390px:** one column at a time with a column switcher.

## CRM and record keeping
- **Screens:** people or companies, record detail, pipeline, tasks due.
- **Detail:** key facts, a timeline of notes and events, next step. Adding a note puts it on the timeline at once.
- **Works:** stage changes update pipeline totals; duplicates are flagged when adding.

## Trading and monitoring terminal
- **Screens:** watchlist with a main chart, positions, orders, alerts.
- **Layout:** dense panels, compact rows, tabular figures; one focused panel can fill the window and Escape returns it.
- **Works:** crosshair with an exact readout; choosing an instrument updates every panel; an order goes ticket, review, confirm, filled, and then appears in positions.
- **Honesty:** label simulated data as simulated and show "—" for unknown values. Pair gain and loss colours with a sign or arrow.

## Creator and social analytics
- **Screens:** overview, content list, audience, schedule.
- **Works:** switching account changes every figure; posts sort by any metric; drafts can be scheduled and moved on a calendar.

## Inbox and messaging
- **Screens:** list, conversation, compose, search.
- **Works:** unread counts follow what is opened; sending appears immediately and can fail and retry; archive has undo; drafts survive leaving the conversation.

## Store and marketplace
- **Screens:** browse, product, basket, checkout, orders.
- **Works:** filters combine and can be cleared; quantity changes update totals; unavailable options are shown as unavailable; checkout keeps entries when a step fails.

## Editor and creative tool
- **Screens:** files, editor, share or export.
- **Works:** real undo and redo, visible saved state, keyboard shortcuts for the frequent commands, and an export that contains the actual work.

## Sign-in and onboarding
- **Screens:** sign in, create account, forgot password, verify code, first-run setup.
- **Works:** show and hide password; paste a whole code into the code field; wrong password and expired code both explain what to do next; setup can be skipped and resumed. Say in the summary that authentication is simulated.

## Documentation
- **Layout:** grouped navigation, article of 60–75 characters, "on this page" with the current heading marked.
- **Works:** search finds real headings, code blocks copy, previous and next links follow the navigation order.

## Landing and pricing
- **Only when asked.** The hero shows the actual product. Pricing: two to four plans, a monthly and annual switch that changes every price, a comparison table that reads at 390px, and answers to the questions that stop a purchase.
- Never invent customers, logos, quotes or usage figures.
