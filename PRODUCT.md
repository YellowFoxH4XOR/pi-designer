# πDesigner

<!-- impeccable:product-schema 1 -->

## Platform

web

The interface is implemented with web technology inside a native macOS AppKit/WKWebView shell. The product is a macOS desktop app only; the loopback server is internal infrastructure, not a supported browser product. There is no phone/tablet client.

## Users

The primary user is the owner of this local project, making web, mobile, and desktop prototypes and handing those files to a coding editor.

## Product Purpose

Turn a brief into editable interface files, preview them at device sizes, and refine them with a coding agent already installed on the Mac.

## Operating Context

Go daemon, SQLite projects, Preact UI, the chosen agent CLI in a pseudo-terminal. The macOS app owns a bundled daemon. An MCP stdio server exposes the workspace to coding editors.

## Capabilities and Constraints

- Prototypes, complete application prototypes (web, iPhone, Android, Mac), interface motion, slide decks, and website-clone workflows. Application prototypes are working React apps that follow each platform's conventions, not compiled native apps.
- Free, unnotarized Apple silicon DMGs through the public GitHub Releases page. Ad-hoc signing only: no paid Apple account, Developer ID certificate or notarization. Settings offers a manual-download fallback. Optional free Sparkle signing keys can enable verified automatic updates later; without keys, automatic installation stays disabled. Automatic checking and download/install-on-quit remain user-controlled when configured.
- Preserve the complete bundled design-system catalog, skills, existing project files, and MCP integration.
- The user's installed agent CLIs are the only generation engines: pi, Claude Code, Codex, Antigravity, GitHub Copilot, omp and opencode, all in a terminal. There is no built-in chat. Models and credentials remain with each CLI.
- No image generation, video generation, cloud accounts, billing, or fabricated collaboration features.
- Web, mobile, and desktop remain prototype preview viewports inside the Mac app. They are not separate πDesigner clients or claims of generated native applications.
- Finish and verify desktop Mac window sizes, native menus, keyboard operation, and the local app bundle. No mobile-app UI work is in scope.

## Brand Commitments

The user requested the workspace structure and usability of OpenDesign Cloud, rather than the original terminal-like three-pane shell. The app logo initially took inspiration from the PiDesk logo in `/Users/akki/Desktop/Projects/omp-ui/apps/desktop/public/app-icon.svg`. An intermediate design used an artboard/nib app icon and the upstream pixel agent mark. The confirmed name is **πDesigner**, using the Greek π rather than the written “Pi”. The user subsequently rejected the πDesk-like lavender π tile and delegated a designer-specific logo redesign. The app now uses a distinct vermilion/ivory/ink pen-nib, Bézier-curve and artboard mark; no π monogram is required in the app icon. The user initially selected a dark creative workspace, then corrected the preference to **light themed**. The redesigned layout remains; the implemented workspace uses cool gray navigation, an off-white canvas, white working surfaces, charcoal text, and warm coral actions. The existing app mark is retained. A standalone π identifies the pi agent; the other agents use their own marks. Keep app and agent identities distinct.

## Evidence on Hand

- Local reference screenshots under `open-design/docs/screenshots/product-tour/`.
- PiDesk SVG and application icon in the sibling `omp-ui` checkout.
- Real design-system data under `content/design-systems/`.
- Existing Go APIs for projects, files, conversations, agent terminals, catalog, preview, and MCP.

## Product Principles

- Start with the design task, not implementation plumbing.
- Make the artifact the focus of the studio.
- Show the agent's work in its own terminal; Studio, project statuses and native Mac activity report only which agents are open.
- Closing/minimizing the window keeps agents running; menu-bar/notch activity remains available in the background. Explicit Quit stops execution.
- Expose working features only; never fill the shell with inert product promises.

## Open Decisions

The user's latest preference establishes the light workspace as the implemented visual direction. An alternate dark theme and theme-switching control are not currently implemented; future theme support remains an open decision.
