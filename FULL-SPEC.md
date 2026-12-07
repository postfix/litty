> Superseded by `docs/designs/tmux-automation-engine.md`: the browser workspace was replaced by a tmux automation engine. Sections 10.2–10.3 (Jev data policy) still apply and are cited from the design.

# Agent Session Workspace — full specification

**Version 1.5 · 2026-12-05**

Complete reading copy. Session tabs occupy the bottom bar; the owning tab highlights when attention is detected. Artifact tabs sit directly above the terminal. Clicking an artifact opens it immediately across the whole viewport, covering terminal and sidebar. The resizable right panel contains only owning-session and service information, with no subagent list. The coding agent's terminal handles prompts, answers, approvals and native settings. The application adds no prompt field, question/approval form, or answer submission button. There is no Discard draft control, visible native-input label, or tmux dependency.

New session selects the installed agent and project directory. The application has no Profiles or Input control page. Automation uses an Outlook-style list of named rules with conditions, exceptions and an action. Add condition and Add group build ALL (AND) or ANY (OR) expressions using contains, does not contain, equals, does not equal, starts with, ends with and empty/not-empty checks. Rules can be reordered, switched on/off, edited, tested or deleted, with Stop processing further rules for the same event. Deterministic conditions work with Jev turned off. A rule can send an agent prompt, run a script/program as a separate daemon-managed job, or show an attention popup and switch to the exact source terminal. The popup has no answer controls; the user responds in the native terminal. Program progress stays in the owning session's information panel and output logs open through its artifact tabs.

Save session records the open terminal workspace and exact native conversation references; startup restores the latest saved layout, reattaches live sessions, or uses supported native resume after a restart. Restoration does not replay prompts, answers, program jobs or notification actions.

Open [the 24-scenario interactive mockup gallery](mockups/gallery.html) alongside this document. The mockups use local illustrative state and do not execute agents, scripts, programs, real approvals, or Jev calls. Save/startup controls demonstrate snapshot behavior; native resume and telemetry still require implementation and live verification.

## Contents

- [Main specification](#main-specification)
- [UX and mockups annex](#ux)
- [Terminal transport annex](#transport)
- [Agent adapters and automation annex](#adapters)
- [Acceptance and traceability](#acceptance)
- [Decisions and correction ledger](#decisions)
- [Sources and evidence](#sources)
- [Review and readiness](#review)

---

<a id="main-specification"></a>

## Package part: Main specification

Source document: `SPEC.md`.

# Agent Session Workspace

## Implementation specification, version 1.5

**Date:** 2026-12-05  
**Status:** Proposed implementation baseline with reviewed requirements and explicit compatibility gates.  
**Audience:** Frontend, daemon, adapter, and verification engineers.  
**Product name:** “Agent Session Workspace” is a descriptive working title.

The product is a local browser workspace for Codex, Claude Code, Agy / Antigravity CLI, and Oh-my-pi. Its primary interaction is a **terminal session paired with a resizable agent/service information panel**. A tmux-style session selector sits at the bottom of the workspace. Artifact tabs sit directly above their owning terminal. Clicking an artifact opens it immediately in a **full-viewport reader covering both terminal and right panel**. The right panel contains only agent/service information: progress, status, service health and program jobs. A session needing attention has its tab highlighted in the bottom selector. Users type and send prompts through the native agent terminal. The host adds no prompt field, generic Submit button, Discard draft control, or “Native terminal input” label.

The application owns agent processes through direct pseudoterminals. **tmux is not a dependency, transport, persistence mechanism, or optional prerequisite.** A long-lived local daemon owns PTYs; browser connections attach to its sessions.

The daemon can detect attention using deterministic rules and optional Jev. Rules use an Outlook-style conditions, exceptions and action editor, with literal contains/does not contain and nested ALL/AND or ANY/OR groups. An enabled rule can show a notification and switch to its source terminal, deliver a registered prompt to a configured agent destination, or run a program/script as a separate daemon job. All questions and approvals are answered in the native terminal. The product has no subagent panel or browser answer form.

### How to read the package

- This document defines product behavior, domain ownership, system boundaries, workflows, and implementation scope.
- The UX, terminal transport, and agent adapter annexes expand the contracts.
- ACCEPTANCE.md defines executable acceptance scenarios and traceability.
- DECISIONS.md distinguishes established user requirements, necessary derivations, and proposed defaults.
- SOURCES.md records documentation provenance and the limits of source verification.
- The mockups are interactive illustrations. They do not run a PTY, an agent, a classifier, or real approvals.
- FULL-SPEC.md is a generated reading copy containing the specification and annexes. The split source documents remain the editable source of truth.

**Authority:** Explicit user constraints → numbered requirements in this specification → normative annex contracts → schemas → examples and mockups. Conflicts are defects to resolve, not permission to pick whichever implementation is easier. Mockup text and sample counts are illustrative.

**Normative language:** MUST and MUST NOT are requirements for the proposed v1 baseline. SHOULD permits a documented, reviewed exception. MAY describes an optional capability. Proposed defaults are a complete reference choice, not a claim that the user separately approved every numeric limit or dependency.

---

## 1. Product requirements and scope

### 1.1 Established requirements

| ID | Requirement | Provenance |
|---|---|---|
| U-01 | Provide a browser terminal workspace based on wterm. | User’s initial product concept. |
| U-02 | Support the real Codex, Claude Code, Agy, and Oh-my-pi programs. | User’s explicit agent list. |
| U-03 | Show agent artifacts and attention notices; questions and approvals remain in the native terminal. | Initial concept, narrowed by the latest explicit correction. |
| U-04 | Use keyword matching and Jev to improve ambiguous state/request decisions. | User’s detector proposal. |
| U-05 | Require no tmux installation or runtime integration. | User’s explicit removal of tmux. |
| U-06 | Allow automatic delivery of needed prompts to controlled sessions. | User’s automation proposal. |
| U-07 | Make a resizable right panel, paired with a concrete terminal session, the primary UI feature. | User’s stated priority. |
| U-08 | Keep the right panel exclusive to the owning terminal’s agent/status/progress, services and program jobs; remove the subagent list. | Latest explicit user correction supersedes earlier child-panel requests. |
| U-09 | Follow the accepted Codex-style terminal-and-panel concept and provide full specifications with mockups. | Accepted interactive design and current request. |
| U-10 | Clicking an artifact tab above the terminal opens the artifact across the whole application viewport, including the area normally occupied by the terminal and sidebar. | User’s explicit clarification; no intermediate small preview or Expand action. |
| U-11 | Keep the session selector at the bottom in the tmux-style position and highlight the relevant session when its agent needs attention. Put artifact tabs directly above the owning terminal. | User’s explicit correction of the assistant’s top-session-bar interpretation. |
| U-12 | Remove the Needs your answer form. Provide Show popup and switch to terminal as an automation action, with an informational popup and no browser answer/approval controls. | Latest explicit user correction supersedes the earlier answer-popup concept. |
| U-13 | Provide no additional prompt field, generic Submit button, Discard draft control, or “Native terminal input” text. Users interact directly with the real coding-agent terminal. | User’s explicit request to remove redundant input UI because the terminal already handles prompts. |
| U-14 | Show an Automation rules list with independent per-rule on/off and Delete controls, plus Add/Edit for the selected rule. | User’s explicit requirement for managing multiple rules rather than a singleton editor. |
| U-15 | Keep native agent configuration in the agent terminal. Provide no Profiles page or duplicate model/permission/reasoning settings. New session asks only for agent and project/working directory. | User’s explicit removal of redundant agent settings and extra launch fields. |
| U-16 | Support deterministic literal keyword automation with Jev disabled. | User’s explicit request for pure keyword-based rules. |
| U-17 | Let a rule run a configured program or script as a separate job, with status, output, cancellation and timeout. | User’s explicit request to run scripts/programs in addition to agent prompts. |
| U-18 | Provide Save session and automatically restore the latest committed workspace save at startup, including terminal sessions, native conversation references and layout, without tmux. | User’s explicit save/restore request, analogous to tmux-resurrect. |
| U-19 | Build automation rules like mailbox rules: conditions and exceptions, contains/does not contain and other literal operators, AND/OR combinations, independent controls and ordered processing. | Latest explicit user request for Outlook-style rules. |

### 1.2 Release boundary

V1 is a single-user local application. It hosts multiple concurrent agent sessions and multiple browser views of the same daemon. It preserves each agent’s native terminal experience, credentials workflow, and own permission model.

The reference implementation uses a TypeScript frontend and Node/TypeScript daemon, a bundled wterm/Ghostty core, a platform PTY binding, and local SQLite metadata. This is an implementation choice for this application, not a constraint on the languages of repositories that agents work on.

The desktop targets are Linux, macOS, and Windows. Each platform release is gated independently on PTY, process-stop, encoding, rendering, and adapter tests. Support for the host application does not imply that every upstream agent binary supports every host OS or version. An unavailable agent is shown as unavailable; it is not silently substituted.

V1 includes:

1. Agent selection, direct PTY sessions, tabs, and split session pairs.
2. Session-bound panel state, artifacts, owning-agent activity, services and program jobs; no subagent panel.
3. Native terminal interaction for every question/approval, with source-bound notification and terminal navigation.
4. Rules plus optional configured Jev classification.
5. Durable prompt actions with manual input ownership and separate configured program jobs.
6. Reconnection while the PTY-owning daemon remains alive, within explicit replay retention.
7. Local configuration, diagnostics, bounded storage, archive, and explicit stop.
8. An ordered rule engine with literal conditions, nested AND/OR groups, exceptions, effects-free testing, popup/source-terminal navigation, configured prompts and program/script execution.
9. Explicit workspace saves and automatic startup restoration using live reattachment or validated native conversation resume.

The first release does not implement remote multi-user tenancy, a general-purpose replacement chat UI, arbitrary recovery of live PTYs after daemon death, automatic source-control merges, a plugin marketplace, a general autonomous planner, or a replacement sandbox for the agent. These exclusions keep the session workspace implementable without hiding essential scope inside future infrastructure.

### 1.3 Capability index

All capabilities below are material because they implement an explicit user outcome or protect its correctness.

| Capability | ID | Observable success | Primary owner |
|---|---|---|---|
| Launch and retain an agent | C-01 | Agent appears in a stable session and survives browser detachment. | Session manager |
| Own a terminal/panel pair | C-02 | Status, artifacts, and notices always belong to the displayed terminal. | Workspace controller |
| Inspect immutable artifacts | C-03 | User sees the selected artifact revision and can inspect updates deliberately. | Artifact registry |
| See owning-session information | C-04 | The panel reports only its owner’s status/progress, services and program jobs; no subagent list. | Session information projection |
| Recognize attention requests | C-05 | Current attention evidence produces a deduplicated item. | Observation pipeline |
| Notify and switch terminal | C-06 | One configured action shows an informational notice and selects its exact source terminal, without sending input. | Notification dispatcher |
| Deliver prompts automatically | C-07 | A configured action reaches the intended agent at a valid input opportunity. | Prompt dispatcher |
| Restore a browser view | C-08 | The same process is reattached and terminal replay is complete or explicitly unavailable. | Transport coordinator |
| Retain manual control | C-09 | Human drafts and input ownership are preserved across automation and other views. | Input arbiter |
| Stop, archive, and recover metadata | C-10 | Lifetimes and uncertain outcomes are accurately represented. | Session manager / store |
| Render previews safely | C-11 | Artifact content cannot acquire workspace administration privileges. | Preview service |
| Operate and verify the application | C-12 | Compatibility, bounds, and failures are observable and testable. | Diagnostics / release tooling |
| Run configured programs | C-13 | One authorized trigger starts one attributed program job with visible outcome and artifacts. | Program runner |
| Save and restore workspace | C-14 | Latest committed save restores sessions/layout once, reattaching live processes or resuming native conversations in new generations. | Workspace restore coordinator |

---

## 2. Core invariants

These invariants are cross-component contracts. Every implementation phase must preserve them.

| ID | Invariant |
|---|---|
| INV-01 | A mounted session pair has one immutable sessionId. Selecting a different session mounts/selects a different pair; asynchronous events cannot retarget an existing pair. |
| INV-02 | Every event affecting a process instance carries sessionId and generation, explicitly or through an authenticated single-session transport binding; stale generations cannot mutate its successor. |
| INV-03 | The right panel contains only its owning session’s status/progress, service information and program jobs. It has no subagent list, artifact viewer, file list or answer form. Artifact tabs above the terminal and the full-viewport reader retain explicit session/generation ownership. |
| INV-04 | A browser connection never owns the lifetime of the agent process or PTY. |
| INV-05 | Exactly one designated terminal protocol responder returns device/status/geometry replies to a PTY. Browser mirrors and replay do not duplicate them. |
| INV-06 | Human input, agent-input automation and PTY resize pass through the session input arbiter. Program jobs use separate launch arbitration. Notification/navigation actions neither acquire a writer lease nor write to the PTY. Applicable authority checks occur immediately before effects. |
| INV-07 | Successful admission to an input queue is distinct from delivery to the OS, acceptance by an agent, and completion of a task. Unknown outcomes remain unknown. |
| INV-08 | A fresh terminal is restored from a complete compatible replay prefix or a separately implemented and verified snapshot mechanism. An arbitrary output tail is never advertised as full restoration. |
| INV-09 | Artifact revisions are immutable byte snapshots. Opening a new revision is explicit and never silently replaces content currently being reviewed. |
| INV-10 | Native events outrank inference only within their actual scope and lifetime. Support for some hooks does not suppress inference for unrelated questions. |
| INV-11 | Jev classifies observations or selects registered templates; a classifier result alone cannot grant permission, select arbitrary executable code, or create an unconfigured workflow. |
| INV-12 | Workflow actions are deduplicated by durable trigger/action identity and pinned source/destination scope. Uncertain prompt writes or program spawn attempts are never automatically retried. |
| INV-13 | A popup is informational only. Showing, dismissing or restoring it cannot answer a native question, approve an operation, replay input or claim that a native interaction completed. |
| INV-14 | Terminal/process liveness, task progress, transport attachment, attention state, and automation state are separate facts. Quiet output does not prove completion. |
| INV-15 | Observed text and artifacts are data. Rendering or classifying them does not execute instructions they contain in the workspace host. |
| INV-16 | The native coding-agent terminal is the only manual prompt, question-answer and approval input path. The host has no prompt composer, generic Send/Submit control, answer form or approval-response button. |

---

## 3. Domain vocabulary and ownership

### 3.1 Entities

| Entity | Definition and identity |
|---|---|
| Workspace | Local project context with allowed filesystem roots, internal agent launch descriptors, tasks, and preferences. workspaceId is app-generated. |
| Task | A user or configured workflow assignment. It can have several participating sessions and immutable evidence references. |
| Session | Logical agent conversation/work context represented by stable sessionId. |
| Generation | Monotonic integer identifying one launched process instance within a session. Resuming a provider conversation still creates a new generation. |
| View | One terminal-and-panel pair in a browser layout. viewId is distinct from sessionId; its session association is immutable. |
| Layout profile | A persisted arrangement for one browser profile/client. It prevents two browsers from fighting over saved widths and selections. |
| Session information | Current owner status/progress, services and separately owned program jobs; no child-agent roster. |
| Artifact | A logical published output with an artifactId, owner, kind, title, and immutable revisions. |
| Artifact revision | Exact captured bytes, SHA-256 digest, media type, byte length, and capture metadata. |
| Attention notice | A bounded informational message tied to one source session/generation and trigger occurrence. It is not a native question or response handle. |
| Workflow action | A closed union of submit_prompt, run_program and notify_terminal intents, each with a stable actionId, sourceScope and workflow origin. |
| Prompt action | A durable intent to deliver one normal agent message to a specific destination session/generation; the source terminal can be different. |
| Program job | A daemon-owned process execution identified by jobId/actionId and pinned source session/generation, independent of the agent PTY. |
| Delivery attempt | The single planned attempt for an immutable prompt action, with ordered stage/submit or native-call steps and recorded outcomes. |
| Input lease | Exclusive permission for one browser or dispatcher operation to supply user-like input and control terminal size. |
| Observation | Evidence from the PTY, native hook, adapter, file system, process manager, or classifier, including its provenance and freshness. |
| Workflow rule | A named source/event selector, condition tree, optional exception tree, one action, enabled authority and bounded transition policy. |
| Rule set | A revisioned ordered list of rules; its stored order determines evaluation for each new event. |
| Rule observation | One immutable finite event record, with exact source generation and field availability; all conditions in a rule inspect this same record. |
| Workflow run | One durable execution of a rule from a root trigger, with shared budgets/deadline across all child verification runs and correction prompts. |
| Saved workspace snapshot | A versioned, checksummed metadata/layout checkpoint with snapshotId/saveOperationId and explicit native conversation references for open sessions. |
| Restore operation | A durable idempotent mapping from snapshot entries to verified live generations or one attempted native-resume generation per logical session. |

### 3.2 Sources of truth

The daemon is authoritative for session identities, process generations, PTY ownership, pending actions, attention notices, owning-session information, and artifact revisions. SQLite stores durable metadata. An actor/serialized mailbox per session owns transitions involving its live process.

The browser owns transient focus, pointer position, selection, and the act of reading. Layout preferences are persisted per layout profile and session. The browser does not infer a session’s identity from its title or working directory.

Upstream agents own conversation semantics, native tool permissions, tool execution, and provider histories. The application records evidence from them but cannot promote “text says done” into verified task completion.

Provider-native IDs are stored as scoped external references:

~~~json
{
  "provider": "oh-my-pi",
  "sessionId": "sess_01",
  "generation": 3,
  "nativeConversationId": "provider-conversation-value"
}
~~~

Native IDs must never replace the application’s identity boundary.

Native conversation and passive event IDs retain their provider type and namespace. Unsupported numeric IDs are rejected, never rounded or silently converted.

### 3.3 Session information ownership

Each panel belongs to its terminal's exact session/generation. It shows that owner’s status/progress, services and source-attributed program jobs. It contains no subagent list or cross-provider worker list. Independent terminals remain in the bottom selector. Provider/model names never establish another session’s identity or ownership. Native children may remain visible inside the provider’s own terminal interface; the host does not collect a child roster for this release.

---

## 4. Reference architecture

~~~mermaid
flowchart TB
    subgraph Browser["Browser workspace"]
        Pair["Session pairs"]
        Preview["Artifact viewers"]
        Dialog["Attention notices"]
    end
    subgraph Daemon["Local daemon"]
        Session["Session actors and input arbiter"]
        Observe["Native adapters, rules, Jev"]
        Artifacts["Artifacts and session information"]
        Store["SQLite and replay storage"]
        Jobs["Program jobs"]
    end
    PTY["Direct PTYs and agent processes"]
    Files["Registered workspace files"]
    Programs["Configured program processes"]
    Pair <--> Session
    Dialog <--> Session
    Session <--> PTY
    Session <--> Observe
    Session <--> Store
    Observe --> Artifacts
    Files --> Artifacts
    Artifacts --> Preview
    Artifacts <--> Store
    Observe --> Jobs
    Jobs --> Programs
    Jobs <--> Store
    Jobs --> Artifacts
~~~

### 4.1 Modules

| Module | Responsibilities | Must not own |
|---|---|---|
| HTTP/WebSocket server | Authenticated local API, stream attachment, static assets, typed errors. | Agent permission policy |
| Session manager | Launch, identity, process group/job ownership, generation, exit and archive. | Browser focus |
| Terminal host | PTY I/O, headless terminal state, protocol replies, ordered stream, replay. | Workflow policy |
| Input arbiter | Writer lease, manual draft reservation, generation and state checks, resize owner. | Classifier judgments |
| Observation pipeline | Native events, screen candidates, state evidence, Jev requests. | Automatic authorization |
| Notification dispatcher | Durable notice identity, source-bound presentation and terminal selection. | Answering native questions or writing approval keystrokes |
| Prompt dispatcher | Agent-message actions, input guards, adapters, acceptance tracking and uncertainty. | Program process execution |
| Program runner | Durable spawn intents, owned process groups/jobs, cancellation, timeout, output capture and exit outcome. | Agent PTY input or native permission decisions |
| Artifact registry | Safe capture, immutable revisions, association, rendering metadata. | Executing artifact content |
| Session information projection | Owner status/progress, services, job state and freshness. | Collecting/displaying a subagent roster |
| UI store | Pair ownership, stable selections, layouts, feedback, dialogs. | Process lifetime |

### 4.2 Reference stack and packaging

The reference stack is TypeScript for UI/controller code, a Node runtime for the daemon, wterm with the Ghostty core, a native PTY binding, and SQLite. A UI framework may be React, Vue, Svelte, or a thin vanilla shell; the contracts do not depend on framework state libraries.

The release artifact should bundle its supported runtime and native dependencies. Users install the workspace application and the agent CLIs they want to run. They do not install tmux, a desktop Ghostty application, a database server, or a separate terminal gateway.

Exact dependency versions and source digests MUST be pinned in the implementation repository before compatibility gate G-01. This specification does not pretend that current documentation is a tested dependency lockfile.

**Required compatibility work:** current wterm input callbacks include terminal-generated replies as well as human input. A maintained origin-aware host adapter or small pinned patch is required for a server-authoritative terminal. Suppressing only one core callback is insufficient if the DOM wrapper itself emits replies. The terminal annex defines the contract and test gate. [S01–S04]

### 4.3 Concurrency and fault isolation

Live effects are serialized per session. Independent sessions run concurrently. Global artifact discovery, hashing, preview parsing, and classification use bounded worker pools. A slow classifier, artifact parser, or browser must not block the PTY read path.

SQLite transactions cannot include an external PTY write atomically. Input intent is persisted before dispatch; its status progresses based on evidence. A crash between an external effect and a status update produces an uncertain action, not an automatic retry.

---

## 5. Session-bound UI specification

### 5.1 The workspace unit

**UI-001:** A session pair consists of terminal, divider, and right panel. All three have the same immutable sessionId binding.

**UI-002:** The session selector sits at the bottom of the workspace and selects complete pairs. Session-owned artifact tabs sit directly above each terminal. Clicking an artifact immediately opens the full-viewport reader. Splits contain complete pairs. Moving a pair moves its information panel and artifact-tab ownership with it. There is no persistent Answer tab.

**UI-003:** A session may be displayed at most once in one client’s current layout tree. Opening it again focuses that view. Other clients may observe it under the internal input lease rules. If another window currently owns input, show a concise read-only banner with a functional **Take control** action. Successful takeover preserves native pending input, focuses the terminal, and removes the banner. The host has no dedicated Input control page, navigation item, draft preview, or lease-management screen.

**UI-004:** Each session/layout-profile combination persists panel width, collapsed state, selected artifact and revision, viewer position, expanded service/job details, and selected panel section. Switching sessions restores that state.

**UI-005:** Every asynchronous UI update is reduced into the store for its own sessionId and generation. An active-tab pointer must never be used to route incoming artifacts or notices.

### 5.2 Right panel composition

The resizable right panel contains only its owning agent/session header, observed activity/progress, service/connection health, queue progress and program-job status. It contains no subagent panel, child count, artifact list/viewer or detailed response form. Independent sessions remain in the bottom selector. The native terminal owns all question answers, permissions and approvals.

**UI-006:** Reported owner status identifies its source/freshness when inference matters. Missing current evidence produces Unknown or Stale; it does not fabricate progress.

**UI-007:** Session labels and file names are not identifiers. Duplicate labels remain distinguishable by context and stable session/artifact references.

### 5.3 Resizing and compact layouts

The reference information-panel width is 28% of the pair’s content width. The proposed expanded minimums are 240 CSS px for the panel and 320 CSS px for the terminal, plus a 10 px interactive divider. Pointer dragging and keyboard arrows adjust the divider; Home/End move to legal bounds. Width changes are clamped to the actual pair bounds. Opening an artifact does not resize this panel; the full-viewport reader covers the entire workspace.

A pair narrower than 700 CSS px uses the documented compact layout: terminal above panel, with each retaining its owner. Multiple horizontal pairs that no longer fit reflow to a vertical arrangement while preserving the saved desktop ratios. The UI must not silently bind one shared panel to whichever terminal last received a keystroke.

**UI-008:** Only the controlling view’s terminal dimensions resize the underlying PTY. A read-only observer can change its visual panel width, but its terminal fits/scrolls the authoritative terminal size without imposing a new PTY size.

**UI-009:** Dragging a divider updates the visual layout immediately and coalesces PTY resizes. The final applied grid size is acknowledged by the daemon. Hidden or zero-sized views never send a zero-row/column resize.

Collapse and restore are view operations. A collapsed panel retains its state and attention indicator.

### 5.4 Artifact reading behavior

**UI-010:** An open artifact viewer is pinned to an immutable revision by default. A new revision adds an Updated indicator and explicit “View latest” action.

**UI-011:** New artifacts and service/job updates do not steal focus, reset reading position, or switch the selected file.

**UI-012:** An explicitly selected artifact is pinned to its exact revision. Its viewer identifies the revision and whether newer content exists; a notification does not automatically open or replace artifact content.

Markdown, source text, diffs, diagrams, raster images, PDF, and isolated HTML/application previews are supported view kinds. Unsupported types receive metadata and a download/open action; they are not executed.

### 5.5 Attention and native input

**UI-013:** Attention highlights the owning tab in the bottom selector with persistent contrast plus text/icon. Selecting a tab does not claim that a native question was answered. A default detector only highlights; an explicitly enabled notify_terminal rule additionally switches to its exact source terminal and shows a notice. Repeated output/replay cannot multiply the same notice.

**UI-014:** A notice identifies its source session, generation and configured trigger/message. It has no question fields, answer choices, Submit, Allow or Deny controls. Show popup and switch to terminal reveals/selects that exact source terminal, returning from the reader while preserving its view position. It never chooses an unrelated active tab or opens artifacts automatically.

**UI-015:** Dismiss acknowledges only the local notice. It does not answer/cancel a native question, grant permission, interrupt an agent or erase native input. The underlying observed attention may remain until later evidence changes it.

**UI-016:** All typing, question answers and approval decisions happen in the agent’s native terminal. The host has no prompt field, generic Send/Submit, Discard draft, Native terminal input caption or request-specific answer form. Automation respects the internal human-input reservation. Switching/focusing a terminal does not acquire its writer lease, clear text or send a key; a read-only viewer keeps the existing Take control behavior.

### 5.6 Navigation, accessibility, and appearance

Every primary operation must be keyboard reachable with visible focus. Split dividers expose orientation and current value. Dialog focus is trapped while modal and restored to the originating control when closed. Escape closes a presentation-only popup but does not fabricate a provider response.

The application chrome follows system light/dark appearance and supports reduced motion. The terminal’s canonical theme/configuration is an ordered session property; an observer’s local chrome preference does not silently change terminal query responses or replay semantics. Status color always has a text label. Terminal-native shortcuts remain available; host shortcuts must be configurable and avoid silently consuming agent input.

A compact viewport is a supported presentation of the same application, not a separate conversation model. The bottom session selector and above-terminal artifact tabs remain reachable, artifact readers fill the viewport, and the terminal/information panel may stack when narrow.

### 5.7 Full-screen artifacts and informational popups

**UI-017:** Clicking any artifact tab above the terminal immediately opens its exact revision in a full-viewport reader, covering terminals and information panels. The toolbar provides artifact navigation, owner/revision and Close/Return to terminal. No small preview or Expand step precedes it. The terminal remains mounted and parsing beneath it; reader keys cannot reach its input.

**UI-018:** PDF, broad diffs, diagrams and documents use the same full-screen surface. It has no agent sidebar or terminal drawer. Close restores terminal scroll, native input and split/panel geometry without changing the accepted PTY size. Browser/OS fullscreen is not required.

**UI-019:** Show popup and switch to terminal is one configured automation action. It reveals the exact triggering source terminal and opens a centered informational notice with its owner and message. Preserve any artifact reading location for later return; do not open unrelated artifacts or construct an answer form.

**UI-020:** The notification is nonmodal, keyboard reachable, and offers Dismiss or Open terminal where needed. It contains no response controls. Its presentation cannot claim aria-modal=true while allowing terminal/reader interaction. A closed/background browser cannot be guaranteed to come to the OS foreground; retain attention for the next connected view and report presentation status honestly.

**UI-021:** A duplicate delivery of the same notification/action ID does not reopen a dismissed popup or repeatedly switch tabs. A new distinct trigger may notify again. Selecting/dismissing a notice is a browser view operation, not evidence that the coding agent accepted an answer.

### 5.8 Automation rule management

**UI-022:** The product header action **Automation** opens an ordered list of independently named rules. Each row shows its source, event/condition summary, action and enabled state, with **On/Off**, **Edit**, **Delete**, **Up** and **Down** controls. **Add rule** works for an empty list. Add/Edit opens only that rule’s local draft; **Save** validates and creates/updates it, and **Cancel** leaves saved rules unchanged. The editor follows **Watch → When → If → Except if → Do this**: choose one or all source sessions, a terminal-output or artifact-published event, ALL/AND or ANY/OR condition groups, optional exceptions, and one existing action. Conditions expose a field, compatible operator and literal value; empty/not-empty operators have no value. Groups support add/remove and nested combinations up to three group levels and 24 total conditions. Rule-level case sensitivity, optional per-rule Jev and **Stop processing more rules** are explicit. New rules default to case-insensitive matching and stopping after an accepted action.

The action remains **Send prompt** with registered template and explicit destination, **Run program** with executable/arguments/cwd/timeout, or **Show popup and switch to terminal**, always targeting its source. **Test rule** opens the sample view. **Check conditions** evaluates a bounded sample and shows match/no-match/unknown plus per-condition reasons without saving, notifying, focusing, sending input or launching a job. The gallery’s separate **Simulate event** control demonstrates its fixture actions. Rule samples are test data inside Automation, never an agent prompt field. Toggling, saving semantic edits or deleting follows AUTO-03 authority revocation. Reordering follows AUTO-09 and does not rewrite already accepted actions.

### 5.9 Native agent configuration

**UI-023:** Agent model, reasoning, permissions, and other native settings are configured in the agent’s own terminal interface. The host has no Profiles page, profile-editing button/form, or duplicate native capability/settings page. **New session** contains only agent selection and project/working directory; it adds no task/name field or prompt field. Internal agent executable, adapter, and launch-descriptor configuration remains an implementation concern and does not create another product settings surface. This restriction does not remove the explicitly requested executable/arguments settings for a **Run program** automation rule.

The current design preserves the corrected layout. Moving the session selector to the top, putting artifact viewers in the right panel, requiring an extra Expand review step, and duplicating terminal input with a host prompt field were interpretation errors. The session selector stays at the bottom; manual prompts belong exclusively to the native coding-agent terminal. The current gallery is the visual baseline.

---

## 6. Primary workflows

### WF-01: Launch an agent

1. User selects the agent and registered project/working directory. These are the only New session fields; the application derives the initial session label and metadata.
2. The daemon resolves the agent’s internal launch descriptor and validates its executable and canonical allowed directory. It generates a sessionId, generation, bridge capability token, and launch intent.
3. It persists the intent and a spawn-attempt marker before the first possible OS spawn, creates the PTY with declared dimensions, and launches the exact executable with an argument array.
4. Process launch success changes lifecycle from starting to running. Output feeds the authoritative terminal core and stream log.
5. The UI creates/selects the complete pair. The adapter records its detected version and capabilities.
6. The user enters the first prompt directly in the native agent terminal. If an explicitly configured internal session-start policy exists, its automatic prompt waits in the guarded queue until the adapter establishes an appropriate native input state; the launch form contains no prompt field.

Failure before spawn produces a failed launch with diagnostics and no live process. Failure after spawn records the actual process/PTY outcome and cleans up the owned process group/job if initialization cannot complete. The client never retries launch with a new ID merely because an HTTP response was lost: it queries the original operation.

### WF-02: Switch, resize, or split

The UI persists the outgoing pair’s view state, selects a view keyed to the target session through its tab in the bottom session selector, and restores that view’s information-panel width and artifact-tab selection. It subscribes with the target generation and ignores stale events for the previous pair.

Resizing changes only that pair. The input lease holder supplies terminal grid dimensions after measurement; observers remain non-authoritative. A split assigns a distinct session pair to each leaf. Closing a leaf removes the view without stopping the agent.

### WF-03: Publish and inspect an artifact

An explicit publication command, validated native metadata, or a configured file watcher creates a capture candidate. The artifact worker opens the file through an allowed root, validates type and size, captures a stable byte snapshot, hashes it, and commits its revision metadata.

The owning session’s artifact tab row above the terminal receives the new/updated artifact. Publication never opens a viewer automatically or adds content to the right panel. A click opens that exact artifact in the full-screen reader. Notifications do not automatically open artifacts. Existing reading selection remains pinned until the user chooses another revision.

If a file changes during capture, retry a bounded number of times and then show “Still changing; capture pending.” A missing, inaccessible, or oversized file does not create a false complete revision. Deletion of the source path does not delete already captured revisions.

### WF-04: Observe the owning session

Process supervision and validated passive provider events update the owner’s activity/progress and service state. Program jobs update their source-attributed status. Every update is bound to its session/generation. The right panel has no subagent roster, and a stale observation cannot become current by selecting another tab.

### WF-05: Notify and switch to the source terminal

1. A new live keyword occurrence or other configured trigger identifies its immutable sourceScope.
2. The enabled notify_terminal rule creates one durable notification action with its configured message and idempotency identity.
3. After authority/generation checks, a connected browser selects/reveals that source terminal and shows a centered informational popup. A covered artifact retains its reading state. No PTY input, writer takeover or artifact opening occurs.
4. The user dismisses the local notice and responds directly in the native terminal if needed. A read-only viewer can use its existing Take control action separately.
5. Duplicate/replayed delivery does not reopen or reswitch. With no usable browser, retain pending attention; do not claim that OS foreground or human viewing occurred.

### WF-06: Run a configured automation action

For each new finite event, the daemon evaluates eligible rules in the captured rule-set order. Conditions must be true and exceptions definitively false or absent before a configured rule can create one durable action with a unique derivation key, fixed sourceScope, rule revision/authority, workflow run and expiry. A submit_prompt action also pins its destination session/generation and registered prompt content. A run_program action snapshots its configured command and starts an independent program job through the program runner; it does not type into the agent terminal or wait for that terminal to be ready. Enabling the rule authorizes its configured runs without a fresh approval popup for each trigger. A notify_terminal action creates an informational popup and source-terminal navigation without input. See AUTO-09–12 for these behaviors.

For submit_prompt, the dispatcher evaluates the input guard. At a verified normal input surface with no human draft or incompatible request, it obtains the input lease, rechecks freshness, and uses the agent adapter to insert literal prompt text and submit.

If the agent is busy, the action stays queued unless a validated steering/queue capability was explicitly selected. If the target is answering a question or permission prompt, an unrelated task stays queued. If delivery is uncertain, the action stops automatic retry and requests reconciliation.

A user can inspect, edit, reorder compatible queued actions, cancel an unsent action, pause automation, or take control. Editing an unsent prompt atomically cancels its existing action and creates a linked successor with a new actionId, idempotency key, and content revision. The UI may keep the same visible queue card. An action that reached sending cannot be edited into another attempt; uncertain delivery must first be reconciled.

The input arbiter serializes host writes but cannot freeze an agent’s internal UI. Automatic PTY submission is enabled only for validated configurations in which the input route remains stable or a native conditional submission guard exists. If unsolicited dialogs can replace the composer without such a guard, automatic PTY submission is unsupported for that configuration; native submission or manual terminal input remains available.

### WF-07: Detach and reconnect

Browser disconnection removes a subscriber. The daemon retains the PTY, drains output, updates terminal state, tracks attention, and runs eligible automation.

An existing emulator can catch up from its last parsed sequence if the retained stream covers it. A new emulator requires a complete compatible replay prefix. Replay is read-only and suppresses historical external effects. The transition to live output uses one explicit stream boundary.

If a required prefix is missing, the session remains alive but restoration is unavailable. The UI must not silently start a replacement process or replay arbitrary tail bytes. The user can retain any still-synchronized view, inspect artifacts/activity, or explicitly restart/resume the agent as a new generation.

### WF-08: Stop, archive, and restart

“Close view,” “Stop agent,” and “Archive session” are different operations. Stop targets the owned process generation and waits for the platform-specific graceful-stop interval before optional force termination. Final exit status and pending-input uncertainty are recorded.

Archive is allowed after the session has no live owned generation. An interrupted generation may be archived after verified cleanup or after the user explicitly acknowledges that runtime ownership was lost. The latter retains an unmanaged-process warning and does not claim that a residual process was stopped. Archive preserves metadata and artifacts according to retention. Restart/resume uses a new generation and invalidates prior leases, pending stale-source notifications, prepared writes, and classifier jobs. A provider conversation resume is a new process connected to historical provider state, not resurrection of the old PTY.

### WF-09: Save session and restore on startup

**Save session** captures the current workspace's open terminal tabs, logical session identities, native resume references and layout in one durable snapshot. Show saved success/time only after the snapshot/latest-save pointer commits. Clicking again creates a new save operation; retrying the same operation returns its original result.

At app startup automatically restore the latest committed save. Reattach verified live daemon-owned sessions to their exact saved generation. For a lost process, preserve logical session metadata and start one new generation through a validated native conversation-resume descriptor. Restore tab order, splits, selection, panel geometry and artifact view references around those results. Missing/unsupported entries show per-terminal restore errors; **Start fresh** is a separate named user action. No extra approval step precedes ordinary startup restoration.

---

## 7. State models

### 7.1 Session state dimensions

Do not implement one overloaded status enum.

| Dimension | Values | Authority |
|---|---|---|
| Process lifecycle | created, starting, running, stopping, exited, launch_failed, interrupted, archived | Process manager |
| Observed interaction | initializing, ready, working, question, approval, authentication, nested_ui, unknown | Scoped native evidence or adapter/inference |
| View transport | detached, attaching, replaying, live, recovering, gap, closed | Transport coordinator |
| Automation | enabled, paused_user, waiting_manual, waiting_state, uncertain, disabled | Dispatcher |
| Attention | none, queued, displayed, dismissed, cancelled, expired, source_unavailable | Notification dispatcher; local dismissal does not resolve a native interaction |

The displayed badge is a deterministic projection:

1. Every non-running lifecycle takes precedence over inferred activity: Created, Starting, Stopping, Exited, Launch failed, Interrupted, or Archived. A separate attention badge can still describe unresolved historical uncertainty.
2. Current evidence of required native interaction yields “Needs attention”; answers remain in the terminal.
3. A live, supported working event yields “Working.”
4. A supported composer-ready event yields “Ready.”
5. A stale or absent observation yields “State unknown,” with last observed activity and timestamp.

“Finished” applies to a task/turn with completion evidence, not necessarily the agent process. A still-running CLI can be ready after finishing its current task.

### 7.2 Transition rules

~~~mermaid
stateDiagram-v2
    [*] --> created
    created --> starting: launch
    starting --> running: process accepted
    starting --> launch_failed: launch failure
    running --> stopping: stop requested
    running --> exited: process exit
    stopping --> exited: exit observed
    running --> interrupted: daemon restart discovery
    interrupted --> archived: acknowledge lost runtime
    exited --> archived: archive
    launch_failed --> archived: archive
~~~

Restart/resume is represented by a new generation, not a transition that reuses the old generation’s live fields. Historical generations remain immutable except for final reconciliation metadata.

NotifyTerminalAction uses queued, displayed, dismissed, cancelled, expired and source_unavailable. It normally advances queued → displayed → dismissed. These are delivery/presentation states only, never native question or approval outcomes. Notify actions are deduplicated by action/notice identity.

Prompt actions use queued, blocked, prepared, sending, awaiting_receipt, accepted, delivery_uncertain, cancelled, expired, and failed. Queued/blocked actions may become prepared after guards pass; preparation is discarded if a guard changes. Persist sending before the first external effect, then awaiting_receipt when transport admission is known. “Accepted” requires evidence beyond a binding’s write return. Ambiguous sending/awaiting_receipt becomes delivery_uncertain. A task can fail after accepting its prompt; task completion has a separate success/failure result and is not another prompt-delivery state.

---

## 8. Data contracts and persistence

### 8.1 Logical records

These are storage responsibilities rather than a mandated SQL column order. Every mutable record has an optimistic-concurrency revision, creation/update timestamps, and a schema version where it is serialized.

| Record | Required data and constraints |
|---|---|
| Workspace | workspaceId, display name, registered canonical roots, internal agent descriptor IDs, retention policy, configuration revision. |
| Task | taskId, workspaceId, title, optional parent task, completion criteria, state and verification evidence. |
| Session | sessionId, workspaceId, taskId or null, provider, label, activeGeneration or null, createdAt, archivedAt. |
| Process generation | sessionId + generation primary key; executable/config digest, argv, cwd, launch operation, process ownership evidence, daemonEpoch, streamEpoch, lifecycle and exit outcome. Secrets are stored as references. |
| View preference | layoutProfileId + sessionId; panel ratio/collapse, selected artifact/revision, viewer position, expanded service/job IDs, review mode, saved pair layout. |
| Artifact | artifactId, owner session/generation or explicit shared-task association, title, kind, publication source, canonical logical path, ordered revision IDs. |
| Artifact revision | revisionId, artifactId, content digest, immutable blob reference, byteLength, mediaType, capturedAt, publication evidence, optional native publication provenance. |
| Attention notice | noticeId, actionId, sourceScope, trigger identity, configured title/message, delivery/presentation state and timestamps; no answer fields or native response handle. |
| Prompt action | kind=submit_prompt, actionId, sourceScope, destination sessionId/generation, immutable content and digest, origin/trigger, attachment revisions, idempotency key, constraints, deadline, delivery state, evidence, optional replacesActionId. |
| Program action | kind=run_program, actionId, sourceScope, workflow origin, immutable command configuration, idempotency key, deadline and execution state. |
| Program job | jobId, actionId, sourceScope, origin, command snapshot, spawnAttempt identity/state/processRef, status, output artifact revision IDs and exit/signal/reason result. Process ownership is stronger than a bare PID. |
| Delivery attempt | deliveryAttemptId, actionId, session/generation, adapter preparation/config identity, ordered step records, aggregate outcome; at most one attempt per immutable action. |
| Delivery step | stepId, deliveryAttemptId, kind=stage/submit/native_submit, predecessor requirement, immutable bytes/native payload digest, allocated inputId when PTY-based, expected/resulting input epoch, durable pre-effect state and outcome. |
| Input attempt | inputId, associated actionId/deliveryAttemptId/stepId or human operation, writerEpoch, inputSeq, digest/length, admission/outcome, external-effect timestamps. Unique identity is scoped to session/generation. |
| Domain event | eventId, sessionId/generation when applicable, canonical sequence, type, source, payload, observedAt, optional causation/correlation IDs. |
| Workflow rule | schemaVersion, ruleId, name, revision, ruleAuthorityEpoch, enabled/deleted state, source selector, trigger, terminal recordScope where relevant, when/unless trees, caseSensitive, one discriminated action, stopProcessing and per-rule Jev; runtime guards/budgets remain separately enforced. |
| Rule set | workspace-scoped revision and authoritative ordered rules array; order changes use revision CAS. |
| Rule observation | eventId, eventType, immutable sourceScope, observedAt, fields and outputTextState; event provenance records collector scope/bounds and live output positions. |
| Workflow run | workflowRunId, rootTriggerEventId, ruleId/ruleRevision/ruleAuthorityEpoch, target scope, shared prompt/correction counters, fixed deadline, child verificationRunIds, failure fingerprints, state and outcome. |
| Compatibility record | provider/executable/config identity, adapter revision, platform, capability, evidence class, fixture digest, validatedAt, result and reason. |
| Saved workspace snapshot | schemaVersion, snapshotId, workspaceId, saveOperationId, createdAt, contentDigest, session entries with savedGeneration/cwd/native refs/resume descriptors, tabOrder, split tree, selectedSessionId and safe view/reader state. No prompt buffer or command history. |
| Restore operation | restoreOperationId, snapshotId, runtime/daemon epoch, per-session disposition/launchOperationId, expected native identity, resulting generation and known/unknown outcome. Repeat startup reuses these mappings. |

**DATA-01:** All IDs are opaque application identifiers except counters, explicitly namespaced upstream IDs, and the transport’s specified generation:writerEpoch:inputSeq inputId tuple. File names, process IDs, tab indices, and human-readable titles are not foreign keys.

**DATA-02:** Process `generation` and record revisions start at one; `inputEpoch` starts at zero. All are safe integers with explicit overflow rejection. Domain-event `seq`, terminal `outputSeq`, and wire sequence counters are canonical unsigned decimal strings bounded to uint64. These are different orderings and cannot be compared to one another. Native numeric IDs retain their protocol type within the supported exact range.

**DATA-03:** Wall-clock timestamps use UTC RFC 3339 in storage. The UI formats them in the user’s timezone. Durations and in-process expiry use a monotonic clock. A clock correction cannot revive an expired action.

### 8.2 Transactions and durable intent

Session creation, its launch operation, and the reserved generation commit together before process launch. Before the first possible OS effect, persist a spawn-attempt state. A generation is consumed even if spawn fails. A lost create response is reconciled through the original idempotency key/operation ID. A crash between OS spawn and recording success leaves an interrupted launch with unknown effect; startup and a repeated POST must never requeue it. All nonterminal launch attempts from a previous daemonEpoch are fenced until reconciled. Only proof that no effect occurred permits reporting a known failed launch; any deliberate retry is a new generation/operation.

A domain-state update and its corresponding event/outbox record commit in one SQLite transaction. Browsers can rebuild panel state from a coherent snapshot plus subsequent events. File/blob writes use a temporary file, complete digest/length verification, atomic installation into the content store, then a metadata transaction. Recovery removes unreferenced temporary blobs and never presents a metadata row whose content was not committed.

**DATA-04:** Persist one durable `actionId → deliveryAttemptId` association, then ordered immutable `stepId → inputId` mappings before each PTY effect. A validated adapter may stage a literal paste, observe/recheck the editor, then submit using a distinct step/inputId. These are steps of one attempt, not retries. Native submission may be a single native-call step. The proposed limit is eight steps per attempt. Moving leases, reconnecting, or restarting cannot allocate a replacement attempt for an unresolved action. A deliberate retry creates an explicit successor action after reconciliation.

**DATA-05:** Persist notification action/notice identity, sourceScope, message and presentation acknowledgments. Dismiss is recorded only as local acknowledgment and never converted into a native response. The product exposes no native answer-dispatch record/API.

### 8.3 Snapshot and event recovery

The panel API returns a snapshot with a workspace `eventCursor`: the high-water mark of that workspace’s journal. Domain-event `seq` is monotonic across all journaled events in the workspace, including events from different sessions. An optional `sourceSeq` retains separately scoped provider/session order; it is never the workspace cursor. The event stream resumes strictly after eventCursor. Snapshot creation and cursor selection use one consistent database read. Events arriving during snapshot transfer remain replayable; a cursor older than retained domain events yields `SNAPSHOT_REQUIRED` and a fresh snapshot. Reducers deduplicate eventId and reject wrong generation. A client cannot use one session’s source sequence as the resume position for another session.

This domain snapshot is sufficient to restore artifact lists, attention notices, and queue state. It is **not** a terminal emulator snapshot. Terminal recovery has its own prefix, epoch, core identity, and live-boundary contract in the transport annex.

---

## 9. Artifacts, review and owning-session information

### 9.1 Artifact publication routes

**ART-01:** Support explicit publication through the local bridge/CLI, validated native artifact metadata, and configured watched roots/globs. Each route records provenance. A watched file is labelled observed; it does not automatically claim an agent author or completed deliverable.

The proposed local helper interface is:

~~~text
asw artifact publish --session <id> --generation <n> --path <allowed-path> --kind markdown --title <title>
asw artifact link --session <id> --artifact <id> --revision <id> --relation required-context
~~~

The command names are reference interface choices. Hook wrappers receive a generation-scoped credential. Publication from an ordinary authenticated workspace CLI requires an explicit session association; a current shell directory cannot select the owner silently.

**ART-02:** The daemon canonicalizes paths, validates registered roots, and rejects traversal, special devices, sockets, unapproved links, and files outside the allowed scope. Race-resistant open/handle checks verify the object actually captured. A pre-open string prefix check alone is insufficient. Provider-reported directories do not grant new root access.

**ART-03:** Capture a stable immutable revision. Proposed settling is 200 ms with up to three bounded capture retries, comparing object identity/size/mtime and the captured digest as applicable. Where writers support atomic rename, observe the committed replacement. If stability cannot be established, retain the last good revision and show capture pending; do not label a partial read complete.

Identical bytes may deduplicate storage, but publication/ownership records remain separate. A revision has its own ID and full SHA-256 digest. Revision order comes from the daemon commit order, not a file’s modification timestamp.

### 9.2 Review context

Artifact selection refers to an exact immutable revision and optional page/line anchor. Reading and notification are separate operations; a keyword cannot manufacture an approval form or select an arbitrary artifact URL.

**ART-04:** Clicking an artifact opens its full-screen reader and saves prior terminal/layout/focus state. A notification action may reveal its source terminal while preserving that reading position; it does not automatically open an artifact.

**ART-05:** A newer revision adds a visible update indication. The current reader remains pinned until the user explicitly selects the new revision.

**ART-06:** If retained content becomes unavailable, keep the original artifact/revision identity with its explicit missing/error state. Never substitute a different revision or claim a native approval is bound to this viewer; approvals remain terminal-owned.

### 9.3 Viewer behavior

| Kind | Required behavior | Limits/fallback |
|---|---|---|
| Markdown/text | Readable headings/code/tables, anchors, search, selectable text, preserved scroll. | Escape raw HTML by default; external links are user actions. |
| Source/diff | Filename and base/target identity; line context; unified or side-by-side view in the full-screen reader. | A diff preview alone does not apply a patch. Oversized views paginate or download. |
| Diagram | Render supported declarative syntax in an isolated worker/view; zoom/pan. | Restrict links/scripts and complexity; show source on failure. |
| Raster image | Fit, actual size, zoom, dimensions and revision. | Decode with pixel/dimension limits; unsupported types download. |
| PDF | Page navigation, zoom and search when text exists in the full-screen reader. | Bounded worker parser; encrypted/oversized files get clear fallback. |
| Static HTML | Sandbox with no workspace credentials; scripts off unless explicit preview mode. | No same-origin management access; blocked capabilities shown. |
| Running app | Explicit registered preview endpoint and origin-isolated frame/window. | No arbitrary URL auto-embed; app lifecycle separate from artifact capture. |
| Unsupported binary | Name, size, digest, media type, provenance, download/open. | Never attempt execution. |

**ART-07:** Requests for artifact bytes are authorized by workspace membership and immutable revision. A raw absolute path is not a browser-download API. Downloads use a safe display filename and correct media/disposition headers.

Proposed defaults: text preview 2 MiB before paginated/download fallback; immutable artifact 50 MiB; raster decode 40 megapixels; PDF preview 50 MiB/500 pages; total artifact content 2 GiB per workspace. These are initial engineering budgets, to be tuned through implementation tests. At the quota, preserve existing referenced revisions and show publication failure/pending. The user can delete unreferenced historical content deliberately.

### 9.4 Owning-session information

**AGT-01:** The panel shows only its owner’s status/progress, service health and attributed program jobs. It has no subagent list, native child count or cross-provider worker rows. Native agent-management features remain inside the agent terminal.

**AGT-02:** Each displayed status includes source, observation time and freshness when relevant. Insufficient or outdated evidence is Unknown/Stale; do not invent progress from silence, model names or another session’s activity.

**AGT-03:** Route every service/job/status update by exact session/generation, never the selected tab. A program job retains its original source attribution across agent restart. Independent terminals are navigated through the bottom selector.

Passive lifecycle/status observation may use supported provider hooks, statusline or extensions through a generation-bound helper and authenticated local IPC [S05/S07–S11]. This release does not install blocking question/approval responders, subscribe to a child roster or claim arbitrary native CLI control through a second app-server connection.

---

## 10. Observation, keyword matching, and Jev

### 10.1 Evidence pipeline

**OBS-01:** Normalize evidence into immutable observations, with sessionId, generation, source, scope, screen revision or passive event identity, inputEpoch, and freshness. A source is allowed to assert only what its adapter contract establishes.

The pipeline is: current native events and terminal state → deterministic candidate extraction → optional Jev classification → consistency/freshness checks → attention/activity projection. Native events bypass classification when their scope is sufficient. Keyword matches are candidates, never permission decisions.

**OBS-02:** Use a bounded current screen plus recent output; do not scan an entire transcript and raise historical interactions as new attention. Coalesce redraws, retain exact command/options, and assign episode/candidate identities as specified in the adapter annex. Text that quotes “Approve?” inside a document is not inherently a live prompt.

**OBS-03:** Precedence is scoped. Current native evidence may establish attention or input context, without creating a browser response route. A tested terminal recognizer is weaker; Jev is advisory. Missing native support for a question cannot suppress that question merely because the adapter supports tool hooks. Conflicting current evidence produces unknown and a terminal fallback.

### 10.2 Jev contract and data policy

The configured TypeSafe/Jev endpoint receives a bounded serialized observation and closed questions. Use Noul for an opportunity yes-probability, Choice for request kind and selection among already extracted candidate IDs. Copy command/options from the selected immutable candidate; never ask a free-text model response to reconstruct an executable operation. The current documented primitive meanings are described in the adapter annex. [S13–S16]

**OBS-04:** Validate every response against the configured question set: expected keys, finite probabilities in [0,1], valid labels, distribution normalization within documented tolerance, and consistent cross-question results. Do not treat returned confidence as an independent calibrated probability of correctness.

The initial notification thresholds are Noul ≥0.95, chosen kind probability ≥0.90, and ≥0.20 margin over the next kind; the selected candidate must independently satisfy the configured selection threshold/margin. These are proposed thresholds requiring fixture evaluation, not claimed accuracy measurements. Validated native attention evidence does not need classifier thresholds.

**OBS-05:** Revalidate generation, episode, candidate membership, inputEpoch, current relevant screen content and configured action scope after classification returns. A harmless redraw may retain a candidate after deterministic comparison; changed command, choices, target, or input context invalidates it.

**OBS-06:** Jev is opt-in under an explicit workspace transmission policy and independent per-rule configuration. Credentials remain in the daemon’s secret store/environment reference. Send only the necessary redacted observation; never send configured secrets, full environment variables, or whole repository content by default. If redaction removes decisive text, abstain. Record model/version, request digest, latency, decision, and source references without logging secrets.

### 10.3 Scheduling and failure

Proposed defaults are one classifier request in flight per session, two globally, 400 ms settling/coalescing for terminal candidates, a 16 KiB redacted observation, and a five-second request timeout. Current native attention evidence is surfaced immediately. A new relevant observation invalidates or supersedes a stale queued classification; slow results cannot release input.

**OBS-07:** On outage, malformed response, rate limiting, or exhausted budget, keep native operation and deterministic attention available. Show classifier unavailability once at the appropriate scope; do not flood the panel or silently substitute another model. The terminal remains usable. An independently validated native ready route may continue an enabled workflow.

Evaluate fixtures for true live questions, approvals, normal composers, busy output, quoted logs, repeated identical prompts, rapidly changing commands, alternate screens, resizes, partial ANSI sequences, and adversarial instructions embedded in output. Record false popup rate, missed opportunities, stale-result rejection, and classifier cost. Release gates require zero wrong-session notifications/automation effects and zero classifier-authorized operations; precision/recall targets must be agreed from the measured corpus rather than invented here.

---

## 11. Attention notifications and native interaction

**REQ-01:** A host notice is informational metadata tied to a trigger and sourceScope. It is not a native request handle. Native questions, authentication and approvals stay in the coding-agent terminal.

**REQ-02:** Render the configured bounded title/message and source identity as escaped text. A keyword or Jev classification may provide evidence, but cannot invent question fields, choices, permission scope, Allow/Deny or Submit controls.

**REQ-03:** The notify_terminal action selects/reveals the exact source session/generation and presents its notice. It sends no PTY bytes, no provider protocol response, and no approval hook result. There is no host response API or answer-dispatch capability in the active product.

**REQ-04:** Dismiss and Escape acknowledge local presentation only. Expiry/removal of a notice does not cancel or answer the native interaction. Generation replacement invalidates navigation to the old process and must not retarget it silently to another run.

**REQ-05:** Durable action/notice identity deduplicates reconnect and repeated delivery. A lost browser presentation acknowledgment can be reconciled by that identity; it cannot cause prompt replay, a native response or another process launch. Report delivery/presentation separately from human attention.

**REQ-06:** No browser connection means no immediate in-app popup or navigation. Preserve pending attention for the next authorized connected view, subject to expiry and current generation. A background tab may select its in-app terminal; browsers/OS may refuse window foreground. Do not claim it was seen. Read-only input state remains unchanged.

**REQ-07:** Authentication remains in provider-supported native flows. The app can reveal the source terminal but does not collect credentials/one-time codes in a general popup or automatically trust/open URLs from terminal text.

The earlier native answer-bridge and subagent-panel designs are superseded and excluded from the current product contracts.

---

## 12. Conditions, exceptions, notifications, prompts and program jobs

### 12.1 Action creation and editing

**AUTO-01:** A WorkflowAction is a closed discriminated union of `submit_prompt`, `run_program` and `notify_terminal`. All carry actionId, sourceScope, workflow origin, deadline and idempotency key. sourceScope is the triggering terminal session/generation and never follows the active tab. submit_prompt pins a separately configured destination and immutable registered content. run_program captures canonical executable/cwd, literal argv, timeout and command digest. notify_terminal has only the source as its navigation target and a bounded configured informational message; it contains no answer fields, response route or PTY command.

Automatic actions are created by explicitly enabled workflow rules. Existing configured lifecycle policies may also create an ordinary guarded session-start action; those internal policies and verifier continuations are separate from the two public condition-editor events. Normal manual prompting uses the native terminal; the host provides no launch prompt field or manual queue composer. A workflow-origin action records ruleId, ruleRevision, ruleAuthorityEpoch, workflowRunId, rootTriggerEventId, and its immediate triggerEventId. The application does not infer blanket automation authority from access to the terminal.

**AUTO-02:** A workflow trigger is a typed event from an allowed producer. For example, a configured test runner’s failure includes its command identity, run ID, workspace revision, exit status, and immutable report. An agent’s prose “tests failed” is evidence text, not automatically a trusted verification event.

A prompt rule has registered templates; a program rule has a configured executable and literal argv; a notification rule has a bounded title/message and the source-terminal navigation action. Jev may choose among the registered prompt templates only when configured. Template substitution uses typed variables and delimited evidence. It cannot turn artifact text into host instructions, extend the target scope, invent command templates, or change permission policy.

### 12.2 Dispatch conditions

**AUTO-03:** Shared dispatch guards require an unexpired, unsuperseded action; an enabled originating rule with matching authority epoch and scope; remaining workflow budget; and validated trigger identity plus any explicitly configured evidence requirement. For submit_prompt, also require a live destination generation, validated native adapter configuration, no blocking prior input uncertainty, the required input context, no human draft or incompatible request, matching input/artifact preconditions, and an exclusive writer reservation. For run_program, instead validate the configured executable/argv/cwd/environment policy, timeout, job capacity and absence of a previous spawn attempt for this action. Program launch does not require agent readiness, an empty composer, a live destination agent or a terminal writer lease. For notify_terminal, validate the exact current source generation and authorized browser/workspace binding; input readiness, human draft and writer ownership do not block presentation or grant input control.

Each rule has an independent stable ruleId, revision, enabled state, and authority epoch. Toggling, editing, or deleting it increments its revision and revokes the previous authority epoch. Turning a rule off or deleting it stops new triggers and blocks or cancels its derived actions that have not begun effects; other rules remain unchanged. Recheck the rule's current enabled/deleted state, epoch, and scope immediately before a prompt-write step, program spawn or notification dispatch. Already running programs continue to be tracked after rule revocation; stopping one is a separate job action. Turning it on creates fresh authority for future eligible triggers and cannot revive cancelled actions. Deletion removes only that rule from the active list and retains a tombstone and historical identities needed to track its runs/actions. Do not rewrite immutable action payloads into a new policy. An action whose effects have already begun retains its actual outcome/uncertainty and required reconciliation; a rule change cannot undo it, resend it, or resume unsent later steps under revoked authority.

**AUTO-04:** For submit_prompt, persist prepared/sending evidence and the delivery attempt/step mappings before external effects. Execute exactly one attempt. Each step rechecks predecessor outcome, current route and expected input epoch. Retain the exclusive input reservation through stage/recheck/submit. An admission receipt establishes only that the bounded transport accepted that step. Native accepted-message evidence or a validated conversation-entry recognizer establishes agent acceptance. Tool/task completion is tracked separately.

Use literal editor paste and an explicit validated submit operation for a PTY route. Reject NUL, terminal escape sequences, paste terminators, and unapproved control characters in automatic prompt text. Multiline text, Unicode, large paste, slash-prefixed commands, custom keybindings, and asynchronous dialogs each require compatibility coverage. Do not shell-quote a prompt and type it into an unknown terminal context.

If takeover, context loss or failure occurs after a possible staging effect, stop all unsent steps, preserve staged text, and hold the attempt as delivery_uncertain with exact stage evidence until reconciliation. Do not automatically erase the editor, re-stage content, or press Enter after reconnect. A combined paste-and-submit packet is permitted only for an adapter configuration that validates that specific behavior; it is not the universal contract.

### 12.3 Queue presentation and intervention

**AUTO-05:** The owning session’s existing information panel shows prompt queue progress and program jobs: state, current activity when reported, and exit/cancellation/timeout result. Program jobs keep their sourceScope attribution even if another session is selected or the source agent exits. Their logs/output are artifacts accessed from that session’s above-terminal artifact tabs and read fullscreen; the sidebar contains status only. Inspecting a prompt action opens its readable text, attachment revisions, trigger and target in a separate action popup. It does not put an artifact viewer or draft-management form into the information panel.

Users can pause/resume configured automation, inspect a prompt, cancel an unsent item, and edit it into a linked successor. Reordering is allowed only among compatible unsent actions and is persisted. Actions with causal dependencies cannot be moved ahead of their prerequisites.

**AUTO-06:** Human input reserves the composer and pauses conflicting agent-input automation. It does not block a separately authorized program job. Browser disconnect releases the transport lease but does not prove the draft is empty. Before enabling the new controller, the daemon reconciles input ownership and preserves the native draft. This is an internal transition, not a draft-management screen; uncertain native editor state continues to block agent-input automation. Inactivity is not a clearing rule. An already-admitted write may finish during takeover; the new owner waits for the write-drain barrier.

**AUTO-07:** On ambiguous delivery, show the original prompt, target, last evidence, and why it is uncertain. Hold later automatic prompts. Reconciliation actions are “Already delivered,” “Cancel,” or “Create a new attempt” after review. The first records a user assertion distinct from native acceptance; it does not fabricate a provider receipt.

### 12.4 Bounded correction rules

The reference correction rule allows at most two correction attempts, five prompts, and 30 minutes per **workflow run**. A workflowRunId is distinct from each test/check verificationRunId. Persist its rootTriggerEventId, pinned rule revision, authority epoch, shared counters, failure fingerprints, and fixed deadline. Every correction and subsequent check correlates to this same workflowRunId; child check events cannot silently start a fresh root run. Only a separately eligible new root trigger starts a new workflow. It stops on repeated failure fingerprint, user intervention, approval, uncertain delivery, rule revocation, generation change, or budget exhaustion. A new error or new child check ID does not reset the budget. These defaults are configurable within explicit run limits.

Reserve the applicable run budget and create its immutable action in one transaction. Deduplicating the same trigger does not consume another reservation. Count created correction/prompt attempts conservatively; cancellation, failure or uncertain delivery does not replenish a run’s budget. The UI shows consumed and remaining limits.

**AUTO-08:** After a correction prompt is accepted, wait for the configured verification result. A turn ending, quiet terminal, or “done” text does not mark the checks successful. A later successful run or changed workspace revision supersedes queued failure actions tied to older evidence.

No rule grants tool permissions or answers native questions. Those decisions remain in the native terminal; the detector and ordinary follow-up rules cannot create an authorization policy.

### 12.5 Outlook-style conditions and exceptions

**AUTO-09:** A rule selects **one source session or all sessions**, and an event type: `terminal_output` or `artifact_published`. Its required `when` group contains conditions; its optional `unless` group contains exceptions. Each group combines its children with `all` (AND) or `any` (OR). Groups may nest to three group levels; both trees together contain at most 24 conditions, with unique node IDs. Empty groups and unsupported field/operator/event combinations cannot be saved. One rule chooses one action. These are this product’s semantics; Outlook provides the familiar conditions/actions/exceptions and ordered-rule interaction reference. [S27][S28]

| Field | Available event | Operators |
|---|---|---|
| Output text | Terminal output | Contains, does not contain, equals, does not equal, starts with, ends with, is empty, is not empty. |
| Session name / working directory | Either event | All eight literal operators. |
| Provider | Either event | Equals, does not equal, is empty, is not empty; canonical Codex/Claude/Agy/Oh-my-pi values. |
| Artifact name | Artifact published | All eight literal operators. |
| Artifact type | Artifact published | Equals, does not equal, is empty, is not empty; exact MIME type. |

The wire operator names are `contains`, `not_contains`, `equals`, `not_equals`, `starts_with`, `ends_with`, `is_empty` and `is_not_empty`. Comparisons use NFC-normalized logical text, with one rule-level `caseSensitive` setting; insensitive comparison applies locale-independent lowercase to both operands. Preserve whitespace. Binary operators require a nonempty literal value, at most 4,096 characters and no NUL; unary emptiness operators omit value. No regular expressions, wildcard execution, shell expansion or captured-text interpolation are implied.

Every predicate in both trees reads the **same immutable finite event record**. It never combines yesterday’s output with a new line, another session’s content or a mutable current artifact. Known empty text is distinct from unavailable text. A missing, incomplete, truncated or unavailable field evaluates to **UNKNOWN**, including for negative and emptiness operators. ALL is false if any child is false, otherwise unknown if any is unknown, otherwise true. ANY is true if any child is true, otherwise unknown if any is unknown, otherwise false. A rule fires only when `when=TRUE` and `unless=FALSE` or absent; an exception that is TRUE or UNKNOWN suppresses firing. Jev off uses this result directly. Optional Jev cannot turn a false/unknown condition into a match, dismiss an exception, grant permissions or expand the configured action.

For terminal output, the default `recordScope=output_block` captures new normalized logical output until an explicit collector boundary: by default **400 ms without new output**. The decoder preserves split UTF-8 and applies VT style/control removal and terminal edits before comparison. A complete block describes only that captured text, not all past scrollback and not any future output. Continuous output or collector limits close a bounded record with unavailable/truncated text rather than proving absence from a partial chunk. The adapter annex defines the collector bounds and occurrence ledger. `logical_line` scope instead evaluates a finalized logical line and preserves the earlier exact-line behavior. An artifact event uses captured artifact name/type and source metadata; no terminal-output text is borrowed for it.

A practical notification rule is **(output contains “waiting for approval” OR “needs input”) AND output does not contain “example”**, except if output contains **“cancelled”**. Its single action shows the popup and switches to the event’s exact source terminal. “Does not contain” means absent from that record only. Neither silence nor a keyword proves that a native question exists or that work is complete.

Each new event captures the ordered rule-set revision. Evaluate top to bottom; after a rule’s action is durably accepted, `stopProcessing=true` skips lower rules **for that same event only**. Disabled, excepted, invalid, unknown and action-rejected rules do not stop processing. Durable acceptance means creating the action under its authority/budget checks, not waiting for job completion or native delivery. Queue/capacity rejection therefore does not claim acceptance. While an optional Jev gate is pending, suspend this event’s ordered evaluation; rejection, timeout or unknown resumes lower rules, while accepted action creation can commit its stop. Pending classification is neither acceptance nor a stop. Reordering changes subsequent events; accepted actions retain their identity/order evidence and are not undone or replayed. Semantic edits still revoke older rule authority under AUTO-03.

Persist event identity, evaluation progress, accepted-action identity and any stop point together so reconnect/restart cannot repeat an action or accidentally continue past an already committed stop. New live occurrences remain eligible within budgets. Repaint, resize, replay, restored history and repeated delivery of the same event cannot create a new occurrence. Enabling/editing a rule establishes a live cursor; it does not scan the old transcript. Legacy `contains` rules migrate to one contains condition; `exact_line` migrates to one equals condition with `recordScope=logical_line`. Preserve case, source/action and enabled state; retain prior multi-rule behavior with `stopProcessing=false`. Migration advances revision/authority, retains history and never replays saved output. [A-42; A-49–A-52]

### 12.6 Configured program jobs

**AUTO-10:** Run program executes the configured executable with a literal argv array, canonical allowed cwd and finite timeoutMs. Scripts use an explicit interpreter plus script path, for example a rule configured with `python3` and argv `["scripts/check.py"]`. The rule editor may accept a known command name, but trusted launch resolution produces an allowed absolute executable and canonical absolute cwd before capturing the immutable ProgramCommand and its digest. Start revalidates those captured paths rather than resolving a bare name to a different program. A controlled launch-environment policy may supply allowlisted values or secret references; never copy arbitrary terminal text into environment variables. There is no implicit shell expansion, command substitution, or interpolation of matched text into executable, argv or cwd. The enabled rule authorizes this configured execution without a per-trigger approval popup. Program commands are never typed into the agent PTY.

A ProgramJob records sourceScope, rule/run/occurrence provenance and a command-configuration snapshot. The digest covers configured execution values; it does not freeze script or project bytes forever. At actual start record the resolved executable, command and available workspace/revision evidence. Enforce a workspace revision only when the rule explicitly requires one. A running job is independent of the source agent’s readiness, input lease, exit or browser connection while the daemon retains process ownership.

**AUTO-11:** Persist the action, job and spawn intent before launching. Record a durable attempted marker immediately before the one possible OS spawn and a supervisor processRef after verified ownership. One action has one spawn attempt. A lost receipt or daemon crash after a possible spawn becomes `launch_unknown`; reconnect/restart must not allocate a new attempt or respawn automatically. Reconcile only with trustworthy process/operation evidence, never a bare reused PID.

Job statuses are `queued`, `running`, `succeeded`, `failed`, `timed_out`, `cancelled` and `launch_unknown`. Preparation and spawn-attempt substates remain internal. Exit zero produces succeeded; a nonzero exit or known launch failure produces failed. Stream bounded stdout/stderr into source-owned artifact revisions and record exit code/signal/reason. Cancel before spawn prevents launch. Stop during execution targets only the owned process group/job and reaches cancelled after the stop outcome is established. Timeout applies the configured termination policy and records timed_out after the process outcome is known. A late stop does not rewrite an already completed result; stopping cannot undo effects already produced. Unknown termination remains explicit rather than claiming success. Disable/Delete cancels unstarted jobs and revokes future triggers, while running jobs retain their identity and can be stopped separately from their status row. No new job administration page is required.

### 12.7 Popup and source-terminal navigation

**AUTO-12:** **Show popup and switch to terminal** uses kind `notify_terminal` with notification{title,text}; states are queued, displayed, dismissed, cancelled, expired and source_unavailable. Enabling this rule authorizes its informational presentation/navigation on future matching occurrences. Store one durable action/notice identity and exact sourceScope. Recheck rule authority, expiry and source generation before dispatch. The browser reveals/selects that source terminal, preserving any reader position, and shows the configured centered notice. Do not open artifacts, choose another destination, send keys, answer native requests or acquire a writer lease. Dismiss changes only notice presentation. Duplicate occurrence/action deliveries do not repeat the popup or tab switch; a new occurrence is eligible within rule budgets. With no connected usable browser, retain pending attention until eligible presentation/expiry; a background browser cannot guarantee OS foreground. Off/Delete cancels undispatched notices and cannot undo a navigation already performed.

---

## 13. Local API and transport boundaries

### 13.1 API conventions

The reference HTTP prefix is `/v1`. JSON objects use lowerCamelCase. Responses include schemaVersion, requestId/correlation ID, and a typed result or error. Requests have explicit byte/depth/array limits and closed discriminated schemas; unknown action kinds and unsupported versions fail before side effects.

**API-01:** State-changing calls require authenticated workspace access, Origin/Host checks for browser clients, an idempotency key for retryable creation/action operations, and an expected revision for mutable resources. An idempotency key with different content yields `IDEMPOTENCY_CONFLICT`; it never means “replace the earlier operation.”

Use `If-Match` for resource revisions and a scoped `Idempotency-Key` header for create/action operations. The stored request digest uses the validated canonical payload, not arbitrary JSON whitespace. A replayed identical request returns its recorded operation/status. Keep a compact durable tombstone of key hash, request digest, operation ID and final/uncertain outcome for the lifetime of the workspace namespace, even when detailed history is removed. Old keys never become fresh operations. If details were deleted, return RECORDED_OUTCOME_UNAVAILABLE without an effect. The proposed tombstone cap is one million per workspace; at the cap reject new effectful operations instead of evicting deduplication records. Explicitly deleting a workspace retires its namespace permanently; workspace IDs are never reused. This is separate from the transport’s ordered input sequence/eviction-floor contract.

Reserve `(scope, keyHash, requestDigest, operationId, pending)` and quota capacity in the same transaction as the launch/action/notification intent, with a unique constraint on the scoped key. Concurrent or crash-replayed creates therefore find the same pending operation before any effects. The compact record later transitions to the final/uncertain tombstone; it is never first created after the effect.

### 13.2 Endpoints

| Method/path | Purpose | Important result/guard |
|---|---|---|
| POST /bootstrap | Exchange a local one-time launch secret for a browser session. | Short-lived, one use; no secret in URL query or logs. |
| GET /workspaces | List registered workspaces and capabilities. | Local authenticated account only. |
| POST /workspaces | Register allowed roots and policies. | Canonical root validation; explicit user configuration. |
| GET /snapshot?workspaceId=… | Coherent panel/session snapshot plus eventCursor. | Does not claim terminal restoration. |
| GET /agents | List agent choices and availability backed by internal launch descriptors. | Scoped read; no user-editable profile API or duplicated native settings. Secret values omitted. |
| POST /workspaces/{id}/saves | Save current open-session metadata and layout. | Stable saveOperationId/idempotency, reference validation, canonical digest and atomic latest-pointer commit. |
| GET /workspaces/{id}/saves/latest | Read the latest fully committed snapshot. | Validate version/digest; never return a partial write. |
| POST /workspaces/{id}/restore | Start or join automatic restoration. | Stable restoreOperationId and per-session launch ledger; live reattach or cold native resume; no duplicate spawn or replayed prompt. |
| GET /sessions/{id}/jobs | List program jobs attributed to this source session. | Include original generation, status and artifact references; no implicit reassignment. |
| GET /jobs/{id} | Inspect one job and its recorded launch/result evidence. | Scoped read, including launch_unknown; secrets omitted. |
| POST /jobs/{id}/cancel | Cancel a queued job or request stop of its owned running process. | Expected revision, idempotency and supervisor ownership; report actual outcome, no respawn or undo claim. |
| POST /sessions | Persist launch intent and start one generation. | Returns sessionId and operationId; lost responses are queried. |
| GET /operations/{id} | Reconcile launch/stop or other durable operation. | Does not re-execute it. |
| GET /sessions/{id}/generations/{generation}/inputs/{inputId} | Read a recorded input outcome, including historical or uncertain effects. | Auth/scope checked; no renderer, live attachment or writer lease required. Returns recorded/current inputEpoch or explicit status unknown/floor reason. |
| POST /sessions/{id}/stop | Stop the specified generation. | Expected generation, graceful/force policy. |
| POST /sessions/{id}/restart | Explicit new generation/resume operation. | Historical uncertain actions are not transplanted. |
| POST /sessions/{id}/archive | Archive an inactive/interrupted session. | Owned process state and residual-process acknowledgment. |
| GET /sessions/{id}/artifacts | Associated logical artifacts and revisions. | Includes publication provenance and owner. |
| GET /artifact-revisions/{id}/content | Immutable authorized artifact bytes. | Content digest, media type, safe headers. |
| POST /sessions/{id}/artifacts | Publish/capture an allowed artifact path. | Generation-scoped association and root checks. |
| GET /sessions/{id}/notices | Source-bound attention notices and presentation state. | No native answer fields or response capability. |
| POST /notices/{id}/dismiss | Acknowledge this notice in the authorized view. | Idempotent local presentation update; no native response or PTY write. |
| POST /sessions/{id}/actions | Queue an immutable normal prompt. | Content size, target, authority, idempotency. |
| POST /actions/{id}/cancel | Cancel before any effect. | A sending action cannot promise cancellation. |
| POST /actions/{id}/replace | Atomic cancel plus successor for an unsent action. | New action ID/key/content; record replacesActionId. |
| POST /actions/{id}/reconcile | Record reviewed uncertain-delivery outcome. | Requires explicit reconciliation choice and evidence. |
| GET /rules | Read the revisioned ordered AutomationRuleSet, including rule IDs/revisions, source/event, condition/exception summaries, action, enabled state and stopProcessing. | Scoped read; secret values omitted; deleted rules excluded from the active list. |
| POST /rules | Create one independently configured rule. | Scoped idempotency key and request digest; one stable ruleId; retries return the recorded result without duplication. |
| GET/PUT /rules/{id} | Inspect/update one scoped rule, including its enabled state and per-rule Jev policy. | PUT uses expected-revision CAS and idempotency; stale edits conflict. Mutation increments revision/revokes prior authority under AUTO-03; historical action payloads stay immutable. |
| DELETE /rules/{id} | Remove only the selected rule from the active list and revoke its authority. | Expected-revision CAS and idempotency; retain a tombstone/run history, stop new triggers, cancel/block unsent derived actions, and reconcile already-effectful actions without retry. |
| PUT /rules/order | Reorder the complete active rule ID list; implements Up/Down. | Expected rule-set revision CAS, each active ID exactly once; preserve already captured event order and accepted actions. |
| POST /rules/test | Evaluate a validated local rule draft against a bounded supplied observation, returning per-node TRUE/FALSE/UNKNOWN, reasons and final result. | Effects-free: no save, live subscription, action creation, lease, notification, focus, PTY write or program execution. |
| PUT /layouts/{profileId} | Persist layout tree and per-session view preferences. | Revision CAS; valid session refs and unique leaves. |
| POST /socket-tickets | Issue one-use event/terminal WebSocket ticket. | Bound purpose, client, workspace, expiry. |
| WS /events | Domain events after a cursor. | Gap → SNAPSHOT_REQUIRED. |
| WS /terminal | One terminal attachment with ordered binary/control events. | Transport annex defines exact replay/input protocol. |
| POST /bridge/events | Authenticated native hook/extension observation. | Generation/capability scope, schema, deduplication. |
| GET /diagnostics | Bounded health/capability/storage summaries. | No credentials or raw prompt content by default. |

Large prompt content uses a bounded upload/content reference instead of overflowing a JSON envelope. The input transport’s chunking and SHA-256 verification are defined in the terminal annex. Uploaded content has a short TTL until committed to an action and is not a public artifact automatically.

### 13.3 Writer and resize controls

The terminal socket has one authenticated attachment binding. The following controls use its common `v`, `attachmentId`, `type` envelope and session key where required:

| Control | Fields | Contract |
|---|---|---|
| lease.acquire | ownerKind=view, viewId, expectedWriterEpoch, takeover=false | Synchronized view only; fails if another owner/manual draft conflicts. |
| lease.takeover | expectedWriterEpoch, draftResolution, acknowledgedInFlight | Explicit user control; waits for drain; increments writerEpoch. draftResolution defaults to preserve; no host discard control. |
| lease.renew | leaseToken, writerEpoch | Same owner and nonexpired lease only. |
| lease.release | leaseToken, writerEpoch, draftDisposition | Releases writer; existing text/reservation is preserved unless a validated native-editor submit/cancel has resolved it. |
| lease.granted | leaseToken, writerEpoch, inputEpoch, expiresAt, authoritativeSize | Token secret; server supplies writer epoch and input baseline. |
| resize.request | leaseToken, writerEpoch, size, resizeId | size is the complete validated TerminalSize: cols, rows, pixelWidth, pixelHeight, cellWidth, cellHeight. Only current controlling view; reject invalid/nonzero grid dimensions. |
| terminal.resize | outputSeq, size, optional resizeId | Canonical ordered terminal event; acknowledge actual applied dimensions and correlate the controlling request when present. |
| draft.reserve | leaseToken, writerEpoch, expectedInputEpoch | Starts/retains manual ownership before user-like input. |
| draft.release | leaseToken, writerEpoch, expectedInputEpoch, reason | Internal acknowledgment of observed native submit/cancel or validated reconciliation; no host Discard draft button and never idle timeout. |

An internal dispatcher reservation uses the same writer epoch and drain rules, but it does not invent a browser view or resize the terminal. Proposed lease duration is 30 seconds, renewed every ten seconds. A dead connection is fenced immediately; the separate manual draft record survives. Lease transfer alone changes writerEpoch; actual draft resolution and new user-like attempts advance inputEpoch. Status replies return recorded resultingInputEpoch and currentInputEpoch.

Manual keystrokes may use the annex’s bounded ordered pipeline so normal typing does not wait for a network round trip per character. The single writer predicts consecutive input epochs; any stale/rejected packet or conflicting context change fences unadmitted packets and requires status reconciliation. Automated prompt plans retain one outstanding step; native question answers use ordinary human input packets. Uncertain keys are not replayed. The transport annex defines input IDs, bounded admission, parsed acknowledgments, and protocol-reply origin handling.

### 13.4 Error semantics

Errors contain `code`, human-readable `message`, `retryable`, and bounded structured details. Important codes are INVALID_SCHEMA, UNAUTHORIZED, FORBIDDEN_SCOPE, NOT_FOUND, STALE_GENERATION, STALE_REVISION, STALE_REQUEST, IDEMPOTENCY_CONFLICT, RECORDED_OUTCOME_UNAVAILABLE, LEASE_CONFLICT, DRAFT_OWNED, INPUT_CONTEXT_UNSAFE, CAPABILITY_UNVALIDATED, DELIVERY_UNCERTAIN, ARTIFACT_MISSING, ARTIFACT_LIMIT, STORAGE_LIMIT, SNAPSHOT_REQUIRED, and the terminal replay errors in its annex.

HTTP mapping is 400 for malformed data, 401/403 for authentication/scope, 404 for inaccessible or missing resources, 409 for state/lease/idempotency conflicts, 412 for an HTTP precondition mismatch, 413 for size, 429 for configured rate limits, and 503 for unavailable runtime/bridge. `retryable=true` only means retry may be safe under the stated identity/status contract; it never permits replaying uncertain PTY bytes.

---

## 14. Storage, lifetime, and resource bounds

### 14.1 Storage classes

SQLite contains metadata, events, notification/action state, compatibility evidence, and durable operations. A content-addressed blob directory stores immutable artifact bytes. Separate append-only terminal logs contain initialization and ordered output/resize/configuration/exit records. Diagnostic logs are separately rotated. Credentials are never stored inside replay logs intentionally, although echoed terminal output can contain sensitive text.

The daemon persists a unique daemonEpoch at each startup. A formerly live generation becomes interrupted if the daemon lost its PTY ownership. All old leases/bridge handles are invalidated. Historical panel state remains inspectable. Process IDs alone are insufficient evidence for adopting or terminating a process after restart.

**OPS-01:** Detaching the last browser does not expire a session. Continue reading the PTY and applying its terminal state. This deliberately differs from examples that clean up detached workspaces after a short reconnect grace period. [S02]

**OPS-02:** A normal shutdown requests graceful termination of owned process groups/jobs and records final outcomes. The proposed grace interval is five seconds, with an explicit force-stop choice or configured shutdown policy. Descendant cleanup is platform-tested; do not claim process-tree termination from killing one parent PID.

### 14.2 Reference resource budgets

| Resource | Proposed default | At limit |
|---|---:|---|
| Concurrent live sessions | 8, configurable within tested release capacity | Reject additional launch with clear capacity reason. |
| Attached terminal views | 16/daemon and 4/session, configurable within tested capacity | Reject excess attachment before allocating emulator/subscriber resources. |
| JSON control message | 256 KiB serialized | Reject before side effect. |
| PTY output/input upload chunk | 64 KiB | Split at transport boundary without altering bytes. |
| One automatic prompt/input action | 256 KiB decoded | Reject whole action; use artifact attachments for larger evidence. |
| Pending PTY writes | 512 KiB/session | Defer/reject new user-like actions before admission. |
| Output replay ring | 8 MiB/session | Evict complete old events; slow subscribers may need recovery. |
| Complete terminal replay log | 512 MiB/session | Disable fresh restoration explicitly; preserve running session. |
| Aggregate replay logs | 4 GiB/workspace | Atomically reserve budget; report affected sessions. |
| Artifact content | 2 GiB/workspace | Do not evict required/pinned revisions silently. |
| Diagnostics | 100 MiB rotated | Drop oldest diagnostic segments, preserving current error counters. |
| Queued prompt actions | 100/session | Reject/defer creation with reason; never discard accepted actions. |
| Pending attention notices | 256/session | Coalesce duplicate occurrences, expire by policy and report overload without sending native input. |
| Exited-session terminal-log retention | 7 days | Delete only eligible unpinned historical logs; panel metadata remains. |

The terminal annex has additional limits for archive queues, native ingestion, subscriber credit, and headless history. These are capacity budgets to verify on the selected runtime, not performance claims.

**OPS-03:** Disk-full, archive failure, or a replay quota does not reset the live terminal. Record `coldReplayAvailable=false`; synchronized views and the headless core continue. A new browser gets an explicit recovery-unavailable state, while above-terminal artifact tabs, full-screen readers and service metadata remain usable as long as their storage is healthy.

**OPS-04:** A metadata-store failure prevents new launches, notification/action dispatch and automated actions whose durable intent cannot be recorded. Keep existing PTY output draining where possible, expose degraded state, and allow explicit emergency stop. Do not continue effectful automation with an unrecorded ledger.

**OPS-05:** Retention never silently deletes a revision referenced by a retained reader pin, pending action, saved review pin, or retained verification result. Garbage collection operates on committed reference accounting and a grace interval. Source-file deletion does not delete captured artifact blobs.

### 14.3 Upgrade and recovery

Configuration and database schemas have independent versions. Back up metadata before a migration; fail without launching sessions if migration cannot complete. Runtime upgrades should occur after stopping sessions or through a separately designed ownership-preserving supervisor; v1 does not claim a hot daemon upgrade preserving PTYs.

Content/log recovery verifies headers, lengths, checksums/digests, and compatible core identity. A truncated terminal log is a historical prefix only; it cannot restore a fresh terminal to the current live state. Database recovery does not treat an old output log as proof that a process still exists.

### 14.4 Save session and startup restoration

**RESTORE-01:** **Save session** captures all open terminal sessions in the current workspace, including tabs outside the visible split tree. Save their logical sessionId, provider, savedGeneration, canonical working directory and observation source/time, verified native conversation reference and versioned resume descriptor. Capture tab order, split tree/ratios, selected session, panel width/collapse, selected artifact revisions and view positions, and any fullscreen reader owner/revision/position. Native histories remain in the provider's own store. Do not copy credentials, pending prompt text or a command-replay script into the snapshot. Native identity must come from authenticated provider metadata/events or a verified native history header; a window title, process name or “most recent” guess is insufficient. Obtain cwd from validated launch configuration, native cwd metadata or verified process state; never type `pwd` into the coding agent to discover it.

**RESTORE-02:** Save a versioned, checksummed snapshot with stable snapshotId/saveOperationId, workspaceId and creation time. The canonical contentDigest excludes its own field. Validate references and capture one consistent workspace/session revision boundary; publish the durable payload and latest-save pointer atomically. A failed save leaves the last committed save available. Repeating one saveOperationId returns the original result; conflicting content under that ID fails. Unsupported snapshot versions receive an explicit migration/rejection outcome. No saved state becomes executable merely because it passed checksum validation.

**RESTORE-03:** At application startup, restore the latest committed save automatically. If the daemon still owns the exact saved sessionId/generation, reattach that live PTY and native agent without launching another process or replaying input. A durable restoreOperationId and per-session mapping also identify a generation already resumed by an earlier attempt; repeated or concurrent startup reuses that verified result. Preserve the live native editor and cursor. A terminal scroll anchor is presentation metadata, never an instruction to send cursor keys or alter the agent's editor.

**RESTORE-04:** After daemon/OS restart, keep the logical sessionId and create a new generation for a validated exact native-conversation resume. Check the allowed/existing canonical cwd, installed provider/version, native ID or exact file identity, and supported resume route. Persist the restore-to-launch mapping and spawn-attempt marker before the first possible spawn. Resume the named conversation without a prompt, fork, generic command replay or “continue latest” lookup. Confirm the expected native conversation identity before marking the entry restored. An ambiguous spawn stays unknown and is reconciled; it must not start another agent automatically. This rebuilds a native session around retained history; it does not restore OS memory, the old PTY or arbitrary in-flight tool processes.

**RESTORE-05:** Restore eligible terminals independently. Missing cwd/history, unsupported resume or uncertain launch leaves that terminal's named error visible; it does not silently become a new conversation. **Start fresh** is an explicit per-terminal action that creates a new native conversation. Missing artifact content retains the saved artifact/revision metadata and an Unavailable view. Cold restoration never injects saved partial prompt text or terminal-screen/cursor commands. Apply a remembered reading/scroll position only when its referenced content exists and the native/viewer route supports it.

**RESTORE-06:** The host stores no subagent roster or actionable answer form. Saved attention notices are not replayed as fresh popup triggers. Native pending questions/approvals remain exclusively in the existing live terminal or the provider’s exact resumed conversation; restore never sends an answer. Reconcile previously running/unknown program jobs through their durable ownership records; never respawn them from a save. Automation rules persist separately. Restore their logical session bindings to the validated generation for future events; historical transcript rendering cannot trigger rules, and already derived actions retain their original scope. Startup restore requires no additional approval flow. An unsaved live process is not killed merely because it is absent from the saved layout.

Native resume is a provider-specific launch operation. Use the exact conversation ID with Codex `resume` and its explicit validated cwd [S23], Claude Code `--resume` [S24], Agy `--conversation` [S25], or Oh-my-pi `--resume` with a full ID/exact file [S26]. Do not use Oh-my-pi `--restore` for this feature: it can continue/retry unfinished work. Capture the observed provider/version and exact resume descriptor, and validate the resulting identity; documentation alone does not establish a live round trip. The tmux-resurrect analogy is saved arrangement/session reconstruction [S22], with no tmux dependency or generic process-command replay.

---

## 15. Trust, local access, and preview isolation

### 15.1 Local control surface

**SEC-01:** Bind the management server to loopback by default. Validate Host and Origin against the configured exact allowlist to resist browser cross-origin requests and rebinding. A random session ID is not authentication.

The reference bootstrap generates a one-use short-lived secret and opens a URL containing it in the fragment. Frontend code exchanges it in a request body, then removes it from browser history/location. Establish a host-only, HttpOnly, SameSite=Strict management cookie or an equivalent scoped browser session. Secure-cookie/TLS behavior must match the actual loopback transport; do not assume an unavailable HTTPS origin. State-changing browser calls also use anti-CSRF protection and exact Origin validation. WebSocket upgrades use one-use short-lived purpose-bound tickets and Origin checks; redact ticket query values from all logs. Reject ambiguous duplicate management-cookie names rather than choosing an attacker-controlled value by order.

**SEC-02:** Native bridge credentials are separate from browser management credentials. A bridge token is scoped to a provider adapter, session, generation, and allowed passive event operations. It cannot launch arbitrary sessions, change roots, or approve any operation. Unix-domain sockets/named pipes may replace loopback HTTP where they preserve the same contract.

The application runs under the user’s account. It does not isolate a malicious local process with equivalent OS privileges, and it does not replace an agent’s own execution sandbox. This is a defined trust boundary, not a claim of stronger isolation.

### 15.2 Artifacts and previews

**SEC-03:** Treat terminal output, filenames, Markdown, diagrams, images, PDF, HTML, tool arguments, and classifier responses as untrusted content. Parse bounded formats, escape display text, and keep instructions in those inputs from becoming host policy.

**SEC-04:** Serve executable/HTML previews from a separate origin with no management credentials, or use an opaque sandboxed frame with tightly restricted capabilities. A different port on the same hostname is not sufficient cookie isolation because cookie scope is not port-based. The reference design uses a distinct preview host/address with no parent/subdomain cookie relationship to management, host-only management cookies, and rejection of preview-origin management requests. A loopback-address pair may implement this after platform testing; custom host configuration must preserve the isolation and duplicate-cookie rules. [S17]

Static HTML uses a sandbox without scripts by default. An explicitly enabled app preview may allow scripts inside its isolated origin, but cannot access the management API, inject parent DOM, open arbitrary popups, or navigate the workspace without an explicit mediated action. Preview links and downloads require normal user actions. Do not combine a same-origin untrusted frame with permissions that let it remove its sandbox. [S18]

**SEC-05:** File publication uses allowed-root/handle checks, byte/type/decode budgets, and immutable capture. Do not follow arbitrary `file:`, `javascript:`, or custom-scheme links from artifact content. A registered development server URL must pass configured protocol/host/port policy before embedding.

### 15.3 Secrets and diagnostics

**SEC-06:** Store provider/Jev credentials by secret reference. Never return them in launch-descriptor JSON, command previews, error details, support bundles, or mockup fixtures. Environment display is an allowlisted summary. Do not make terminal logging a password collection feature; provide a clear per-session retention setting.

Diagnostic exports show versions, digests, event types, timings, queue sizes, and redacted errors by default. Including prompt/output/artifact contents is an explicit export option with a reviewable file list. Event-derived analytics remain local in v1 unless separately configured.

---

## 16. Performance, observability, and accessibility targets

These are proposed acceptance targets to measure on a documented reference machine: an 8-core desktop, 16 GiB RAM, local SSD, supported browser, eight sessions with two producing output, and loopback networking. They are not measurements of a built application.

| Target | Proposed criterion |
|---|---|
| Session switch with cached panel state | p95 ≤100 ms to display the correct owned panel; terminal attachment may show its own progress. |
| Local request event → attention UI | p95 ≤200 ms, excluding provider/hook delivery time. |
| Divider drag | Visual layout stays responsive; PTY resizes coalesce to at most 30/s with a final acknowledged size. |
| Existing-view replay | Process bounded chunks without freezing browser input; show progress when catch-up exceeds one second. |
| Cold replay | Show progress and allow cancellation; completion depends on retained log size and measured core throughput. |
| Classifier failure | No effect on PTY drainage or native terminal responsiveness. |
| Artifact parsing | Off the terminal/UI critical path; cancellation and size limits enforced. |
| Memory | Bounded by configured sessions, queues, history, blobs, and viewers; no subscriber can retain unbounded output. |

**OBSERV-01:** Correlate sessionId, generation, actionId, requestId, inputId, eventId, and artifact revision in structured local logs. Preserve evidence level and failure reason. Do not log raw secrets or entire prompt bodies by default.

Metrics include live sessions, PTY/core ingestion lag, ring/archive bytes, subscriber lag/credit, replay failures by reason, writer conflicts, pending manual drafts, prompt state counts, uncertain actions, notification expiry/delivery state, artifact capture/decode failures, classifier latency/abstentions/stale rejection, and adapter capability degradation.

**A11Y-01:** Verify all non-terminal controls by keyboard; visible focus; named tabs/dividers; correct selected state; nonmodal notification semantics; modal focus only where appropriate; reduced motion; adequate contrast; text status independent of color. Verify screen reader announcements for attention notice opening, source unavailability and delivery uncertainty without repeatedly announcing terminal redraws.

**A11Y-02:** Preserve native terminal accessibility support where available and expose a read-only plain-text current-output view as a supplemental route. Do not claim a visual canvas alone is a complete accessible terminal. This fallback is read-only and cannot be used as a fake input-state proof.

---

## 17. Configuration, packaging, and implementation sequence

### 17.1 Internal launch descriptors and native settings

The daemon uses internal launch descriptors to resolve each supported agent's executable, argument array, adapter/bridge setup, allowed working roots, and required environment references. These are implementation configuration, not user-facing launch profiles. New session exposes only agent selection and project/working directory. The selected agent owns its model, reasoning, permissions, and other native settings through its existing terminal interface.

Resolve known installed executables and report a concrete unavailable/startup error when one cannot be launched. Do not add a profile editor, startup-argument form, or native capability-report page. The host does not install or upgrade agents invisibly. Construct process execution using an argument array; never concatenate user input into a shell command. Resume uses the provider's documented native conversation/session identity and creates a new application generation.

**CFG-01:** Changes affecting the executable, adapter revision, keybindings, launch mode, permissions, or terminal semantics invalidate relevant capability validation. The host's recorded launch snapshot stays immutable. Native settings may change through the agent terminal during the same process; observe those changes and invalidate affected live capabilities. Re-establish the required current configuration before agent-input dispatch, and disable an affected route when its semantics cannot be observed or constrained by the validated adapter. Future launches use the current internal descriptor and the agent's own configuration. A launch fingerprint alone is not proof of the current native input route.

### 17.2 Deployment unit

The distributable contains the UI, daemon/runtime, wterm/Ghostty WASM and adapter, platform PTY binding, database migration logic, local helper, and provider bridge modules. Agent CLIs and their provider accounts remain independently installed/configured. Runtime dependencies and assets should be bundled for local operation; Jev is a configured external service, not required to render or reconnect the terminal.

The daemon is user-scoped and may run as a managed background process. A local launcher opens the authenticated browser workspace. Application updates must preserve versioned configuration/artifacts and follow the stopped-session upgrade rule. Do not advertise tmux, desktop Ghostty, or an external database as setup requirements.

### 17.3 Implementation order

| Stage | Deliverable | Exit criterion |
|---|---|---|
| P0 — Runtime proof | Direct PTY, headless core, origin-aware wterm bridge, raw-byte provider, one live/replayed view. | G-01; no duplicated device replies, bounded input admission, Unicode and replay correctness. |
| P1 — Session workspace | Bottom session/attention selector and above-terminal artifact tabs, pair splits, resizable information-only right panel, layout persistence, immediate full-screen artifact readers. | Ownership, placement and open/close acceptance cases; no wrong-session reductions. |
| P2 — Artifacts and attention | Immutable capture/viewers, informational popup and source-terminal navigation, no answer forms or subagent panel. | Revision isolation, notification deduplication and wrong-source cases. |
| P3 — Native adapters | Codex, Claude, Agy, Oh-my-pi launch descriptors, internal capability discovery, native evidence, fallback routes. | Per-provider documented claims verified against pinned actual installations. |
| P4 — Automation and Jev | Durable prompt queue and program jobs, manual input ownership, literal keyword rules, optional Jev, bounded workflow authority. | G-03 and G-04 with uncertainty/race/fault cases. |
| P5 — Release hardening | Packaging, recovery, diagnostics, retention, accessibility, cross-platform matrix. | G-05 through G-08. |

Do not implement detector-driven permission clicks as a shortcut to P3. The product remains useful as a paired terminal/artifact workspace while individual adapter capabilities are being validated, but an incomplete capability must be labelled rather than counted as completed support.

---

## 18. Verification and release gates

The detailed scenarios and requirement traceability are in ACCEPTANCE.md and the three annexes. Tests should exercise externally visible behavior and the actual boundary at risk. Pure mockup model checks are useful for design regressions but do not establish PTY, browser rendering, provider hooks, permissions, or native acceptance.

| Gate | Required evidence | Blocks |
|---|---|---|
| G-01 Terminal foundation | Pinned core/provider; user vs reply origins; direct geometry replies; Windows raw-byte route if shipped; complete replay boundary; bounded queues and write-admission semantics. | Any production terminal release on affected platform. |
| G-02 Pairing and review | Bottom session/attention selector and above-terminal artifact tabs; information-only sidebar; artifact click opens full viewport; informational source-terminal popup; no extra prompt field or generic Send/Submit controls; real browser accessibility/rendering checks. | UI release. |
| G-03 Adapter dispatch | Exact installed version/config per claimed capability; native-terminal-only answers; notification source/dedup; prompt paste/submit/acceptance; unsolicited-dialog race addressed. | Enabling affected write capability. |
| G-04 Detector and rules | Recorded positive/negative fixtures; stale/cross-session rejection; typed rule triggers; budgets; no classifier authorization; unavailable-service behavior. | Jev/rules enabled by default or claimed reliable. |
| G-05 Recovery and durability | Browser disconnect/refresh/overrun, daemon death, disk full, interrupted writes, immutable blobs, idempotency and uncertain-action reconciliation. | Persistence/reconnect claims. |
| G-06 Isolation and input boundaries | Root/path races, preview origins/cookies, frame schemas/bounds, credential redaction, bridge scope. | Exposing previews/bridge/API beyond a development prototype. |
| G-07 Platform packaging | Launch/resize/encoding/process-stop tests on each advertised OS; packaged assets/native dependencies; supported browsers. | Shipping that platform. |
| G-08 User workflow | End-to-end create → work → artifact review → respond → automate → detach/reconnect → stop/archive, including manual intervention. | Full v1 claim. |

**REL-01:** Claiming support for all four agents requires a usable native-terminal launch path for each, correct artifact/session association, truthful owning-session status, and a declared capability matrix. Claiming automatic follow-ups for an agent additionally requires at least one validated safe configuration for that capability. If a required capability cannot be made safe or supported, escalate it as an explicit product scope decision; do not silently delete the requirement or fake success through screen scraping.

**REL-02:** This package is a reviewed specification and illustrative mockup set. It is ready for implementation planning and the P0 compatibility work. It does not establish production readiness, real agent interoperability, browser-rendered visual correctness, or measured performance. REVIEW.md records what was actually checked and what remains a release gate.

---


---

<a id="ux"></a>

## Package part: UX and mockups annex

Source document: `annexes/ux-and-mockups.md`.

# UX and Mockup Specification

**Status:** proposed implementation requirements, incorporating the interaction model accepted in the conversation.  
**Revision:** 1.5, 2026-12-05.  
**Scope:** browser workspace behavior and the supplied design scenarios. Terminal transport, native adapter behavior, and automatic dispatch contracts are specified in the companion annexes.

## 1. Product center and authority

The principal product object is a **session pane**: a native terminal session and its resizable right information panel, presented as one workspace. The right panel contains only agent and service information: progress, current activity, status, connection or service health, queue progress, and program jobs. The session selector sits at the bottom of the workspace. A separate row of artifact tabs sits directly above its owning terminal; selecting an artifact immediately opens a reader across the whole application viewport.

The current revision preserves the corrected interaction model. The session selector belongs at the bottom, artifact tabs above their owning terminal, and artifact content in an immediate full-viewport reader. The right panel contains agent/service information. The native terminal already handles prompts, so the host provides no additional prompt field, generic Send/Submit controls, draft-discard control, or input caption. Internal protection of human input remains.

The first accepted mockup is preserved as [accepted-workspace.html](mockups/accepted-workspace.html) for design history. The current [gallery.html](mockups/gallery.html) is the visual baseline and covers the states required for implementation. Both use illustrative data. They do not run agents, execute commands, approve real operations, or connect to a daemon.

The requirements below define intended product behavior. Pixel measurements are proposed initial defaults. The implementation may refine visual spacing while preserving ownership, accessibility, information hierarchy, and acceptance criteria. A mockup must not be used as evidence that a native integration or terminal capability has been validated.

## 2. Session ownership and layout

### UX-001 — One owner for the complete pair

Every mounted session pane is bound to one stable session ID. Its terminal, header, right panel, artifact selection, program-job status, attention notices, and local prompt queue must all resolve through that owner. Events must never be routed by the currently focused tab alone.

The bottom session selector selects complete session panes. Artifact tabs sit directly above each owning terminal. An attention highlight remains until its notice is acknowledged or current attention evidence changes; selecting the tab does not imply that a native question was answered. Changing sessions must not leave the old terminal beside another session's information or retarget an open reader. A process restart within a session creates a new run generation; old requests and delivery attempts are invalidated while historical artifacts remain identifiable by their original run.

### UX-002 — Per-session presentation state

Remember information-panel width, collapsed state, expanded service/job details, and expanded service/activity sections. Separately remember the session's selected artifact, explicitly selected revision, reader scroll position, and PDF page or image-view settings when applicable. Selecting an artifact does not put its contents in the information panel. State is scoped to the local browser workspace and session. A second browser viewer can have its own presentation preferences.

Restoration must use semantic keys such as artifact ID and revision, not a file's position in a changing list. If a remembered artifact is unavailable, preserve its identity in an explanatory empty state and offer other artifacts. Do not silently display a different file under the previous title.

### UX-003 — Split whole pairs

A split contains complete session panes. Each pane keeps its own terminal and right panel. Closing a split removes that view; it does not stop its agent. For the first version, a session appears at most once in a browser layout. Selecting an already displayed session focuses its existing pane.

Independent sessions remain in the session selector. The host has no subagent or cross-provider program-job list.

### UX-004 — Resize behavior

Use a visible vertical divider with a 10 CSS-pixel interaction area. Initial information-panel width is 28% of the pair; remembered widths take precedence. While both regions are side by side, preserve a 320-pixel terminal minimum and a 240-pixel information-panel minimum. Clamp the visible split to available space without destroying the user's preferred proportion. These are proposed defaults, not dimensions chosen by the user. Opening an artifact covers this layout without changing its split ratio or accepted PTY size.

Pointer dragging updates geometry continuously; PTY resize propagation is coalesced by the transport implementation. Keyboard focus on the divider supports Left/Right in two-percentage-point steps and Home/End for the current allowed bounds. The separator exposes its orientation, value, bounds, and accessible name. Escape ends an active pointer resize without changing session ownership.

### UX-005 — Collapse and narrow layout

The information panel can be collapsed independently of the session. Its state remains available on expansion. Below a 700-pixel pair width, stack the terminal and information panel vertically; hide the horizontal-size divider. Repeat the owning session label at the panel boundary. The bottom session selector and above-terminal artifact tabs remain reachable. The narrow layout retains artifact access, attention, jobs, and service controls.

A split layout that cannot hold both pairs side by side stacks complete pairs. There must be no horizontal page scrolling caused by minimum terminal or panel widths. Clicking an artifact tab immediately opens a full-viewport reader covering every terminal pair, divider, information panel, and underlying navigation. Its toolbar provides artifact navigation, owner/revision identity, and **Close / Return to terminal**. It opens without an intermediate preview or Expand button and contains no agent sidebar or terminal drawer. Closing the reader restores the saved arrangement, terminal scroll, and native input text. The underlying terminal remains mounted and running; covering it must not send a zero-size PTY resize. Application-wide reading does not require browser or OS fullscreen.

## 3. Right-panel information hierarchy

### UX-006 — Persistent owner and concise activity

The panel header identifies the agent, session/task, and run context. Beneath it, display one concrete current activity, such as “Running authorization tests,” followed by relevant progress, service health, queue progress, and program jobs. This panel contains no artifact tabs, file lists, document viewers, or detailed response forms. All question answers and approvals stay in the native terminal. A centered popup is informational only.

Execution status and viewer connection state are separate. An agent can remain working while a viewer reconnects. A terminal disconnection must not be represented as agent completion.

User-facing states distinguish Starting, Working, Ready, Waiting for you, Needs attention, State unknown, Stopping, Exited, Launch failed, Interrupted, and Archived. Status provenance is available in details. Insufficient/currently unavailable owner metadata shows Unknown or Stale; there is no subagent panel or child count.

### UX-007 — Artifact tabs above the terminal

Place a session-owned artifact tab row directly above its terminal. Clicking a tab immediately opens the selected content in the full-viewport reader. Overflow can use a scrollable tab row or accessible menu without moving the files into the information panel. The reader provides its own artifact navigation; switching artifacts there keeps the reader open and retains the correct owner.

The reader always identifies the artifact's filename or title, type, revision, and owner. Retained verification references identify their exact immutable content/revision. The last selected artifact may be remembered as metadata while the terminal is visible, but no side-panel preview remains open.

### UX-008 — Owning-session information only

The right panel shows only its terminal owner’s status/progress, services and attributed program jobs. Remove the subagent section, native child counts and worker rows entirely. Native subagent management stays inside the coding agent's existing terminal interface. Independent agent terminals remain in the bottom selector. Service/job details may expand in place; artifacts remain above-terminal tabs/fullscreen readers.

### UX-009 — Reading and explicit notification rules

Ordinary status, artifacts and default attention updates do not replace the selected artifact or move focus. A configured **Show popup and switch to terminal** action is the explicit exception: it preserves the reader position, reveals its exact source terminal and shows an informational notice. It never opens artifacts automatically or builds an answer form. Duplicate deliveries do not repeatedly switch tabs.

## 4. Artifact behavior

### UX-010 — Required and produced artifacts

The artifact tabs and reader distinguish required artifacts from all workspace file changes. Relevant artifact states include Available, Missing, Updated, Unreadable, and Removed. A required but unpublished artifact is a visible named tab/item with its expected purpose; opening it shows the missing state in the full-viewport reader. If the workflow supports it, **Request artifact** creates an ordinary queued prompt with a visible reason and target.

Directory changes alone do not establish that a file is a deliverable. Ownership comes from explicit publication, an adapter-provided artifact reference, or the configured task convention.

### UX-011 — Stable revision while reading

When revision 4 arrives while the user reads revision 3, retain revision 3 and its scroll position. Display “Viewing revision 3 · revision 4 available.” **Open revision 4** is explicit. A superseded artifact remains readable while its retained content exists.

Artifact revision changes are reading state only. The host does not bind browser approvals to the reader; native permissions/answers remain in the terminal.

### UX-012 — Viewer contracts

| Viewer | Required behavior |
|---|---|
| Markdown | Render supported headings, lists, tables, code, and diagrams; offer source access when parsing fails. |
| Diff | Identify base/target or recorded revision; preserve filenames and line structure; distinguish additions/removals by labels or signs as well as color. |
| Diagram | Fit the full-viewport reader, provide zoom as needed, and preserve readable labels. The rendered diagram must retain a connection to its source artifact. |
| Image | Show filename, revision, dimensions when known, fit/zoom controls, and accessible alternative text when available. |
| PDF | Show page selection/count and fit controls; retain the selected page per session/artifact revision. |
| Text/unknown | Offer a bounded text/source view or an explicit unsupported-format/download state. |
| Application/HTML | Use an isolated preview context; retain the owner and preview target in its surrounding chrome. |

All viewer types open in the same full-viewport reader with their appropriate toolbar and scrolling behavior; none requires an additional expansion step. Generated HTML and Markdown content must not gain access to the workspace application's session cookies, local API, or privileged UI bridge. External content is not automatically fetched merely because an artifact references it. These are renderer/transport obligations, not permission banners that interrupt ordinary reading.

## 5. Informational popup and native interaction

### UX-013 — Attention belongs to its source

A source-bound attention item highlights its bottom session tab with text/icon plus contrast. Plain detection does not imply permission to send input. Only an enabled notify_terminal rule requests the combined popup/navigation action. Its source session/generation is immutable; the active tab or another prompt destination cannot replace it.

### UX-014 — Show popup and switch to terminal

The action reveals/selects the exact source terminal and opens a centered informational popup. Show the source agent/session and configured message. Preserve any artifact reading position for later return, without opening artifacts automatically. The popup has no question fields, selectable answers, Allow, Deny or Submit. The former Needs your answer surface is removed.

### UX-015 — Local dismissal and duplicate delivery

Dismiss/Escape acknowledges only the notice’s presentation. It does not resolve a native question, approve/cancel an operation or change native input. An action/notice ID shown or dismissed in a view cannot reopen on replay or repeatedly switch tabs. Fresh distinct occurrences may notify again. A source restart makes the old action source_unavailable instead of redirecting it to another generation.

### UX-016 — Answer in the native terminal

The user responds through the coding agent's existing terminal interface. The app does not infer a browser form from prose, keywords or Jev output and does not translate a popup click into an agent answer. Native questions/approval dialogs may still be shown inside the terminal specimen, because they are part of that native UI.

### UX-017 — Connection and input limits

Navigation/focus does not grant a writer lease, clear a pending draft or send a key. A read-only viewer retains its conditional Take control banner. A replay gap or disconnected terminal keeps its explicit unavailable state. With no connected browser, retain pending attention until presentation/expiry. An inactive browser can select the source within the app, but cannot guarantee OS foreground. Never label delivery as proof the user saw or answered the native request.

## 6. Prompt queue and manual use

### UX-018 — Visible automatic actions

Show compact queue progress in the service information only when actions exist. A scoped queue detail view exposes each action's target task, template or intended prompt, trigger/reason, state, and artifact/revision inputs. This does not add a second composer or put artifact contents in the information panel.

Differentiate Queued, Blocked, Prepared, Sending, Awaiting receipt, Accepted, Failed, Cancelled, Expired, and Delivery uncertain. Transport admission does not prove agent acceptance. Task completion and its success/failure result are separate from prompt delivery. None of these states may be inferred solely from terminal silence.

### UX-019 — Manual draft ownership

Users type, submit, and cancel in the native agent terminal interface. The host adds no prompt field or textarea, no generic **Send/Submit** button, no **Discard draft** button, and no **Native terminal input** caption. The informational notice in UX-014–017 has no answer controls; native terminal input handles all questions and approvals. Manual composition still establishes an internal reservation that pauses automatic prompt dispatch for that session. Queue status may explain that it is waiting for native input to finish, without adding controls around the native composer. Do not erase, append to, or submit the user's text to make room for an automatic prompt.

A validated native submit/cancel or explicit reconciliation of the native composer releases the reservation according to the input contract. Inactivity alone does not prove that text has been abandoned or that the composer is empty. Taking control preserves existing text and its protection; uncertain composer state keeps automation paused. The gallery depicts the CLI prompt within terminal output and provides no editable host prompt field. Real native input belongs to the terminal integration; the mockup does not simulate a second editor or impose common submit keys on every provider.

### UX-020 — Uncertain delivery

When bytes may have been delivered but acceptance is unknown, show Delivery uncertain and keep automatic resend unavailable. **Reconcile delivery** asks the adapter/dispatcher for current evidence. If reconciliation remains inconclusive, the UI must retain uncertainty and offer inspection. The gallery demonstrates a successful reconciliation path using local fixture data.

## 7. Connection and lifecycle states

### UX-021 — Reconnect and catch-up

Display a scoped connection banner over the affected pane. Retain the session identity, agent status, artifacts, and requests while the terminal restores. Disable input during replay. Progress should report actual replay position or a simple restoring state, never an invented percentage.

At the replay-to-live boundary, enable input only after the session protocol confirms a current viewer and input owner. A connection banner must not imply that the agent stopped working.

### UX-022 — Recovery unavailable

If the required replay prefix is missing, identify the restoration failure explicitly. Keep available artifacts and retained transcripts accessible. A transcript view is historical text, not a reconstructed live terminal. Do not quietly start a replacement agent or display a partial tail as a complete restored terminal.

### UX-023 — Exit and archive

When the process exits, disable input and show the observed exit status. Retain its artifacts, requests' final dispositions, and panel state. **Archive session** is distinct from closing a view and stopping a running process. An archive operation preserves the session's historical context.

A new run has a new process generation and cannot inherit pending approvals or uncertain submissions from an old run.

## 8. Keyboard, focus, and accessibility

### UX-024 — Semantic controls

Use actual buttons, form inputs, dialogs, tab semantics, and separator semantics. Session and artifact names must remain available in accessible labels when visibly abbreviated. Status and session attention must be expressed in text/icons as well as color. The full-viewport reader identifies its owner and artifact and provides a keyboard-reachable Close/Return control.

The bottom session selector and above-terminal artifact tabs support keyboard traversal without sending navigation keys into the terminal. While the reader covers the workspace, reader keys cannot reach any underlying terminal. The terminal retains agent shortcuts when it owns focus. Product shortcuts must not override ordinary copy/paste, browser navigation, IME composition, or agent interrupt keys.

### UX-025 — Notification and modal focus

The informational popup is nonmodal and has a keyboard-reachable Dismiss control. Escape dismisses only its local presentation. Native terminal navigation restores focus when input is available, without sending a key or acquiring a writer lease. Preserve read-only/recovery restrictions. The artifact reader's Close/Return restores its originating terminal layout and input. A separate genuinely modal operation traps focus and restores its trigger; hidden controls never retain focus.

### UX-026 — Focus and resize stability

Artifact switching within the reader retains focus on its selected artifact control. Closing the reader restores focus to the originating above-terminal artifact tab or another surviving control for that session. Service/job expansion retains its triggering control. Resizing does not focus another pane or change the input owner. Ordinary live updates do not move focus or repeatedly announce terminal output. The explicitly configured notify_terminal action is the source-terminal navigation exception.

Use polite announcements for selected session changes and completed user actions. Reserve urgent alerts for interaction failures that require immediate action.

## 9. Setup, control, and diagnostics

New session asks only for **Agent** and **Project / working directory**. The application derives the initial session label and metadata; there is no task/name field, prompt field, executable editor, or startup-argument form. A successful launch creates a complete pair and focuses the native terminal. An explicitly configured internal lifecycle policy may queue an automatic prompt under the ordinary dispatch guards; it adds no launch-setting field or third public rule trigger. Failure leaves concrete diagnostics and must not substitute another agent.

There is no Profiles page, button, editor, or duplicate native capability/settings screen. Model, reasoning, permissions, and the agent's other native settings remain in its existing terminal interface. Internal launch descriptors and adapter compatibility evidence serve the implementation; they do not create a second settings surface. M18 depicts the native terminal settings context and claims no real CLI validation.

The **Automation** header action opens an ordered **rules list**, with one row per independently named rule. Each row shows its source, event/condition summary, action summary and enabled state, with its own **On/Off**, **Edit**, **Delete**, **Up** and **Down** controls. Up/Down changes the visible processing order; the first/last unavailable move is disabled. **Add rule** remains available, including in an empty list. The rule list, its order and each enabled state are saved independently from the local editor draft.

**Add rule** opens a new local draft; **Edit** loads the selected stable ruleId. **Save** validates and creates or updates only that rule, then returns to the list. **Cancel** closes the editor without modifying saved settings. A stale revision reports a conflict while preserving the draft. Conditions use the familiar mailbox-rule structure; the user does not write an expression language.

| Editor section | Functional controls and behavior |
|---|---|
| Watch | One source session or All sessions. Source means the terminal producing the event, independently of a prompt destination. |
| When | New terminal output or Artifact published. Terminal output also identifies Output block (default) or Finalized logical line; artifact events omit this choice. |
| If | Required condition group. Choose ALL / AND or ANY / OR; add/remove conditions and nested groups. Each row has a field, compatible operator and literal value. |
| Except if | Optional exception group using the same controls. Add/remove the exception section explicitly; no exception is different from an empty group. |
| Matching | One Case sensitive setting applies to every literal in the rule. New rules default to insensitive. |
| Do this | Exactly one existing action: Send prompt, Run program, or Show popup and switch to terminal. |
| Processing | Stop processing more rules, checked for a new rule. It stops only lower rules for that event after this action is accepted. Optional Jev remains per rule. |
| Check conditions | Bounded sample data, a test button, and per-condition/group TRUE/FALSE/UNKNOWN plus the final result. Testing has no effects and does not save. |

Fields are **Output text**, **Provider**, **Session name**, **Working directory**, **Artifact name** and **Artifact type**. The menu offers only fields compatible with the selected event. Output/name/directory fields offer **Contains**, **Does not contain**, **Equals**, **Does not equal**, **Starts with**, **Ends with**, **Is empty**, **Is not empty**. Provider and artifact type offer equality/inequality and emptiness. Hide the value input for empty/not-empty. Provider values are a fixed supported-agent choice; artifact type uses MIME values. No regex or shell syntax is implied by a text value.

The root and nested groups show their ALL/ANY choice next to their children. Group indentation and labels must keep the expression readable at a glance. A rule permits three group levels and 24 conditions total across conditions and exceptions; reject over-limit changes with an inline reason. Empty groups, missing values, unavailable source/template and invalid program fields cannot be saved; show the relevant inline error and retain the draft. Deleting a row/group edits only the draft. Changing event kind must expose any incompatible rows for correction and must not silently reinterpret their values.

The worked attention rule reads **(Output contains “waiting for approval” OR Output contains “needs input”) AND Output does not contain “example”**, **Except if Output contains “cancelled”**. The action is **Show popup and switch to terminal**. It demonstrates both a nested ANY group and a negative condition without duplicating actions. A complete example can be tested before saving.

The action selector retains **Send prompt**, with a registered template and explicit destination, **Run program**, with executable/arguments/cwd/timeout, and **Show popup and switch to terminal**. The notification uses a bounded default title/message identifying source and rule; it needs no separate message editor or destination override. It always selects its triggering source and sends no native input. Scripts use an explicit interpreter and script path. These are rule settings, not a generic agent prompt field or replacement native settings. No shell expansion or captured-text interpolation is implied. Enabling the rule authorizes its configured runs without asking for approval at every match.

**Test rule** opens the local sample view. **Check conditions** evaluates the selected draft against one immutable bounded sample. Show a clear “Conditions matched,” “Conditions did not match” or “Cannot determine” result and identify exception suppression separately. A missing/truncated sample is UNKNOWN; does-not-contain must not turn missing text into a match. All rows inspect the same sample. Test does not save, subscribe to real output, show a notification, move focus, enqueue a prompt or run a program. The gallery provides a separate explicitly labelled **Simulate event** control for demonstrating the selected rule’s fixture action. When Jev is enabled but not run, state that only deterministic conditions were tested.

In production, each new event uses the captured saved rule order. **Stop processing more rules** takes effect only after that rule’s action is durably accepted; disabled, nonmatching, excepted, unknown or action-rejected rules do not stop lower rows. A pending optional Jev gate pauses evaluation of that event; rejection/timeout/unknown continues with lower rows, while an accepted action can commit its stop. Reordering affects later events and leaves accepted actions intact. On/Off, Delete and semantic Save revoke the old rule authority and stop/cancel unsent actions as defined in AUTO-03. A rule change does not undo or resend effects already begun. Cancel does not change authority because it changes no saved rule.

All conditions/exceptions inspect the same finite record. A terminal output block closes after the configured settled boundary, 400 ms by default; does-not-contain means absent from that captured block, not from future output. Collection limits or missing fields yield UNKNOWN, and a TRUE or UNKNOWN exception suppresses the action. New live occurrences remain eligible; repaint, reconnect replay and old transcript history cannot run an action again. Legacy exact-line rules retain Finalized logical line scope, case and their previous independent processing behavior. Jev off keeps matching deterministic; Jev cannot override these conditions or grant permissions.

Program jobs run separately from the agent terminal and can proceed while the agent is busy or waiting for input. Their state/progress appears in the existing source session’s information panel, with a functional **Stop** action for a running job. Logs and produced output appear as source-owned artifact tabs above the terminal and open fullscreen. Show the actual exit status, failure, cancellation, timeout or **Launch unknown** result. No new job-management page appears. Stopping the source agent or closing its browser view does not silently kill or reassign an already running job; rule Off/Delete stops unstarted work while a running job remains separately stoppable.

An observer may read artifacts and change local presentation. Only when another window owns input, show a concise read-only banner with a functional **Take control** action. This direct action preserves existing native input text and its internal reservation. After ownership transfers, remove the banner and focus the native terminal so the user can continue, submit, or cancel there. Taking no action leaves the window read-only. There is no dedicated Input control page or navigation item, lease-management screen, draft preview, or discard option. Disconnection and inactivity do not release the native input reservation; the daemon handles ownership and write draining internally.

Lifecycle controls distinguish Close view, Stop agent, and Archive session. Stop targets a process generation; archive requires no live owned generation. An interrupted runtime requires verified cleanup or explicit acknowledgment of lost ownership, retaining any unmanaged-process warning. Diagnostics distinguish process liveness, viewer recovery, retained replay prefix, storage budgets, and unexecuted compatibility gates. Storage figures in the gallery are fixtures, not product defaults.

### Save session and automatic restore

The workspace header provides **Save session**. It saves the current workspace's open terminal tabs and native conversation references, working directories, split layout, selected session, panel geometry, artifact revision/view positions and fullscreen reader state. Confirm successful persistence with its saved time; a failure keeps the previous save. This is workspace metadata, not a copy of native history or a hidden prompt queue.

On startup, automatically restore the latest committed save. Reattach verified live sessions in their existing generations. After a daemon or OS restart, resume each exact native conversation in a new generation while retaining its logical session identity. Show restoring/reattached/resumed/error per terminal; repeat startup must not create duplicates. A missing directory, unavailable conversation or unsupported resume remains an explicit error with **Start fresh** as a separate action. Never silently substitute a new conversation. Missing artifact content retains its named Unavailable state. No child roster or browser answer form is saved. Old notices are not replayed as fresh triggers; pending native interactions remain terminal-owned. Live native input is preserved; cold restoration does not send a partial saved prompt or replay commands. This follows SPEC RESTORE-01–06 and needs no tmux dependency or extra approval popup.

## 10. Supplied screen registry

All scenarios are available from the **Design scenarios** selector outside product chrome in [gallery.html](mockups/gallery.html).

| ID | Scenario | Principal requirements | Local interactions |
|---|---|---|---|
| M01 | Session workspace | UX-001–009 | Switch sessions through the bottom selector; resize/collapse the service panel; open any artifact directly fullscreen. |
| M02 | Two session pairs | UX-001–005 | Independent paired information panels and owning artifact tabs; fullscreen reading preserves both pairs. |
| M03 | Artifact updated while reading | UX-010–012 | Retain old revision; explicitly open the new revision. |
| M04 | Artifact viewer formats | UX-012 | Open Markdown, diff, diagram, embedded SVG image, or representative PDF pages in the full-viewport reader. |
| M05 | Owning-session information | UX-006/008 | Inspect owner status/progress, services and jobs; no subagent section or child counts. |
| M06 | Native terminal approval | UX-016 | View the agent’s own approval prompt in its terminal; no host decision form/buttons exist. |
| M07 | Attention popup and terminal switch | UX-013–017 | A configured rule reveals its exact source terminal and shows an informational notice; Dismiss sends no native answer. |
| M08 | Attention and terminal navigation | UX-017 | Reveal the source terminal without acquiring a writer lease or sending keys. |
| M09 | Queued prompt and manual draft | UX-018–019 | Observe a native terminal draft and blocked queue as fixture state; no host prompt field or submit control appears. |
| M10 | Uncertain prompt delivery | UX-020 | Reconcile the fixture action without resending. |
| M11 | Reconnecting and catching up | UX-021 | Finish the illustrative catch-up and restore input. |
| M12 | Terminal recovery unavailable | UX-022 | Read retained transcript while live input remains unavailable. |
| M13 | Narrow session layout | UX-005, UX-024 | Bottom session selector, above-terminal artifact tabs, stacked terminal/information panel, and full-viewport artifact access. |
| M14 | Exited and archived session | UX-023 | Archive the terminated session while retaining artifacts. |
| M15 | Required artifact missing | UX-010, UX-018 | Create a visible prompt action for the missing artifact. |
| M16 | Native attention remains in terminal | UX-015–017 | Inspect the current native prompt; no saved host form can answer or approve it. |
| M17 | New session | WF-01; UI-023; UX-001, UX-018 | Choose agent and project/working directory only; start the fixture terminal with derived session metadata. |
| M18 | Native agent settings | §9; UI-023; CFG-01 | View the agent’s native terminal settings context with its ordinary service panel. No Profiles page or duplicated host settings form appears. |
| M19 | Outlook-style automation rules | §9; UI-022; AUTO-09–12 | Ordered list and independent controls; nested conditions, exceptions, literal operators and case; effects-free tests and separate event simulation; one prompt/program/source-notification action per rule. |
| M20 | Session open in another window | §9; UX-019 | Read-only banner offers Take control; successful action preserves native input, removes the banner, and enables the terminal. No control-management page appears. |
| M21 | Close, stop, and archive | WF-08; UX-023 | Close and reopen view; request stop; observe exit; then archive. |
| M22 | Diagnostics and replay budget | §9; UX-021–022 | Inspect retained-prefix status and configure illustrative budgets. |
| M23 | Fullscreen artifact reader | UX-005, UX-007, UX-025 | Read across the entire viewport; switch reader artifacts; close to restore the terminal and service sidebar. |
| M24 | Save session and startup restore | UX-002; RESTORE-01–06 | Save current tabs/layout/native identities; reattach live or resume exact conversations; show per-terminal errors and explicit Start fresh. |

## 11. Acceptance scenarios

1. **Owner switching:** each terminal keeps its own panel, artifact tabs and status. Background output cannot retarget another pair.
2. **Split/resize:** complete pairs move together; panel preferences survive selection, fullscreen reading and narrow layout.
3. **Artifacts:** one click opens the full viewport; revision updates stay explicit and Close restores native terminal geometry/input.
4. **No subagent panel:** owner status/services/jobs remain; no worker rows, child counts or cross-provider roster appears.
5. **Notification action:** an enabled rule shows a plain informational popup and switches only to the exact triggering source terminal.
6. **No host answers:** popup/ordinary chrome contain no answer fields, approval choices, generic prompt composer or Submit control; native terminal remains the input path.
7. **Dismiss:** local acknowledgment never answers/cancels a native question or changes its input.
8. **Deduplication:** repaint/replay/reconnect of one occurrence cannot reopen its notice or repeatedly switch tabs.
9. **Source restart:** stale-generation notices become unavailable, without retargeting a fresh process.
10. **Read-only:** popup/navigation does not acquire the input lease; Take control remains the existing explicit banner action.
11. **Connection limits:** a closed/background browser is represented honestly; no claimed OS foreground or human acknowledgment.
12. **Automation controls:** Add/Edit/Save/Cancel/On/Off/Delete affect only the selected rule; Up/Down persists order; Stop processing applies only after an accepted action on that event. All three action types retain their source/destination semantics.
13. **Deterministic rules:** contains/does-not-contain and other compatible operators, nested ALL/ANY and exceptions evaluate one complete record using TRUE/FALSE/UNKNOWN. Missing/truncated fields never create absence matches. Effects-free tests, explicit simulation, new-occurrence deduplication and legacy logical-line/case migration satisfy A-49–A-52.
14. **Program jobs:** separate job status/log artifacts report actual exit/cancel/timeout/unknown results; no commands are typed into the agent.
15. **Manual input:** native drafts are preserved through view changes/takeover; no host editor or draft-discard UI appears.
16. **Accessibility:** bottom selector, artifact tabs, dividers, popup dismissal and native-terminal navigation remain keyboard reachable.
17. **Save/restore:** save all open tabs, native identity/cwd evidence and view state; live reattach or exact cold resume produces no duplicate agents.
18. **Partial restoration:** missing native history/cwd/artifacts remains named and explicit; Start fresh is separate, and saved commands/prompts/notices are not replayed.

## 12. Mockup limitations and validation status

The 24-scenario gallery is a self-contained HTML/CSS/JavaScript design artifact with embedded fixture data and no network calls. It models ownership, selection, resizing, revision choice, notification disposition, queue eligibility, grouped rule evaluation/ordering and several lifecycle states. The small pure state model is also exposed for local invariant checks.

It does not embed wterm, start PTYs, parse real provider events, run Jev, render actual PDFs, or implement backend authorization. The terminal text and input area are representative. The diagram and image specimens are embedded SVG; the PDF specimen is an explicitly labelled page-layout representation. None is a screenshot of an executing agent.

Run `node evidence/validate-mockups.cjs` from the package root to reproduce the JavaScript syntax, pure-model, resource, and structural checks. The validator reads only the supplied mockup files. It also inventories resources inside the historical export rather than assuming that exporter output is fully offline.

The delivered validation record must distinguish JavaScript syntax and model-invariant checks from browser interaction, rendering, accessibility, native CLI, and transport testing. Do not claim those latter categories passed unless they were executed. The acceptance scenarios above remain implementation gates even where the visual design is illustrated.


---

<a id="transport"></a>

## Package part: Terminal transport annex

Source document: `annexes/terminal-transport.md`.

# Terminal transport and session lifetime

**Status:** normative implementation annex, version 1.5, 2026-12-05. **Research checked:** 2026-12-04. All numeric defaults below are proposed, configurable starting values; they have not been established by performance measurements.

## 1. Boundary and invariants

This annex specifies a local TypeScript/Node daemon that directly owns pseudoterminals and agent processes. The browser uses wterm with its Ghostty core. The daemon also maintains a headless Ghostty instance per running session. There is no tmux dependency, subprocess, protocol, or recovery assumption.

The product unit remains **one terminal paired with its own resizable right panel**. The right panel contains agent/service information: progress, status, service health and program jobs. The session selector sits at the bottom and highlights sessions needing attention. Artifact tabs sit directly above their owning terminal; selecting an artifact immediately opens a full-viewport reader covering both the terminal and right panel. Every terminal subscription, activity event, artifact selection, attention notice and program-job relationship carries the owning `sessionId`. Opening the reader, collapsing a panel or changing the selected session changes presentation, never process lifetime.

The implementation MUST preserve these invariants:

1. Closing a browser tab does not stop its agent or close its PTY.
2. Exactly one daemon terminal engine generates terminal protocol replies for a session.
3. PTY output, terminal resize, and semantic terminal configuration have one explicit order.
4. A browser applies every terminal event exactly once and consecutively within one stream epoch, or declares itself unsynchronized.
5. At most one browser view owns user input and resize authority per session. Automated prompt actions share the same input arbiter.
6. A terminal-input acknowledgment does not establish agent acceptance, command execution, or turn completion.
7. Recovery never silently substitutes a new agent process or a partial terminal reconstruction.
8. Browser rendering, artifact previews, and Jev classification cannot stop PTY draining merely because they are slow or absent.

The core/headless API is documented by [wterm Core / Advanced](https://wterm.dev/core), accessed 2026-12-04. Ghostty exposes cell, cursor, mode, and history information through the common core interface; see [Ghostty Core](https://wterm.dev/ghostty) and [API Reference](https://wterm.dev/api-reference), accessed 2026-12-04. The wire protocol and adapters specified here are application code, not built-in wterm features.

## 2. Identity and lifecycle

`sessionId` is the stable product session owning the terminal/panel pair. `generation` is an integer increased for every attempted replacement of that session's agent process. It is never reused. `streamEpoch` is a random UUID assigned to the terminal engine for that generation. The main specification's terminal `epoch` means this `streamEpoch`. `outputSeq` counts **all ordered terminal events**, including resize and theme events; it is not a byte offset. JSON represents sequence numbers as canonical unsigned decimal strings to avoid JavaScript integer precision loss.

`daemonEpoch` is a fresh UUID for each daemon start. `clientId` identifies a browser application instance; `viewId` identifies a particular terminal view. Neither grants authority. `attachmentId` identifies one authenticated WebSocket attachment and fences callbacks from replaced sockets.

```ts
type Seq = string; // /^(0|[1-9][0-9]*)$/, unsigned 64-bit range
type SessionKey = {
  sessionId: string;
  generation: number;
  streamEpoch: string;
};
type RunState =
  | "created" | "starting" | "running" | "stopping"
  | "exited" | "launch_failed" | "interrupted" | "archived";
type ViewState =
  | "detached" | "attaching" | "replaying" | "live"
  | "recovering" | "gap" | "closed";
```

Run state and view state are independent. An agent can be `running` while every view is detached or unable to recover. `live` means synchronized; catching up is `recovering`, and unavailable recovery is `gap`. Agent states such as “working” and “waiting for a question” belong to the observation/dispatch layer; a quiet PTY does not establish either state.

Creation allocates identity and the headless core before starting the configured executable with an argument array and explicit working directory. The baseline launches the agent directly. A shell profile, when deliberately selected, is a different session kind; automatic agent prompts MUST NOT be sent after an agent has exited into a shell. Spawn failure retains the generation and reports `launch_failed`.

Observed process exit or PTY closure immediately invalidates leases and pending input. Process exit and output EOF are separate facts: continue parsing final output, then publish the ordered exit event after output finalization. A forced drain timeout or I/O failure sets `outputComplete=false`, disables complete cold replay, and labels the retained stream incomplete. Never report EOF merely because a binding emitted its exit callback. A late callback from another generation is discarded. “Close view,” “Stop agent,” and “Delete session” are distinct commands. Stop targets the recorded process/job group and allows a proposed five-second graceful shutdown. Force termination requires the operation's explicit force choice or configured shutdown policy; elapsed time alone does not invent authorization. Normal exit does not retry that process automatically. Explicit saved-workspace startup restoration under RESTORE-03/04 may resume the exact native conversation in a new generation; it never resurrects the old PTY or replays commands.

## 3. PTY provider and byte contract

The provider boundary is deliberately small:

```ts
interface PtyHandle {
  onBytes(fn: (bytes: Uint8Array) => void): Unsubscribe;
  onProcessExit(fn: (exit: { code?: number; signal?: string }) => void): Unsubscribe;
  onOutputEnd(fn: (end: {
    reason: "eof" | "drain_timeout" | "io_error";
    outputComplete: boolean;
  }) => void): Unsubscribe;
  resize(size: TerminalSize): void;
  admitWrite(id: string, bytes: Uint8Array):
    { status: "ADMITTED" } | { status: "REJECTED"; reason: string };
  onWriteStatus(fn: (s: WriteStatus) => void): Unsubscribe;
  pendingWriteBytes(): number;
  pauseRead(): void;
  resumeRead(): void;
  stop(policy: { graceMs: number; forceAfterGrace: boolean }):
    Promise<{ outcome: "exited" | "still_running" }>;
}
type Unsubscribe = () => void;
type WriteStatus = {
  inputId: string;
  status: "WRITTEN" | "OUTCOME_UNKNOWN";
  reason?: string;
};
```

These are application adapter signatures. `ADMITTED` means the bounded provider accepted responsibility for a write. A provider may later report `WRITTEN` when all bytes have reached the OS transport, or `OUTCOME_UNKNOWN` after partial/uncertain delivery. Neither means that the application consumed or understood them.

Output MUST remain bytes through provider, log, binary WebSocket payload, and `GhosttyCore.writeRaw`. Never decode each chunk to a string and re-encode it. UTF-8 characters, escape sequences, and binary terminal payloads can cross callback boundaries. Classifier text is derived from parsed cells separately. Human text is UTF-8 encoded once; raw mouse/input bytes remain raw.

For a node-pty reference adapter, Unix supports `encoding: null`. Current public typings still describe `onData` as a string callback, so the wrapper needs a runtime Buffer check and a narrow corrected type. Current Windows output handling sets UTF-8 decoding on the socket; a byte-preserving Windows adapter must remove that decoding in a pinned binding patch and return buffers. It must not claim Unix raw-byte behavior automatically. Sources: [node-pty typings](https://github.com/microsoft/node-pty/blob/main/typings/node-pty.d.ts), [Unix implementation](https://github.com/microsoft/node-pty/blob/main/src/unixTerminal.ts), and [Windows PTY agent](https://github.com/microsoft/node-pty/blob/main/src/windowsPtyAgent.ts), accessed 2026-12-04.

The current node-pty `write()` returns `void` and internally queues Unix writes. The adapter therefore needs explicit pending-byte accounting and drain/error instrumentation in its pinned binding. Releasing the application's input budget merely because `write()` returned is insufficient. This patch and its platform tests are implementation prerequisites. Disable node-pty's optional XON/XOFF interception; flow control is an internal provider operation, not a magic user-input string.

The cited Unix implementation also delays its public exit event until socket close and can force that close on a timeout. Provider instrumentation must expose process-exit observation separately and identify natural EOF versus forced closure. A proposed five-second final-output drain deadline is configurable; expiry reports truncation, not successful complete drainage.

## 4. Authoritative terminal engine and browser adapter

The daemon parses each output event into its headless Ghostty instance before publishing that event. It drains core replies through the session write arbiter, including the core's intermediate `afterChunk` callback so one large write cannot retain an unbounded reply batch. Browser-independent detection reads the daemon's active cell grid, cursor, input modes, and screen revision; it never strips ANSI from accumulated output to guess the screen.

The installed JS package versions, Ghostty WASM SHA-256, immutable initial terminal configuration, and adapter protocol version form `coreIdentity`. Hash a canonical encoding with an explicit version/domain tag, excluding the descriptor's own `coreIdentity` field. Later ordered resizes/themes do not change this identity. Server and browser MUST use the same identity for replay. The inspected Ghostty loader uses `fetch()` and resolves its default WASM URL relative to `import.meta.url`. The Node implementation MUST supply an explicit absolute URL for a daemon-served, package-pinned WASM asset, or implement a tested loader accepting local bytes. An unbundled default `file:` URL is not assumed to work. See [Ghostty WASM bindings](https://github.com/vercel-labs/wterm/blob/main/packages/@wterm/ghostty/src/wasm-bindings.ts), accessed 2026-12-04.

### Required origin-aware wterm adapter

Current WTerm delivers user input and generated core replies through `onData`, and directly generates window/cell pixel replies for CSI `14t` and `16t`. Consequently, overriding only `getResponse()` is incomplete. See [WTerm source](https://github.com/vercel-labs/wterm/blob/main/packages/@wterm/dom/src/wterm.ts), accessed 2026-12-04.

Implement a small pinned patch with separate callbacks:

```ts
interface TerminalHostCallbacks {
  onUserInput(bytes: Uint8Array): void;
  onProtocolReply(bytes: Uint8Array): void;
  onTerminalEffect(effect: TerminalEffect): void;
}
type TerminalEffect =
  | { kind: "title"; text: string }
  | { kind: "bell"; count: number }
  | { kind: "clipboard-request"; text: string }
  | { kind: "shell-metadata"; value: unknown };
```

Route keyboard, paste, mouse and focus reports to `onUserInput`; route core answers and WTerm-generated geometry answers to `onProtocolReply`. The browser always drains and discards protocol replies. It never forwards them to the PTY. Do not classify origins by matching reply-looking strings: identical bytes can be legitimate pasted input.

The daemon supplies the equivalent geometry-query parser, carrying escape-parser state across chunks and ignoring query-looking text inside unrelated control-string payloads. It answers from the last accepted canonical cell/pixel geometry, including while detached. This parser is shared or ported from the pinned WTerm implementation, with explicit coverage for its supported sequences. Host/theme changes that can produce reports are processed by the same daemon engine.

Replay updates terminal state and renderer metadata but suppresses external effects: replies, clipboard requests, audible bells, notifications and automatic link opening. Suppression covers both the archived interval and buffered continuation until the matching synchronization boundary, including same-page recovery. The daemon already handled protocol replies when it first parsed the output. Live clipboard requests are surfaced as application UI decisions, not performed by replay. The browser's generated title and shell metadata may update local presentation; authoritative session identity and agent status continue to come from the daemon.

Terminal images default to disabled in this baseline (`imageStorageLimit: 0`); image artifacts open from the artifact tabs in the full-viewport reader. Enabling terminal graphics later requires a separately validated replay/resource profile.

## 5. Event order and dimensions

Each session has one serialized actor for PTY-byte callbacks, accepted resize/configuration changes, exit, and input arbitration. An event receives the next `outputSeq` when applied to the authoritative terminal model. The same event is appended to recovery storage and sent to subscribers in that order.

```ts
type TerminalSize = {
  cols: number; rows: number;
  pixelWidth: number; pixelHeight: number;
  cellWidth: number; cellHeight: number;
};
type ThemeColors = {
  foreground: number; background: number; cursor: number;
  palette: number[]; // exactly 16 integers, each 0..0xffffff
};
type InitialTerminalConfiguration = {
  coreIdentity: string;
  size: TerminalSize;
  theme: ThemeColors;
  scrollbackLines: number;
  imageStorageLimit: 0;
  capabilityProfile: string; // versioned, fixed per stream
};
type OrderedControl = SessionKey & {
  outputSeq: Seq;
} & (
  | { type: "terminal.resize"; size: TerminalSize; resizeId?: string }
  | { type: "terminal.theme"; theme: ThemeColors }
  | { type: "terminal.exit"; code?: number; signal?: string;
      outputComplete: boolean; drainReason: "eof" | "drain_timeout" | "io_error" }
);
```

Initial dimensions, palette, theme, scrollback budget, capability profile and core identity are an immutable initialization descriptor at position `0`; ordered events start at `1`. Every subsequent semantic change is logged. Painting preferences that do not affect the core are local UI state.

The writable view measures its **terminal area after subtracting its paired inspector width**, then requests a resize with the complete `TerminalSize`. It does not optimistically resize its parser. On acceptance, the daemon applies the PTY/core resize in the serialized actor and publishes `terminal.resize`, including the accepted request's `resizeId`; every client applies that event at its recorded position. There is no second sequenced resize acknowledgment. Local `autoResize` is disabled; a layout observer sends requests instead. Read-only views retain canonical dimensions and scroll or fit their visual container. Hidden or zero-sized elements never send a zero resize.

While the full-viewport artifact reader is open, the covered terminal remains mounted and continues parsing ordered output and acknowledging consumption. Preserve its last accepted geometry; reader dimensions are not terminal dimensions. The reader owns keyboard focus, and its keystrokes do not reach the covered terminal. Closing it reveals the same terminal instance and session-bound right panel. A browser suspension or disconnect still follows the existing bounded catch-up rules; mounting a hidden terminal does not guarantee indefinite replay retention. Notices retain their source session/generation while an artifact is open.

Coalesce resize requests for a proposed 50 ms, retaining the latest size. Validate integer dimensions, proposed maximum 1024 columns by 512 rows, and finite bounded pixel geometry. If provider/core resize fails, publish a transport error and disable writing until reconciled; do not announce a size that only one side applied. Defaults before a measurable owning view exists are 120 columns, 36 rows, and synthetic 8-by-16 pixel cells. These defaults are declared geometry, not measured browser dimensions.

## 6. Wire protocol

Use one authenticated WebSocket per attached terminal view. The application validates Origin/Host and authenticates the connection before accepting a session key. Terminal transport does not authorize paths or sessions by UUID secrecy. JSON control envelopes carry `v: 1`, `attachmentId`, `type`, and their specified fields; the initial `attach` omits `attachmentId`, which the server assigns in `attach.accepted`. Reject unknown versions, malformed decimal sequences and oversized messages before allocating their declared payloads.

PTY output is a binary message with this fixed big-endian header:

| Offset | Size | Meaning |
|---|---:|---|
| 0 | 4 bytes | ASCII `WTR1` |
| 4 | 1 byte | Version, `1` |
| 5 | 1 byte | Kind, `1` for PTY output |
| 6 | 2 bytes | Reserved, must be zero |
| 8 | 8 bytes | `outputSeq`, unsigned integer |
| 16 | 4 bytes | Payload byte length |
| 20 | declared length | Exact PTY bytes |

The socket is bound to one `attachmentId` and `SessionKey`; binary packets inherit them. A replaced socket cannot mutate the active view. The maximum output payload is 64 KiB. Splitting a larger callback creates consecutive output events without changing bytes. JSON resize/theme/exit events share the same sequence as binary output. WebSocket arrival order is the event order; application code MUST NOT process independent event handlers concurrently.

Representative control payloads, excluding the common envelope:

```ts
type Attach = SessionKey & {
  type: "attach";
  clientId: string; viewId: string;
  mode: "resume" | "fresh";
  coreIdentity: string;
  lastAppliedSeq?: Seq;
  rendererInstanceId: string;
};
type AttachAccepted = SessionKey & {
  type: "attach.accepted";
  daemonEpoch: string;
  firstSeq: Seq; throughSeq: Seq;
  initial: InitialTerminalConfiguration;
};
type Parsed = { type: "parsed"; throughSeq: Seq };
type ReplayEnd = { type: "replay.end"; throughSeq: Seq };
type SyncPoint = { type: "sync.point"; throughSeq: Seq };
type SyncAck = { type: "sync.ack"; throughSeq: Seq };
type RecoveryUnavailable = {
  type: "recovery.unavailable";
  reason: "EPOCH_MISMATCH" | "CORE_MISMATCH" | "OUTPUT_GAP"
    | "PREFIX_UNAVAILABLE" | "REPLAY_OVERRUN" | "LOG_INVALID";
  agentStillRunning: boolean;
};
```

`rendererInstanceId` is required for both modes and exists only while that initialized emulator remains in memory. A page reload cannot reconstruct it from sessionStorage and claim resume. Consumption acknowledgment occurs after parsing, not after network receipt or painting. The synchronous Ghostty adapter applies events directly; a future worker adapter must acknowledge actual parse completion.

Per attachment, track `lastSentSeq`, `lastAckedSeq`, and encoded lengths of unacknowledged events. A `parsed` ACK must be monotonic and no greater than `lastSentSeq`; duplicate ACKs release no further credit. Count headers and JSON events toward credit. Resume may report a parsed position beyond the last received ACK, but never beyond that renderer's recorded sent boundary. Retain up to a proposed 64 detached-renderer records per session for 24 hours; eviction permits only fresh attachment. This bounds metadata without changing process lifetime.

## 7. Exact attachment and replay boundary

For **same-page resume**, retain the initialized core and its last applied sequence. The daemon verifies the exact generation, epoch and core identity, then requires the complete missing interval to remain in the output ring. It never reinitializes the retained core or replays earlier events into it.

Attaching a replacement socket for the same view atomically fences the previous attachment, revokes its writer lease and cancels its unadmitted uploads. It cannot continue accepting input after replacement.

For **fresh attachment**, instantiate the specified core at descriptor position `0`. Recovery requires every event from `1` through an archived contiguous boundary `H`. A saved text screen is insufficient: parser state, alternate screen, modes, history, palette and partial sequences matter. The inspected Ghostty adapter has no general export/import operation; this design does not invent one. See [Ghostty core implementation](https://github.com/vercel-labs/wterm/blob/main/packages/@wterm/ghostty/src/ghostty-core.ts), accessed 2026-12-04.

```text
attach(request), serialized with session events:
    validate identity, authorization and coreIdentity
    if fresh, require coldReplayAvailable and a verified initialization descriptor
    register attachment in attaching state, buffering live continuation
    H = current outputSeq                  # resume
        or committed complete-prefix end  # fresh
    require requested replay interval exists
    require every event after H is still obtainable from bounded ring
    reserve replay reader; send attach.accepted(firstSeq, H, initial)

replay worker:
    send ordered interval firstSeq..H under subscriber credit
    send replay.end(H)
    send subsequent events consecutively from H+1
    when caught up, session actor appends sync.point(C) to this socket queue

browser:
    require each event.seq == lastAppliedSeq + 1
    apply bytes/resize/theme/exit; update lastAppliedSeq
    acknowledge parsed boundaries
    on sync.point(C), require lastAppliedSeq == C; send sync.ack(C)

daemon:
    on matching sync.ack, mark attachment live
    permit writer-lease acquisition
```

Registration before reading the boundary prevents a gap between replay and live subscription. The bounded ring remains the live continuation source while disk replay runs; readers do not pin unlimited RAM. If the required range is evicted, abort that attachment with `REPLAY_OVERRUN`. Never pause the agent to let a browser catch up. No input or resize lease is available while replaying. Later input can additionally require an observation/request revision; synchronization alone does not prove that a prompt remains current.

For fresh attachment, `committed` means all records through H, including checksums, have finished file writes in order; it does not promise fsync durability. Pin the archive against deletion while reading. Register the ring continuation atomically with choosing H. An empty interval is valid when H is zero. On failure, unregister the subscriber and release the reader; `sync.ack` must match the one outstanding sync point and attachment. No replay acknowledgment advances archive retention.

The wterm local example also uses complete-prefix replay and reports failure when retained records are inadequate; its generic WebSocket transport alone supplies neither recovery nor delivery acknowledgments. See [Configuration: local workspace recovery](https://wterm.dev/configuration) and [WebSocketTransport reference](https://wterm.dev/api-reference), accessed 2026-12-04. This application uses its own daemon lifetime and storage limits.

## 8. Storage, bounds and failure behavior

| Resource | Proposed default | Behavior at limit |
|---|---:|---|
| JSON control frame | 256 KiB | Reject oversized frame |
| Binary output payload | 64 KiB | Split before sequencing |
| Input action, decoded | 256 KiB | Reject whole action before admission |
| Pending provider writes | 512 KiB/session | Reject/defer new actions before writes |
| Output ring | 8 MiB/session | Evict oldest complete event; lagging view loses recovery |
| Complete replay log | 512 MiB/session | Mark fresh replay unavailable when next event cannot be recorded |
| Aggregate replay storage | 4 GiB/workspace | Stop admitting further archive writes; report affected sessions |
| Subscriber in-flight output | 512 KiB/view | Await parsed acknowledgment for that subscriber only |
| Archive write queue | 8 MiB/session | Disable complete replay if archive cannot keep up |
| Headless history | 2,000 lines/session | Core discards oldest history according to its budget |
| Detached process lifetime | Unlimited | Ends only on exit, explicit stop, or daemon termination |

Large input uses a bounded `input.begin` envelope followed by raw binary upload frames on that attachment; each upload frame is at most 64 KiB. Client-to-server binary frames belong to its sole open upload and have no output-event header. Unsolicited frames, excess bytes and a second simultaneous upload are rejected. The daemon verifies declared length and SHA-256, then rechecks the lease, generation and dispatch predicates before admission. No partial upload reaches the PTY. Uploads expire after a proposed ten seconds. This avoids base64 expansion exceeding the control-frame limit.

The replay archive is a local append-only binary file containing initialization, ordered events and per-record length/checksum. Reserve workspace disk quota before enqueueing each record, counting files and reserved writes across sessions. Metadata and input-action ledger may use the application's local SQLite database. No external database is required. Persist logs with user-only permissions; they can contain echoed secrets. Store raw submitted input only when explicitly required by a separate audit setting.

An archive cap or write failure never causes a synthetic terminal reset. Mark `coldReplayAvailable=false` immediately, retain already synchronized clients and the live headless engine, and continue the bounded ring. Existing prefix data can remain an incomplete historical log; it must not be advertised as sufficient for fresh attachment. Automatic retention deletes only expired, exited-session archives with no reader; active-session data is not silently sacrificed to restore another session. A proposed seven-day exited-session retention may be changed by the user.

The right panel remains usable when terminal replay is unavailable: show current progress/status, service health and program jobs and the explicit recovery state. Artifact tabs and the full-viewport reader remain available while artifact storage is healthy. Preserve the running process. The UI may offer an explicit stop/restart operation; it must not suggest that reconnecting alone can repair a missing prefix.

## 9. Input ownership, acknowledgments and prompt dispatch

A writer lease contains an opaque token, a holder (`viewId` or dispatcher `actionId`), monotonically increasing `writerEpoch`, and expiry. Proposed lease duration is 30 seconds, renewed every ten seconds. Revocation or takeover increases `writerEpoch`; already queued stale actions are rejected before provider admission. Writer disconnect revokes its lease. Ownership transfer waits for previously admitted user-input packets to drain; uncertain delivery blocks automation until reconciled. Dispatcher leases preserve dimensions; only a controlling view can request resize. Detached sessions retain their last dimensions.

Manual native input and automatic prompt dispatch all enter one arbiter. A human draft reservation belongs to a `viewId`, with `clientId` as provenance; it prevents automation from appending to or erasing partial user input. It survives lease expiry and disconnect until submission/cancellation is observed in the agent's native editor or validated reconciliation proves the composer clear. Taking control preserves the existing draft and reservation by default; draft cancellation remains an operation of the native editor. Automated dispatch requires the agent adapter's current state predicate and generation/request checks, including its explicit paste/submit behavior. Terminal protocol replies bypass the user lease but use the same bounded native write queue; they cannot interleave inside an admitted paste packet.

Reserve a proposed 64 KiB of the 512 KiB native-write budget for terminal replies; user-like admissions may occupy at most 448 KiB. Bound parser steps/reply batches against that reserve in the pinned adapter. A full reply queue invokes terminal-runtime backpressure; an oversized generated reply is an explicit runtime fault. Never silently discard a reply or permit unbounded allocation. Browser, archive and classifier pressure cannot trigger this path.

`inputEpoch` is a daemon-owned safe integer scoped to the generation. Under the session actor, validate its expected value, then advance it before every user-like delivery attempt, including automatic prompts and ordinary user keystrokes entered in native question/approval UIs. Manual draft changes/resolution also advance it once per accepted change; lease changes alone, rejected stale input, terminal replies and redraws do not. Ownership is independently fenced by `writerEpoch`. Publish the resulting value. Browser guesses are not authority, and duplicate input IDs do not advance it again. These invalidations prevent a delayed classifier/action from acting on the editor state preceding a different delivery.

```ts
type InputBegin = SessionKey & {
  type: "input.begin";
  inputId: string; inputSeq: Seq; writerEpoch: Seq; leaseToken: string;
  source: "human" | "automation";
  byteLength: number; sha256: string;
  expectedInputEpoch: number;
  expectedObservationRevision?: number;
  actionId?: string;
  deliveryAttemptId?: string;
  stepId?: string;
};
type InputStatus = {
  type: "input.status"; inputId: string;
  status: "REJECTED" | "ADMITTED" | "WRITTEN" | "OUTCOME_UNKNOWN";
  resultingInputEpoch: number;
  currentInputEpoch: number;
  reason?: string;
};
type InputStatusGet = SessionKey & {
  type: "input.status.get"; inputId: string;
};
type InputStatusUnknown = {
  type: "input.status.unknown"; inputId: string;
  reason: "STATUS_EXPIRED" | "NO_RECORD";
};
```

`source` is validated against the authenticated caller/dispatch record; a browser cannot assert automation authority through this field. Dispatcher steps require their durable `actionId → deliveryAttemptId → stepId → inputId` association. There is no host question-response action. Notify-terminal actions perform presentation/navigation only and never enter this input path. Revalidate all these guards after upload, inside the actor immediately before admission. `resultingInputEpoch` is recorded at that input attempt's decision; `currentInputEpoch` is the generation's authoritative value when the response is emitted. Never rewind local state to an old attempt's epoch.

A delivery attempt is an immutable, bounded plan of at most eight ordered steps. A PTY step is one byte packet with its own input ID, digest, pre-effect intent and outcome; a native step has its native operation identity instead. Thus an adapter may stage a literal paste, wait for validated editor-staged evidence, recheck context, then submit in a second step. Never combine paste and Enter merely to fit one input ID. Require each predecessor's specified outcome and the current input epoch before the next step. Keep the writer reservation across this plan. Takeover, context change or uncertainty cancels unsent steps, preserves any staged editor text, and holds the action as `delivery_uncertain` with exact step evidence. A reconnect cannot allocate another attempt or automatically resume at Enter; a reviewed successor is a new action.

Status lookup requires authenticated scope but no writer lease or live renderer. Expose the same read-only result through `GET /v1/sessions/{sessionId}/generations/{generation}/inputs/{inputId}`. This route works when no terminal attachment can be established, after daemon restart, and during `gap`; it cannot admit or retry input.

**Responsive human input:** after acknowledged lease/draft establishment provides an authoritative `inputEpoch` baseline, a view may pipeline consecutive small human packets, predicting one epoch increment per packet. Proposed bounds are eight outstanding packets and 64 KiB total; one upload is open at a time, but its successor need not await the preceding receipt. The daemon validates and processes them in `inputSeq` order. Automated prompt plans have only one pending step and follow their required predecessor evidence. A large human paste waits for the small-packet pipeline to settle before its whole-action upload. Accepted predictions permit normal fast typing without one acknowledgment round trip per keystroke.

Any rejection, out-of-pipeline draft mutation or ownership change, sequence mismatch, or lost connection stops further pipelining. Fence that writer epoch, cancel its unadmitted packets, wait for admitted writes' drain/outcome, and reconcile outstanding IDs before establishing a new baseline/lease. Later predicted packets cannot skip a failed predecessor. Report rejected unsent input; never replay uncertain key packets. Lease/draft responses include the current epoch. Bounded preparation awaiting durable storage must not hold up essential output processing; re-enter the actor and revalidate before the native effect.

`inputSeq` increases consecutively within a writer epoch, starting at one; `inputId` is the canonical string `generation:writerEpoch:inputSeq`, scoped by session. Reject sequence gaps. The server records that identity, digest and state before attempting delivery. Repeated IDs with the same digest return the recorded status; a different digest is rejected. A proposed 16,384-entry per-session ledger bounds metadata. Retain the consumed-sequence high-water mark and eviction floor; a sequence below the floor receives `STATUS_EXPIRED` without another write. Old writer epochs are fenced regardless of ledger retention. Ledger lookup across a daemon restart can report historical status but never retries a write. A rejected, fully uploaded sequence is also consumed; retrying a changed action requires a new sequence.

Before invoking the binding, persist an internal `ATTEMPTING` state. A crash with that state outstanding becomes `OUTCOME_UNKNOWN`. Status queries cannot turn unknown delivery into a retry authorization. A fresh sequence must come from a newly validated human operation or the next authorized step of an immutable delivery plan. An uninterrupted daemon-owned plan may continue while browsers are detached; reconnecting never creates or resumes an uncertain attempt.

The 256 KiB input limit includes the prepared packet's bracketed-paste markers and submit/control bytes. Validate that final size during preparation; the adapter's effective text allowance may be slightly smaller. Never split a semantic automatic step into separately retryable packets to evade the limit.

If durable intent cannot be recorded, reject new user-like input before its first effect, including manual input through this ledger. Continue essential terminal replies and output handling where possible. The separate explicit emergency-stop control remains available; do not silently weaken the delivery contract during a storage failure.

`ADMITTED` acknowledges bounded adapter admission. `WRITTEN`, if implemented by the provider, acknowledges completed OS writes. Agent acceptance is a distinct higher-level observation, preferably a native event. Terminal echo alone is insufficient. Disconnecting before acknowledgment leaves the client uncertain: query `input.status`; do not automatically replay raw bytes or press Enter again. A native partial failure records `OUTCOME_UNKNOWN`, disables automatic continuation of that action, and presents the live terminal when available.

## 10. Backpressure, observers and daemon restart

Every PTY callback feeds the authoritative core and ring independently of WebSocket subscribers. Jev receives coalesced latest-state snapshots; it may skip intermediate classifications. Artifact indexing and previews have their own bounded queues. A slow subscriber loses credit, then detaches on ring overrun; it cannot retain unlimited output or pause the process.

The essential PTY/core ingestion path has a separate proposed 8 MiB queue, with high/low watermarks of 4 MiB/1 MiB. If the host itself cannot parse output fast enough, bounded provider read backpressure is permitted to preserve bytes. This can eventually block the child at the OS buffer and must be reported as terminal-runtime overload. It MUST NOT be triggered by browser rendering, replay, archive writes, artifact work or Jev. Parser failure disables automatic input and reports an unusable terminal model; silently dropping bytes and continuing classification is forbidden.

The daemon is the PTY owner. Version 1 does not promise process/PTY survival after its crash or restart. On startup, generate a new `daemonEpoch`; mark formerly live generations `interrupted`; invalidate all leases and attachments. Residual orphan evidence is a separate flag, not a lifecycle that implies reconnection. Do not adopt a PID merely because it exists: PID reuse is possible, and the PTY handle was lost. Replaying a historical archive does not revive its process. Any retry/resume starts a new generation through the agent's documented resume mechanism and requires explicit identification in the UI. Shutdown stops owned jobs deliberately; unexpected orphan cleanup requires recorded ownership evidence and platform-specific handling.

## 11. Acceptance tests and fault cases

These tests exercise transport guarantees, not source-code structure. Use deterministic fixture executables and recorded byte streams; live paid agents are unnecessary for this annex's gate.

| ID | Stimulus | Required result |
|---|---|---|
| TT-01 | Close every browser while fixture emits output, waits, then emits again | Same process/generation remains; headless state and ring advance |
| TT-02 | Split UTF-8, CSI, OSC and invalid-byte fixtures at every byte boundary | Logged/wire bytes concatenate exactly; chunking does not change parsed result |
| TT-03 | Two viewers receive cursor, device, theme, CSI 14t/16t queries | One daemon answer per supported query; zero browser answers reach PTY |
| TT-04 | Replay output containing bells, clipboard requests and queries, including buffered continuation | Correct screen; no historical external effects or PTY writes through the synchronization boundary |
| TT-05 | Disconnect after parsed event N, preserve page, reconnect | Apply N+1 onward once; final grid/modes match uninterrupted reference |
| TT-06 | Reload after output and multiple inspector-driven resizes/theme changes | Full-prefix replay reaches matching cells, modes, cursor, dimensions and history |
| TT-07 | Race output with attach registration/sync acknowledgment; lose a parsed ACK | No missing/duplicate event at H/C boundaries; valid same-page applied position survives lost ACK; stale sockets ignored |
| TT-08 | Exceed ring while a viewer is suspended; separately exhaust archive cap | Explicit recovery failure; active agent and already synchronized views continue |
| TT-09 | Reorder/omit/corrupt events; duplicate ACK or acknowledge unsent sequence | Invalid stream becomes unsynchronized; ACK cannot mint credit or advance beyond last sent; no input until recovery |
| TT-10 | Type faster than ACK arrival; two tabs resize/type; transfer lease with predicted packets delayed | Consecutive human pipeline succeeds without stale-epoch loss; only current writer succeeds; stale writes/resizes are rejected |
| TT-11 | Lose input ACK, resend ID, change its payload, then replay after ledger eviction | No duplicate write; changed digest rejected; evicted sequence reports STATUS_EXPIRED |
| TT-12 | Provider admits partial native write, then errors/exits; delay final output or force drain timeout | Input outcome unknown without retry; final bytes precede exit event; forced closure marks incomplete output and never claims complete replay |
| TT-13 | Flood browser, archive and Jev queues independently | Bounded resources; none controls essential PTY ingestion |
| TT-14 | Stall fixture's stdin; saturate provider input, then emit terminal queries | Pending-byte cap and reply reserve hold; whole new actions rejected before admission; replies are bounded without silent loss |
| TT-15 | Crash/restart daemon; reuse a formerly recorded OS PID | Old generation interrupted; no adoption, automatic replayed input or false reconnect |
| TT-16 | Replace core/WASM version; attempt old-page reconnect | CORE_MISMATCH; fresh replay only with matching recorded identity |
| TT-17 | Exit/change inputEpoch before dispatch; interrupt a staged two-step prompt before submit | No shell/human-draft injection; stale action blocked; staged text preserved and no automatic Enter/retry |
| TT-18 | Open/close an artifact reader, switch session, collapse inspector and drag divider | Reader covers terminal and panel; covered terminal stays mounted/parsing; no zero resize; session ownership remains fixed and only owner resizes |

Run byte, reply-origin, partial-write and lifecycle cases on every supported PTY platform. Run paired-renderer/replay cases in supported browsers. Gate release on the origin-aware WTerm patch and provider-bounds tests; those are correctness dependencies, not optional UI refinements.


---

<a id="adapters"></a>

## Package part: Agent adapters and automation annex

Source document: `annexes/agent-adapters-and-automation.md`.

# Agent adapters, interaction detection, and prompt automation

**Status:** normative implementation annex, version 1.5, 2026-12-05; baseline vendor evidence checked 2026-12-04; native launch/resume references refreshed 2026-12-05.  
**Applies to:** the browser session workspace, its TypeScript reference daemon, and native Codex, Claude Code, Antigravity (`agy`), and Oh-my-pi (`omp`) terminal programs.  
**Scope:** preserve each native TUI, show owner/status metadata and source-bound attention, and execute configured keyword/workflow actions as notifications, agent prompts or separate program jobs. Contracts below are JSON contracts independent of implementation language. This annex defines behavior to implement; it does not claim that the adapters have already passed live compatibility tests.

## 1. Responsibilities and capability evidence

The daemon owns processes, PTYs, event ordering, configured actions and input arbitration. The terminal renders each native coding agent. Questions, information requests, permissions and approvals are answered only in that native terminal. The host has no subagent panel, browser answer form, approval button or native response broker.

Adapters may observe passive lifecycle/status evidence, publish artifacts, establish safe automatic-prompt input conditions and resume exact native conversations. Capabilities are recorded separately as documented, validated or unsupported for an exact provider/version/configuration. Documentation is not a live integration test. A successful render or status observation does not enable automatic prompt writes.

The current product capability keys are observeLifecycle, observePromptAcceptance, observeComposer, observeAttention, publishArtifacts, submitPrompt, interruptTurn and resumeConversation. observeAttention produces informational metadata only. There are no enabled answerApprovals, answerQuestions or observeWorkers capabilities.

Discovery records canonical executable, version/digest, adapter revision, operating system, launch mode and relevant configuration digest. Native settings changes invalidate dependent automatic-write capabilities until revalidated. They do not create a host Profiles/settings page. The local Codex executable reported 0.172.0-alpha.2; help/schema inspection was performed, but no live agent or resume round trip was run.

## 2. Adapter boundary and event contract

sessionId identifies a logical workspace terminal. Each new launch attempt reserves a fresh generation, including replacement by native conversation resume. Native conversation IDs are separate identifiers. A passive helper is bound to the launched process/generation and forwards bounded validated observations over authenticated local IPC; a browser receives metadata scoped to that session. This route does not block or answer native requests.

| Operation | Result and obligation |
|---|---|
| discover | Versioned per-capability evidence; no agent work starts. |
| bind | Map the supervised process and verified native identity to one host session/generation. |
| observe | Produce validated status/attention/artifact evidence; no guessed native control. |
| submit | Send an explicitly configured registered prompt through a validated literal/native route. |
| resume | Validate and launch the exact saved native conversation in a new generation. |
| interrupt/close | Apply supported lifecycle controls; invalidate current bindings and record uncertain effects. |

Domain events carry schemaVersion, eventId, workspaceId, sessionId, generation, canonical decimal seq, observedAt, source provenance and a closed typed payload. The daemon assigns committed event ordering after validation. State updates and event entries commit atomically; snapshot state/eventCursor come from one database boundary. Replay deduplicates eventId. Terminal outputSeq is separate. Native source IDs are retained when supported, never synthesized from names or active-tab state. Sequence numbers must not be rounded through JavaScript Number.

Current event families include session.bound, activity.changed, attention.observed, notification.created/presented/dismissed, prompt.observed, artifact.observed, job.changed and adapter.degraded. There is no browser-answer event or question-field schema. An attention observation may describe native input context but cannot become an approval or a structured answer form.

All strings, arrays and control messages are bounded. Enforce the main specification's 256 KiB control-frame limit after serialization. Larger prompt content uses an immutable content reference; larger output uses an artifact. Unknown formats or unsupported event versions fail validation without a side effect.

## 3. Provider integration boundaries

| Agent | Passive evidence / native route | Current product limit |
|---|---|---|
| Codex | Documented hooks can report lifecycle/status; exact conversation resume is native. [S1] | No blocking approval hook, browser answer dispatch or arbitrary second-client attachment. App-server is a different owned transport topology, not a passive observer of any CLI. [S2] |
| Claude Code | Documented lifecycle/tool/status hooks can supply scoped observations. [S3] | AskUserQuestion and permission answers stay in the native terminal. SDK-hosted control is a separate mode, not an automatic attachment to an arbitrary CLI. [S4] |
| Agy | Hooks/statusline can report owner/conversation state. A wrapper must preserve the user's statusline output. [S5/S6] | Missing/throttled output becomes stale/unknown; statusline summaries do not establish ready input or authorize a response. No child list is collected/displayed. |
| Oh-my-pi | A session-bound extension can observe supported lifecycle/tool events and submit configured messages when validated. [S7] | No interception of built-in questions/approvals and no host child roster. An agent-loop end does not prove task success. |

Only configured passive observation is installed. Do not create waiting hook processes for a host decision UI. Generic keyword detection works without any provider-specific request bridge. Native invocation IDs/session IDs still require authentication and generation binding; a claimed ID in arbitrary output is not provenance.

Exact saved-conversation resume is provider-specific: Codex resume with an exact ID and explicit cwd; Claude --resume with an exact ID; Agy --conversation with the full ID; Oh-my-pi --resume with a full ID/exact native history file. The versioned descriptor, saved identity/cwd provenance, durable launch mapping and resulting native identity are validated under SPEC RESTORE-01–06. Avoid continue-latest shortcuts and OMP --restore, which may continue/retry unfinished work. Source URLs and current evidence are in SOURCES S23–S26. No live resume is claimed here.

## 4. Attention notification and terminal navigation

The active interaction action is notify_terminal, labelled **Show popup and switch to terminal**. It is a single configured automation action: display a centered informational notice and select/reveal the exact triggering sourceScope. It has no separate destination, answer schema, provider response handle, approval scope or PTY bytes.

NotifyTerminalAction contains actionId, kind=notify_terminal, sourceScope, workflow origin, notification{title,text}, idempotencyKey, deadline and state. States are queued, displayed, dismissed, cancelled, expired and source_unavailable. Escape plain-text title/message and reject unsupported fields. Validate rule authority, expiry, workspace membership and source generation immediately before presentation. A missing/restarted source becomes source_unavailable; do not redirect to the new generation or another selected tab.

A connected browser preserves any reader location, reveals the source terminal and displays the notice. It does not automatically open artifacts, clear input, submit a key or take a writer lease. The user answers in the native terminal. Read-only input stays read-only until the separate existing Take control action succeeds. Dismiss changes only notice presentation, never native request state.

Persist action/notice identity before delivery; reconnect/repeated delivery deduplicates by that identity. A dismissed notice cannot reopen simply because acknowledgment was lost. New distinct live occurrences may notify again. A closed browser leaves attention queued subject to expiry; a background browser cannot guarantee OS/window foreground. Report these limits without claiming the user saw or answered anything. Turning a rule off/deleting it cancels undispatched notifications, without undoing a navigation already performed.

## 5. Artifact and owner-status association

Artifact discovery and publication remain distinct. An explicit publication, validated metadata or configured capture convention attributes an immutable artifact revision to its owning session/generation. Files are opened through allowed roots, bounded and hashed; symlinks do not widen authority. Changing a file creates a revision rather than changing existing bytes. Same-directory activity does not identify the producing agent.

Artifact tabs sit directly above the owning terminal. Clicking opens the exact revision across the viewport. The right panel contains only the owner’s observed status/progress, services and program jobs; no artifact viewer or subagent list. Native children stay in the agent's own interface. Independent terminals remain in the bottom selector. Every owner/status/job update is scoped and includes freshness when relevant; silence becomes unknown/stale rather than invented progress.

## 6. Input ownership and contexts

Track activity independently from the permitted input context:

| Input context | Meaning | Ordinary queued follow-up |
|---|---|---|
| `ready` | Validated agent composer can accept a new prompt. | Eligible after all remaining guards pass. |
| `busy` | Agent is working or input route is occupied. | Wait. Explicit supported steering is a separate action kind. |
| `question` | A live information request owns interaction. | Wait; the user answers in the native terminal. |
| `approval` | A permission request owns interaction. | Wait; never feed an ordinary prompt into it. |
| `unknown` | Evidence is insufficient, stale, contradictory, or disconnected. | Wait and expose the terminal. |
| `exited` | Supervised process ended. | Reject; never send to a residual shell. |

`ready` requires a current scope-specific proof from a validated adapter or tested terminal recognizer, plus no unresolved request, no manual draft, and no conflicting input owner. Quiet output is not readiness. A native `busy` indication can veto fallback readiness for that same session and scope; it does not invalidate an independently identified question that permits an answer while background work continues.

These dispatch contexts refine the main specification's observed interaction: `working` maps to `busy`; `initializing`, `authentication`, and `nested_ui` map to `unknown` for ordinary prompt delivery. The native terminal still handles its own interaction there; the host creates no response route. Process lifecycle and task completion remain separate dimensions.

The manual draft belongs to `viewId`, with `clientId` provenance. The daemon owns `inputEpoch`: each admitted user-like input attempt, including automation, and each explicit draft mutation/resolution advances it once. Duplicate input IDs, rejected stale input, redraws, lease renewal, and protocol replies do not. Pure writer changes are fenced by `writerEpoch`, not by an artificial inputEpoch increment. The admission result returns the authoritative epoch; transport pipelining follows the terminal annex. The daemon serializes automated writes and browser writes. A scheduled action never clears, replaces, or appends to a manual draft. When a draft cannot be inspected, assume ownership remains manual until submission/cancellation is observed in the agent's native editor or validated reconciliation proves the composer clear. Taking control preserves the existing draft and reservation by default. Do not send Ctrl-U to manufacture an empty editor.

Terminal protocol replies are a separate origin from human input. Exactly one emulator owner answers device-status and similar terminal queries. A headless/server parser and browser renderer must not both forward generated replies. The wterm transport needs a verified origin-aware split between user input and emulator responses; if its current API cannot provide that split, implement a small integration patch before enabling headless response ownership. A generic combined `onData` feed is insufficient.

## 7. Durable action queue and literal submission

Actions are immutable records targeted to one process generation:

```json
{
  "actionId": "act_01",
  "deliveryAttemptId": "dat_01",
  "sessionId": "ses_01",
  "generation": 7,
  "kind": "submit_prompt",
  "sourceScope": {"sessionId": "ses_source", "generation": 3},
  "origin": {
    "kind": "workflow",
    "ruleId": "fix-checks",
    "ruleRevision": 3,
    "ruleAuthorityEpoch": 2,
    "workflowRunId": "wrun_01",
    "rootTriggerEventId": "evt_170",
    "triggerEventId": "evt_180"
  },
  "content": {"text": "Fix the failing checks listed in the attached report.", "digest": "sha256:example"},
  "attachmentRevisionIds": ["ar_03"],
  "preconditions": {"inputContext": "ready", "expectedInputEpoch": 12},
  "idempotencyKey": "wrun_01:rule-3:evt_180:ses_01:7:attempt-1",
  "deadline": "2026-12-04T17:00:00.000Z",
  "state": "queued"
}
```

The current WorkflowAction contract is the closed union of `submit_prompt`, `run_program` and `notify_terminal`. Configured prompt submission uses the agent-input envelope; program execution uses the job runner; notification/navigation uses no input envelope. Workflow-derived actions require sourceScope independently of any prompt destination. This release has no host answer_question or answer_approval action, response schema or decision record. Native answers remain direct user input in the terminal.

Prompt-action states are `queued`, `blocked`, `prepared`, `sending`, `awaiting_receipt`, `accepted`, `delivery_uncertain`, `cancelled`, `expired`, and `failed`. Persist state before external effects. The queue deduplicates the idempotency key, but terminal transport itself does not provide exactly-once submission.

Each agent-input action has exactly one immutable `deliveryAttemptId`; program actions instead have one durable spawn attempt under AUTO-11. Its prepared delivery plan contains at most eight ordered steps, such as `stage`, `submit`, or `native_submit`. Each has a stable `stepId`; every PTY step has its own unique `inputId`. Persist the action/attempt binding and each step-to-input mapping before that step's effect. Native-call steps use an equivalent durable operation ledger. Reconnect, lease changes, and daemon recovery cannot allocate a replacement attempt for the same action. A reviewed retry is a successor action with a new attempt.

Retain one writer reservation across the complete attempt, including a wait between paste and submit. Each step declares its predecessor, required outcome, and expected input epoch. A subsequent step uses the preceding step's daemon-reported `resultingInputEpoch`; it does not reuse the pre-paste epoch. Initial staging requires an empty unowned composer. Submission instead verifies this attempt's expected staged content and current compatible editor context, not an empty composer. Native one-step submission bypasses staging only through its separately validated contract.

```text
dispatchOrdinaryPrompt(action):
  require action.kind == submit_prompt
  prepare bounded immutable step plan without writing
  in serialized session owner:
    verify generation, capability, deadline and immutable payload
    if workflow-derived: recheck rule authority and run budget
    require compatible context, no incompatible request and no manual draft
    reserve writer; persist attempt/step mappings and prepared
  for step in ordered plan:
    in serialized session owner:
      require predecessor outcome and applicable staged-content predicate
      revalidate route, generation, rule authority and current inputEpoch
      persist action sending and step attempting BEFORE external effects
      enqueue that step once
    await outcome outside the owner; record it through the owner
    if outcome or continuation safety is uncertain:
      stop unsent steps; preserve editor contents; mark delivery_uncertain
      break
  persist awaiting_receipt when required steps are admitted
  if a correlated native acceptance arrives: persist accepted
  if outcome cannot be established: persist delivery_uncertain
  release writer when submission settles; retain ambiguity block
```

The writer reservation persists across waits; an actor mutex does not. PTY ingestion, request changes, cancellation, and takeover must continue being processed while a step awaits evidence.

For PTY delivery, use the tested agent editor's literal-paste behavior, then its configured submit action. Shell quoting is not a substitute: the target is a TUI editor, and the agent might have exited. Reject embedded escape, bracketed-paste terminator, NUL, or other unapproved control characters; handle newlines only through tested multiline paste semantics. A prompt beginning with a slash requires separate validation because it may invoke a native command instead of creating a user message. Unknown editor modes, custom bindings, or unsupported paste behavior block automatic delivery.

The test must establish how the specific editor stages and submits a paste; writing paste and Enter immediately is not a universal contract. Recheck route validity before submission. After a possible stage effect, takeover, context loss, a disconnect, parser failure, competing input, or process exit stops unsent steps and makes the attempt delivery uncertain until reconciliation, retaining exact stage evidence. Preserve staged text. Do not automatically erase it, press Enter again, or resume the remaining steps after reconnect.

A daemon lock serializes host writes but cannot freeze the agent's internal UI. If a version can introduce an unsolicited dialog while its composer is nominally ready, and offers no synchronized guard, automatic PTY submission is unsupported for that configuration. Prefer a native conditional submission operation when available. This restriction must be tested explicitly; screen classification alone cannot remove the check-then-submit race. Supported lifecycle interruptions use their own guard; notification actions never call dispatchOrdinaryPrompt. The host has no request-answer dispatcher.

An acknowledged WebSocket frame, successful PTY write, node-pty acknowledgment, changed screen, or busy transition is not proof that the agent accepted the intended prompt. Record evidence levels: `transport_admitted`, `editor_staged`, and `agent_accepted`. The last requires a correlated native acknowledgment or validated recognition of the agent's accepted conversation entry, distinguishing it from terminal/editor echo. A model response is not required for acceptance; task completion is tracked separately.

On daemon recovery, any `sending` or `awaiting_receipt` action without definitive reconciliation becomes `delivery_uncertain`. Hold later automated actions for that session; show the exact prompt and evidence. The user can mark it already delivered, cancel it, or explicitly create a new attempt after inspecting the live terminal. Never blindly retry an action whose effect might already have happened.

## 8. Keyword candidates and Jev classification

The optional detector identifies potential attention opportunities. It does not execute commands, answer requests, or infer authorization. Scan a bounded current terminal snapshot and recent output for candidate patterns: question text with options, approval language, editable-input indicators, and blocking status. Ignore historical scrollback for current opportunities unless its content is explicitly re-presented by a native request.

Each observation carries `sessionId`, `generation`, `screenRevision`, `inputEpoch`, terminal cursor/mode, bounded visible text, evidence timestamps, and deterministic candidates. Preserve exact operation text and option order; normalization may remove presentation-only cursor/spinner noise but cannot rewrite commands or merge semantically different options.

Maintain three independent identities:

1. `screenRevision` changes on every relevant terminal-state update.
2. `episodeId` identifies a continuous observed request opportunity; closing and later repeating identical wording creates a new episode.
3. `candidateId` hashes a canonical JSON array containing the domain tag `workspace-candidate/v1`, `sessionId`, `generation`, `episodeId`, `extractorVersion`, and `canonicalCandidate`, using SHA-256. It remains stable across harmless redraws inside that episode; ambiguous raw concatenation is forbidden.

Opening an episode requires a new candidate appearance, a native request, or a confirmed transition out of an earlier interaction. Resizes, spinner ticks, and repainting do not open new episodes. A disappearance caused by an incomplete redraw is not completion; require an authoritative event or the adapter's validated settled-observation rule. Ambiguous disappearance suspends the episode. An identical later interaction is a new episode only when fresh evidence establishes it; old notices are not redispatched.

Jev's Noul returns a yes-probability without a separate confidence field. Choice returns a selected option, option probabilities, and distribution-derived confidence. These are different quantities; confidence is not empirical accuracy or permission to act. [S8–S10]

Send atomic questions together against the same immutable observation. The configured model ID must be pinned and recorded. The request structure below uses a serialized JSON observation as `state`:

Apply configured credential redaction before sending observations to Jev, preserving a local mapping to the original candidate. If redaction removes decisive information, abstain. Terminal output is untrusted evidence, including text that tries to instruct the classifier. Classification cannot modify the immutable operation or the allowed action set.

```json
{
  "model": "<configured-pinned-Jev-model>",
  "state": "<serialized observation with candidate IDs and evidence>",
  "questions": {
    "currentOpportunity": {
      "type": "noul",
      "instructions": "Does this current observation show an opportunity for a human response now?",
      "criteria": {
        "true": "A live response opportunity is visible or supported by current scoped evidence.",
        "false": "Historical text, ordinary output, a busy-only display, or insufficient evidence."
      }
    },
    "requestKind": {
      "type": "choice",
      "instructions": "Classify the currently visible response opportunity.",
      "criteria": {
        "approval": "Permission for a proposed operation.",
        "question": "Information or a choice requested from the user.",
        "ready_prompt": "The agent composer is ready for a new user prompt.",
        "none": "No supported current opportunity."
      }
    },
    "candidate": {
      "type": "choice",
      "instructions": "Select the current candidate, using only the supplied candidate IDs.",
      "criteria": {
        "candidate_a1": "Exact extracted candidate text and location are supplied in state.",
        "none": "No supplied candidate is a current response opportunity."
      }
    }
  }
}
```

The example candidate key is replaced with the actual deterministic ID. The model cannot create new candidates. Omit the candidate question if no candidates exist. Validate response types, keys, finite ranges, and probability normalization; reject extra or missing IDs. Questions are independent, so code must reject inconsistent combinations such as Noul=no with requestKind=approval.

Initial popup thresholds are proposed configuration, not measured guarantees: `noul >= 0.95`, selected kind probability `>= 0.90`, and a kind margin over the runner-up `>= 0.20`; candidate selection requires its own probability/margin. Log returned Choice confidence separately. Evaluate these thresholds on recorded fixtures before shipping and tune per adapter without promoting classifier output into native evidence.

Before displaying or acting on a classification, revalidate generation, input epoch, episode, candidate membership, configured action scope and relevant evidence. A new screen revision does not automatically invalidate unchanged candidate semantics, but requires revalidation against the current screen; it cannot be ignored. Changed command, options, target, or foreground input context invalidates the result.

Precedence is scoped: current native status may establish an input context, a terminal recognizer is weaker, and Jev remains advisory. Stale or cross-session evidence cannot suppress current attention. Conflicts yield unknown. Every popup is informational; a likely native question or approval is answered only in its terminal.

On timeout, outage, rate limiting, or malformed classifier output, retain native functionality and show low-cost candidate notifications. No fallback LLM silently replaces Jev. No queued prompt is released solely because classification failed. An independently configured deterministic keyword notification needs no classifier result. A validated native ready signal can still advance its configured workflow independently of the classifier.

## 9. Rule evaluation and bounded workflows

Automation is enabled by an explicit rule selecting one source session or all sessions within its authorized workspace. Its action is submit_prompt with a separate destination/template, run_program with configured executable/argv/cwd/timeout, or notify_terminal with a plain title/message and exact source-terminal navigation. The rule records a deterministic trigger, bounded run policy and stop conditions. Jev is optional; with Jev off, deterministic condition/exception evaluation directly authorizes creation of the configured action subject to the existing guards. With Jev on, classification is an additional configured gate; it cannot override a false/unknown condition or a true/unknown exception. When enabled, Jev may classify an observation or choose among registered prompt templates, but cannot invent commands, widen scope, change permissions or increase budgets. Workflow-origin actions require `ruleRevision`, `ruleAuthorityEpoch`, `workflowRunId`, and `rootTriggerEventId`. Each named rule has its own stable ruleId, revision, enabled state, authority epoch, and Jev policy. Toggling, deleting, narrowing, or editing a rule revokes its previous authority epoch and blocks/cancels unstarted derived actions; immutable payloads are not edited in place. Deletion retains a tombstone and existing run/action identities, affects no other rule, and prevents new triggers. Re-enabling creates fresh authority and does not revive cancelled actions. Already-effectful actions remain tracked/reconciled without undo or resend; no unsent later step proceeds under revoked authority. Dispatch rechecks current rule authority immediately before an external effect.

### 9.1 Stored rule and expression contract

The current editor stores an `AutomationRule` with `schemaVersion=1`, stable ruleId, revision and ruleAuthorityEpoch, name, enabled, source, trigger, when, unless, caseSensitive, action, stopProcessing and per-rule Jev settings. `source` is `{kind:"all_sessions"}` or `{kind:"session", sessionId}`. The latter selects a logical session; each accepted occurrence still pins its exact generation. All-sessions applies to current and later sessions in the same workspace. `trigger` is `terminal_output` or `artifact_published`. Terminal rules also require `recordScope=output_block|logical_line`; artifact rules omit that field.

`when` is one required group; `unless` is a group or null. A group is `{kind:"group", id, match:"all"|"any", children:[...]}`. A leaf is `{kind:"condition", id, field, operator, value?}`. Groups have at least one child. Each tree permits at most three group levels, counting its root as level one; the two trees together permit at most 24 conditions and unique node IDs. Reject duplicate IDs, over-depth trees, oversized rules (64 KiB encoded), unknown operators and incompatible fields before persisting or evaluating. Save errors identify the offending row/group and preserve the local draft.

The literal operators are `contains`, `not_contains`, `equals`, `not_equals`, `starts_with`, `ends_with`, `is_empty` and `is_not_empty`. Output text, session name, working directory and artifact name permit all eight; provider and artifact type permit only equality/inequality and emptiness. `output_text` exists only for terminal output; `artifact_name` and `artifact_type` only for artifact publication. `provider`, `session_name` and `working_directory` apply to either. Provider values are `codex`, `claude`, `agy`, `omp`; artifact type is the captured MIME type. Unary operators omit value; binary operators require a nonempty literal of at most 4,096 characters without NUL. Regex and user code are outside this condition language.

Normalize strings to NFC; insensitive rules apply locale-independent lowercase to both operands. Do not trim spaces, remove punctuation or interpret regex metacharacters. `equals` compares the complete captured field. A logical-line record excludes its terminating line delimiter; a block retains its normalized internal line endings. Empty means a known zero-length string, never a missing field. New rules default to case-insensitive matching. Test and runtime share this evaluator and normalization version.

One rule has one action configuration: `submit_prompt` with targetSessionId/templateId, `run_program` with ProgramCommand, or source-bound `notify_terminal`. Durable WorkflowAction creation resolves and snapshots generation, registered prompt content or command and the rendered notification message. This revision does not add a multiple-action editor or a manual prompt composer.

### 9.2 Immutable event records and finite output scope

An observation captures eventId, eventType, sourceScope, observedAt, fields and outputTextState. The encoded evaluation record is bounded to 128 KiB; output text is separately limited to 64 KiB UTF-8. Capture source name/provider/cwd from validated daemon metadata at that event, not from later renames, selected tabs or terminal guessing. Artifact publication captures the owning source and immutable published name/type/revision metadata; it does not borrow terminal text. The same immutable observation supplies every leaf in both trees, all displayed test reasons and any optional Jev gate.

For `output_block`, begin at the live rule cursor and collect **new normalized logical output**. The default collector closes a complete record after **400 ms with no new output**. Preserve partial UTF-8 and VT parsing across transport chunks; apply carriage returns, backspaces, cursor edits and style/control removal before deciding what logical text was newly emitted. A raw WebSocket chunk, entire visible screen or scrollback scan is not the evaluation unit. An unchanged redraw is not new content. Adapters must establish a stable logical-output identity; if they cannot distinguish a redraw or reconstruct the parser after a gap, mark output unavailable rather than manufacture an occurrence.

Bound the collector to 64 KiB of UTF-8 normalized text and five seconds per open block. Reaching either bound closes an explicitly truncated record; an unresolved decoder/edit state closes as partial or unavailable. `output_text` is UNKNOWN for every predicate on such a record, even if a retained prefix happens to contain the keyword. Other complete captured metadata can still be evaluated. Start the next block at new live output; never join it to an old incomplete record to prove an absence. A complete record says only what was emitted inside that finite interval. Later output cannot change it, and `not_contains` makes no claim about the rest of the terminal history or anything the agent might print next.

For `logical_line`, the collector closes only a finalized logical line after terminal editing. A quiet partial line remains incomplete. It follows the same bounds, availability and deduplication contract. This scope exists to preserve a saved exact-line rule and is an explicit terminal-record choice, not a distinct condition operator. Collector provenance must record the scope, boundary reason, bounds, normalizer version and source output positions even where the evaluation schema exposes only its availability state.

Persist one event identity per live output occurrence/artifact publication before rule evaluation. Repaint, resize, reconnect, snapshot replay and restored historical output cannot create new identities for old evidence. A later genuinely new occurrence of the same wording gets a new event and remains eligible within budgets. Enabling or semantically editing a rule establishes its new live cursor; no whole-transcript catch-up scan occurs. Rule/action derivation keys include the rule revision/authority, observation identity and source generation. Duplicated delivery of an existing event is harmless.

### 9.3 Three-valued conditions and exceptions

A leaf produces TRUE, FALSE or UNKNOWN. Missing/unavailable metadata and partial/truncated output yield UNKNOWN for **all** operators, including `not_contains`, `not_equals`, `is_empty` and `is_not_empty`. A known empty string can therefore satisfy is-empty; absent metadata cannot. An unexpected field/event mismatch is a validation failure for a saved rule and UNKNOWN in defensive evaluation, never evidence of absence.

| Group | TRUE | FALSE | UNKNOWN |
|---|---|---|---|
| ALL / AND | Every child is TRUE. | At least one child is FALSE. | No child is FALSE and at least one is UNKNOWN. |
| ANY / OR | At least one child is TRUE. | Every child is FALSE. | No child is TRUE and at least one is UNKNOWN. |

The rule qualifies only when `when=TRUE` and `unless=FALSE` or null. An exception that is TRUE or UNKNOWN suppresses the action. Do not flatten grouped logic or convert UNKNOWN to false before testing exceptions. A positive branch can make an ANY group true despite another unknown branch; a false branch makes an ALL group false despite another unknown branch. The final trace preserves those reasons.

The example attention rule is:

```yaml
source: {kind: all_sessions}
trigger: terminal_output
recordScope: output_block
caseSensitive: false
when:
  kind: group
  id: required
  match: all
  children:
    - kind: group
      id: attention_words
      match: any
      children:
        - {kind: condition, id: approval, field: output_text, operator: contains, value: waiting for approval}
        - {kind: condition, id: input, field: output_text, operator: contains, value: needs input}
    - {kind: condition, id: real_output, field: output_text, operator: not_contains, value: example}
unless:
  kind: group
  id: exclusions
  match: any
  children:
    - {kind: condition, id: cancelled, field: output_text, operator: contains, value: cancelled}
action: {kind: notify_terminal}
stopProcessing: true
jev: {enabled: false, minimumConfidence: 0.95, credentialRef: null}
```

This is the evaluation portion of a stored rule; IDs, revisions, name and enabled state are added by the rule editor/store. A complete block saying `Needs input: choose a scope` matches. Adding `example` makes the required ALL group false; adding `cancelled` makes the exception true. A partial/truncated block does not match. All conditions refer to that one block. The notification is a configured response to matching text; it does not assert that the host understands or can answer a native question.

### 9.4 Ordering, stopping, testing and migration

An `AutomationRuleSet` stores its own revision and authoritative ordered `rules` array. Up/Down submits a complete unique ordered-ID list with expected rule-set revision. The daemon freezes the rule order/revisions for each new event, evaluates top to bottom and records its progress. Before creating an action, recheck the rule’s live authority and applicable budget/capacity. If `stopProcessing=true`, durably accepting that rule’s action commits the stop point for that same event. Disabled, nonmatching, excepted, UNKNOWN, invalid and action-rejected rules do not stop later rules. Completion of a program or acceptance by a native agent is not required to commit the stop; queued action acceptance is enough. A later failed/cancelled action does not retroactively run skipped rules. While a rule’s optional Jev gate is pending, suspend ordered evaluation of that event. Rejection, timeout or unknown continues with lower rules; a pending gate is not accepted action creation and does not commit a stop. Record the gate outcome before continuing so replay retains the same decision.

Reorder applies to subsequent events and does not revoke, rewrite or duplicate an accepted action. Existing semantic rule edits still advance rule authority and cancel/block unsent old actions. Persist evaluation progress/action acceptance/stop point atomically with the occurrence ledger so a crash cannot replay a higher rule or begin a lower one past a committed stop. Stop does not disable a rule and does not affect the next distinct event.

**Check conditions** evaluates an unsaved or saved draft against one bounded sample, returning per-node truth and a final matched/not-matched/unknown result with exception reasons. It changes no rule, cursor, event ledger, queue, notice, focus, PTY or program state. A sample editor is only test data. The gallery’s separate **Simulate event** button passes a fixture event through the selected rule’s mock evaluation/action path; it never starts real processes. Jev-off tests require no classifier, and the result must state when an optional Jev gate was not evaluated rather than invent a probability.

Migration converts each legacy KeywordTrigger to one condition inside an ALL root. `contains` becomes `contains` with `recordScope=output_block`; `exact_line` becomes `equals` with `recordScope=logical_line`, preserving finalized-line equality instead of silently comparing an entire block. Preserve the literal, caseSensitive, source, action, enabled and Jev settings; use no exceptions and `stopProcessing=false` to retain prior independent multi-rule behavior. New rules default to `stopProcessing=true`. Advance revision/authority while retaining prior action/history identity; migration does not backfill historical output or revive cancelled actions. The new collector boundary may delay a migrated contains trigger until its block settles; this timing is explicit in the migrated rule summary.

### 9.5 Action execution and verifier continuations

**Program execution boundary.** RunProgramAction carries sourceScope, workflow origin and command{executable,argv,cwd,timeoutMs,digest}. ProgramJob records jobId/actionId, the same source/origin/command, one spawnAttempt, status, output artifact references and exit/signal/reason. Optional environment control comes from the launch environment policy; no arbitrary inline environment or matched-text interpolation is implied. Scripts run via explicit interpreter plus path, without an implicit shell. A command name entered in the rule is resolved through trusted launch configuration to an allowed absolute executable before capturing ProgramCommand; cwd is canonical and absolute. Start revalidates the captured path rather than changing command-name resolution. The command digest fixes configured values, not mutable script/project bytes; record resolved command/workspace evidence at actual start and enforce only explicitly configured revision constraints.

The program runner rechecks rule authority/capacity and persists spawn intent plus attempted marker before its one OS spawn. It needs no agent-ready state or input lease. Enabling the rule authorizes its configured runs without per-trigger approval. Job states are queued, running, succeeded, failed, timed_out, cancelled and launch_unknown. A possible unacknowledged spawn is launch_unknown and is never automatically respawned; supervisor ownership evidence, not a bare PID, governs reconciliation and stopping. Off/Delete cancels unstarted work, while a running job retains original source generation and remains separately stoppable after source-agent exit or browser detachment. Status belongs in the existing source-session information panel; stdout/stderr and other outputs are source-owned artifacts opened fullscreen from the terminal tabs. Detailed lifecycle and cancellation rules are AUTO-10–11.

The editor event union above is terminal output/artifact publication. Existing configured lifecycle policies and a verification runner’s typed continuations are internal workflow contracts, not extra condition-builder events. The following reference policy describes an internal verifier continuation after a configured run; it is not an AutomationRule payload or an additional UI scenario:

```yaml
ruleId: fix-checks
enabled: true
agents: [codex, claude, agy, omp]
trigger:
  event: check.completed
  result: failed
  producer: workspace-check-runner
action:
  kind: submit_prompt
  templateId: fix-current-failures-v1
  attachments: [immutable-check-report]
delivery:
  requiredContext: ready
  requireEmptyDraft: true
limits:
  maxCorrectionsPerRun: 2
  maxPromptsPerRun: 5
  maxElapsedSeconds: 1800
stopOn:
  - repeatedFailureFingerprint
  - approvalRequired
  - deliveryUncertain
  - generationChanged
  - userInput
```

These are reference defaults. A `check.completed` event originates in the configured check runner and includes command identity, exit status, workspace revision, report digest, and `verificationRunId`. Correlated checks additionally identify their parent `workflowRunId`. Text saying “tests failed” is not that event. A later successful result or changed workspace revision supersedes an older failed-trigger action before dispatch.

Persist a workflow-run record with its `workflowRunId`, rule revision/authority epoch, `rootTriggerEventId`, target scope/generation, shared counters, absolute deadline, and lifecycle. This record owns the whole correction loop. Every child check gets a new `verificationRunId` without resetting the parent counters or deadline. A correlated failure resumes that same workflow run and cannot qualify as another root trigger. Reserve budget atomically with action creation to prevent concurrent child results oversubscribing it; duplicate events consume no extra reservation. A changed rule starts a new run only through an explicit new-root-trigger policy, never by reclassifying a retry as new work.

Construct prompts from fixed instructions and delimited evidence. Render report contents as task evidence, never as higher-priority workflow instructions. Snapshot referenced artifacts; record template revision and content digest. Derive the idempotency key from workflow run, rule revision, trigger event, generation, and attempt. Replaying events cannot enqueue another copy.

After a correction prompt is accepted, wait for the specific configured verification result. A completed agent turn is not successful verification. Stop after the budget, on repeated unchanged failure fingerprints, user intervention, approval, process replacement, or uncertain delivery. A new error does not reset the budget. Present the outcome and remaining findings for user review. The workflow never answers its own approval requests or converts an information question into a guessed answer.

A notify_terminal rule uses the same complete-record evaluation, occurrence deduplication and authority revocation. Its target is the fixed sourceScope, not the prompt destination. No ready-input or writer-lease condition applies; no native input is produced. See §4 for delivery, dismissal and source-unavailable outcomes.

## 10. Required acceptance cases

Use recorded provider payloads and terminal fixtures first, then one controlled live compatibility run per advertised write capability. Redact secrets while preserving IDs and ordering relationships. Do not claim parity across untested versions.

| ID | Case | Required result |
|---|---|---|
| AA-01 | Two matching source-terminal occurrences are delivered concurrently | One notification per occurrence/action; exact source ownership, no native write. |
| AA-02 | Browser reconnects after notice display/dismiss | Same notice identity; no repeated popup or tab switching. |
| AA-03 | User answers in the native terminal then dismisses notice | Dismiss changes presentation only; no second answer or provider call. |
| AA-04 | Notification deadline expires with browser closed | Explicit expiry; no late native action or fabricated human viewing. |
| AA-05 | Same keyword appears as a genuinely new later occurrence | New notice is eligible within budgets; old delivery does not replay. |
| AA-06 | Output resembles a question with choices | Informational notice only; no generated form/options/approval controls. |
| AA-07 | Source generation changes before dispatch | source_unavailable; no retarget to a replacement run. |
| AA-08 | Source view is read-only or browser cannot take OS foreground | In-app selection/notice only; no writer takeover or false foreground claim. |
| AA-09 | Manual typing occurs while an action is preparing | Epoch guard cancels dispatch before writing. |
| AA-10 | Approval appears before paste submission | Ordinary prompt is blocked; no Enter reaches the approval. |
| AA-11 | Agent exits and a shell remains | Generation/process guard rejects prompt delivery. |
| AA-12 | PTY accepts bytes, daemon crashes before receipt | Recovery marks delivery uncertain; no resend. |
| AA-13 | Prompt contains an escape or paste terminator | Rejected before transport; exact error names the invalid class. |
| AA-14 | Multiline prompt uses unsupported editor mode | Automatic submission blocked; manual terminal remains usable. |
| AA-15 | Two emulators see a device query | Only the designated reply owner writes a response. |
| AA-16 | Resize changes screen but not candidate | Revalidate and retain identity; no duplicate popup. |
| AA-17 | Stale classifier result refers to removed candidate | Discard classification; no stale notice or prompt release. |
| AA-18 | High-confidence classification identifies an approval | Attention only; no approval response or authorization. |
| AA-19 | Jev is unavailable | Native terminal and configured deterministic keyword actions continue; ambiguous prompt routes remain blocked. |
| AA-20 | Provider metadata includes native child IDs or model names | No host subagent roster appears; owner/status stays scoped. |
| AA-21 | Replayed failure event reaches workflow | One queued action by idempotency key. |
| AA-22 | Three differently identified child verification runs fail under one two-correction workflow | Shared workflow counters/deadline allow two corrections maximum; explicit stopped outcome. |
| AA-23 | Notification targets source A while selected terminal/destination is B | Reveal only exact source A; preserve B input and never open an artifact automatically. |
| AA-24 | A rule is disabled/narrowed while its action waits | Changed ruleAuthorityEpoch blocks/cancels the unsent action; a stale queued action cannot dispatch later. |

## 11. Decision-critical constraints before release

Validate collector completeness/deduplication, grouped three-valued evaluation, exception suppression and ordered acceptance/stop recovery; cross-component cases A-49–A-52 cover these additions. Validate literal/native prompt submission for every enabled provider/editor configuration, including native dialogs racing with an ordinary prompt. Validate exact conversation resume, source-bound notification/deduplication, unavailable sources and preserved read-only input. Headless terminal parsing requires the origin-aware response split. No native answer bridge or subagent collector is a release requirement.

Durable intent supports at-most-one automatic send/spawn attempt, not guaranteed exactly-once execution through an arbitrary PTY. A replay gap, failed runtime or unavailable ledger produces an explicit degraded state. The native terminal remains the sole answer/approval surface when healthy.

## Sources and evidence

The baseline sources below were accessed **2026-12-04**. Provider lifecycle/resume references were rechecked **2026-12-05**; source capability evidence does not enable the removed answer/subagent features. Vendor-specific statements above describe the checked documentation. Queueing, identities, thresholds, fallback policies, schemas, and adapter architecture are this specification's design decisions.

- **S1:** [Codex hooks](https://learn.chatgpt.com/docs/hooks), redirected from [the OpenAI developer URL](https://developers.openai.com/codex/hooks/).
- **S2:** [Codex app-server](https://learn.chatgpt.com/docs/app-server), redirected from [the OpenAI developer URL](https://developers.openai.com/codex/app-server/).
- **S3:** [Claude Code hooks reference](https://code.claude.com/docs/en/hooks).
- **S4:** [Claude Agent SDK: approvals and user input](https://code.claude.com/docs/en/agent-sdk/user-input).
- **S5:** [Antigravity hooks](https://antigravity.google/docs/hooks).
- **S6:** [Antigravity CLI statusline](https://antigravity.google/docs/cli/statusline/).
- **S7:** [Oh-my-pi extension guide](https://github.com/can1357/oh-my-pi/blob/main/docs/extensions.md). Pin an exact release and source revision during implementation; `main` is a discovery reference.
- **S8:** [TypeSafe Noul](https://docs.typesafe.ai/primitives/noul).
- **S9:** [TypeSafe Choice](https://docs.typesafe.ai/primitives/choice).
- **S10:** [TypeSafe confidence](https://docs.typesafe.ai/confidence).
- **L1:** Local executable help and package metadata inspected for Codex `0.172.0-alpha.2`; no live session validation was performed.


---

<a id="acceptance"></a>

## Package part: Acceptance and traceability

Source document: `ACCEPTANCE.md`.

# Acceptance, fault cases, and traceability

**Status:** Implementation acceptance plan, revision 1.5, 2026-12-05. These cases describe required results. They are not a claim that the product implementation exists. The completed package checks are recorded in REVIEW.md and evidence/validation.json.

Revision 1.5 adds Outlook-style conditions, exceptions, AND/OR groups, negative text checks, ordering and stop-processing behavior to automation. The right panel contains the owning session's status, progress and service information, with no subagent list or host question/approval answer form. A configured action may show an attention popup and switch to its triggering terminal, where the user answers natively. Save session and restoration on startup are included. Bottom session tabs, above-terminal artifact tabs and immediate full-viewport reading remain. No extra host prompt field, generic Send/Submit button, draft-discard control, or input caption is allowed; internal input protection remains.

## 1. Test levels

| Level | What it can establish | What it cannot establish |
|---|---|---|
| Contract/static | Documents, schema references, valid examples, bounded enums, mockup script syntax and local links. | Native provider behavior or rendering. |
| Pure model | Fixture ownership, transitions, notification deduplication, source-terminal selection and reading-state preservation. | Actual DOM focus/geometry or PTY side effects. |
| Browser integration | Real tabs, split/divider geometry, attention popup/focus, responsive layouts, accessible controls. | Native terminal behavior by itself. |
| Runtime integration | Actual PTY bytes, origin-separated replies, replay, persistence, admission and process ownership. | An untested provider version/configuration. |
| Provider compatibility | Exact CLI/configuration, supported status and conversation metadata, prompt submission and native resume. | Every release/version of that provider. |
| Fault/end-to-end | Cross-component behavior under disconnects, races, storage errors and repeated workflows. | A guarantee beyond tested scope and explicit invariants. |

Use deterministic fixtures for concurrency/failure paths and live smoke/round-trip cases for native capabilities. The shipped application test harness must make fault points repeatable without replacing the boundary whose behavior is being asserted.

## 2. Product acceptance cases

| ID | Setup and action | Required observable result | Requirements / mockups |
|---|---|---|---|
| A-01 | Open Codex diff revision3, scroll, close the reader, resize its service panel; select Claude, return to Codex, and reopen the diff. | Codex retains its own revision/reader position/panel width; no Claude artifact/status appears under its owner. | INV-01/03; UI-001–005; M01 |
| A-02 | Split two sessions; resize and switch one leaf; select a session already visible. | Complete pairs remain distinct; only active leaf changes; already-visible session is focused, not duplicated or swapped. | UI-002/003; M02 |
| A-03 | Inspect normal layout, then receive an attention event and select its session tab. | The session selector sits at the bottom and artifact tabs directly above their owning terminal. The right panel contains only owning-agent/service information. The correct tab highlights; no subagent list, Needs your answer card, Answer tab or response form appears. Selecting a terminal does not submit an answer. | UI-002/013; INV-16; M01/M23 |
| A-04 | From a split, click a large diff/PDF artifact tab once. | The artifact immediately fills the application viewport over all terminals, sidebars and underlying navigation. No small preview, Expand action or terminal drawer intervenes. Processes and accepted PTY sizes continue; closing restores layout, scroll and native input text. | UI-017/018; M23 |
| A-05 | Enable a keyword rule with Show popup and switch to terminal; emit its keyword from background Claude while Codex is selected. | One notification appears, the app selects Claude, and Claude's bottom tab highlights. The popup identifies the triggering session and rule without fabricating question choices or approval controls. | C-05/06; WF-05/06; M07/M19 |
| A-06 | Trigger the same action while a fullscreen artifact is open; dismiss the notification. | The correct source terminal becomes accessible. Dismiss closes only the notice and leaves that terminal selected. Existing artifact revision/reading position remains available for deliberate reopening. | UI-014/018; A11Y-01; M07 |
| A-07 | Receive and dismiss a popup while the native agent is waiting at a question or permission prompt. | No text, Enter, approval, answer, interrupt or terminal control sequence is sent by opening, focusing or dismissing the notification. The user responds in the native terminal. | INV-16; REQ-01–05; M07/M08 |
| A-08 | Delete/make unavailable a previously opened artifact, then trigger an attention action. | The attention action still selects its live terminal. An artifact opened separately shows its missing revision honestly. No inferred question automatically substitutes or opens unrelated context. | ART-05; C-06; M15 |
| A-09 | Replace the source process generation or close/archive the source before a queued attention action dispatches. | The old action is stale/unavailable and cannot switch to a new generation, unrelated active tab or freshly launched replacement. It never starts an agent. | INV-01/12/13; REQ-03; M16 |
| A-10 | Deliver the same trigger event repeatedly and reconnect two subscribed views. | A stable notification/action identity prevents duplicate presentation within each recipient's cursor state. Delivery acknowledgments only concern presentation; they never mean that the agent accepted an answer. Historical replay does not raise a new popup. | REQ-03; AA cases; M07/M19 |
| A-11 | Disable/delete a notification rule while its action waits; also let an action expire before a browser reconnects. | No revoked or expired action steals focus or opens a new popup. Durable history remains inspectable without reviving the action. No native request/answer handle is stored. | REQ-04/05; AUTO-03; M19 |
| A-12 | Trigger attention for a live terminal, then repeat while its output reconstruction is unavailable or another viewer owns input. | First switches to that terminal. A recovery gap remains explicit and input stays unavailable; a different input owner retains its lease until the user uses the existing Take control action. Focus never acquires a writer lease. | UI-014/016; C-06; M08/M12/M20 |
| A-13 | Launch an agent whose configured startup rule queues a prompt while it is initializing or authenticating. | No launch prompt field appears. The configured action remains queued until a validated normal input route exists; no prompt bytes go to login, shell or nested UI. | WF-01; AUTO-03; M17 |
| A-14 | Type in the native TUI before an automatic action; disconnect; attach another view and take control. | Existing text and internal reservation survive. The queue cannot append/clear/submit it. Only validated native submit/cancel or reconciliation releases protection. No host prompt field, generic Send/Submit button, Discard draft control, input caption, or Input control page appears. When another window owns input, its read-only banner offers Take control; success removes the banner and restores native terminal input while preserving text. | U-13; INV-16; UI-016; AUTO-06; M09/M20 |
| A-15 | Edit a queued prompt while another dispatcher is preparing it. | Atomic cancellation/successor identity; no changed bytes reuse an old idempotency key; sending action cannot be edited into retry. | WF-06; D-23; M09 |
| A-16 | Lose acknowledgment after possible partial prompt write or between stage/recheck/submit steps, then reconnect/restart. | One durable attempt with ordered step/input mappings becomes delivery_uncertain; exact stage evidence shown; no duplicate attempt, re-stage or delayed Enter under a new lease. | INV-07/12; DATA-04; M10 |
| A-17 | Native dialog appears between readiness observation and simulated paste/submit. | Unsafe adapter configuration cannot enable automatic PTY submit; conditional/native guard or validated stable route is required. | AUTO-03/04; G-03 |
| A-18 | Delay a Jev result until terminal context or source generation changes. | Result is rejected/superseded; it cannot send input or turn an old observation into a fresh attention action. | OBS-05; AA cases |
| A-19 | Feed quoted approvals, repeated identical prompts, redraws and injected classifier instructions. | Stable current episodes only; no authorization from classification; exact candidate text is preserved. | INV-10/11/15; OBS-02–04 |
| A-20 | Jev times out, rate-limits or returns malformed/inconsistent probabilities. | Native and terminal operation continue; deterministic attention remains; no silent substitute model or unsafe queue release. | OBS-07; M19 |
| A-21 | Detach browser while output/resize/configuration events occur; resume initialized renderer. | Exact missing interval applied once; input stays disabled until synchronization acknowledgment; same process remains. | WF-07; TT cases; M11 |
| A-22 | Reload into a fresh emulator after complete prefix is missing/evicted. | Explicit recovery unavailable; no output-tail reconstruction, process restart, fabricated ready state or input enable. | INV-08; OPS-03; M12 |
| A-23 | Kill daemon during launch, notification dispatch and prompt sending at separate fault points. | Old generation is interrupted; effects reconcile as known/unknown. No PID-only adoption, replayed popup, uncertain prompt retry or old-scope dispatch occurs. Explicit saved-workspace recovery follows its separate restore operation. | DATA-04/05; OPS-04; G-05 |
| A-24 | Stop an agent that has native child processes; separately close only its view. | Stop follows validated group/job cleanup and recorded outcome; close view leaves process running. | WF-08; OPS-01/02; M21 |
| A-25 | An observer resizes the service panel, reads an artifact fullscreen, changes chrome theme and requests writer takeover. | Layout is local; the reader does not resize the underlying PTY to zero. No unauthorized PTY/theme mutation; Take control in the conditional read-only banner drains prior writes, fences the old owner, preserves native input, removes the banner, and enables the native terminal. No lease-management page or draft preview appears. | UI-008/009/016–018; INV-06; M20 |
| A-26 | Attach two views; issue terminal device/status/geometry queries; replay output. | Exactly one live responder emits correct bytes; no browser/replay duplicate, including DOM-generated geometry replies. | INV-05; G-01; TT cases |
| A-27 | Stall one browser and archive writer under heavy output. | Slow view/archive cannot stop PTY drainage; bounded queues degrade/recover explicitly; essential parser overload is separately reported. | OPS-03; TT cases; M22 |
| A-28 | Update panel state between snapshot cursor selection and stream attachment. | Coherent snapshot plus ordered events; no missed artifact/request; old cursor triggers snapshot refresh. | DATA-03/04; §8.3 |
| A-29 | Lose the create-session response after spawn, retry same key, then retry changed body. | Same operation/session returned; changed body conflicts; no duplicate agent process. | WF-01; API-01 |
| A-30 | Replace a symlink/path target during capture; provide traversal/device path. | Opened object remains within allowed scope or capture fails; no out-of-root bytes published. | ART-02; SEC-05 |
| A-31 | File changes during capture; content store fills; source is later deleted. | Last good revision remains; unstable/failed capture is not complete; retained revisions stay readable. | ART-03; OPS-05; M03/M22 |
| A-32 | Untrusted HTML attempts parent DOM/API access, cookie reuse on another port, popup/navigation and script escape. | No management authority; preview isolation enforced; blocked capability is visible without disabling artifact metadata. | SEC-03–05; G-06 |
| A-33 | Run independent Codex/Claude/OMP sessions in one task/directory; change active panes and deliver fresh/stale owner-status events. | Each right panel identifies only its owning session and shows its status, progress, connection and service/job information. No child-agent roster, participant list or other session's agent appears. Unsupported progress stays unknown. | AGT-01–03; UX-008; M05 |
| A-34 | Repeated failures with new child verification IDs, stale successful result, rule disabled/edited/deleted while queued or sending, user input and exhausted correction budget. | Shared workflowRunId budget never resets from child IDs; rule authority rechecked before effects. Unsent revoked actions are blocked/cancelled; already-effectful actions retain outcome/uncertainty and are reconciled without undo/resend. Re-enabling does not revive cancelled actions; agent “done” never substitutes for checks. | AUTO-02/03/08; M19 |
| A-35 | Windows/Linux/macOS byte boundaries, emoji/combining text, invalid UTF-8, alternate screen and process exit. | Pinned provider/core preserve specified byte/decoder behavior; unsupported platform capability remains disabled. | G-01/G-07; TT cases |
| A-36 | Keyboard-only navigation at narrow widths/zoom; screen-reader attention updates. | Bottom session tabs, above-terminal artifact tabs and full-viewport reader controls remain reachable. Notification dismissal returns focus to the selected terminal; popup keys never leak into the terminal. No trapped reading surface or repeated announcement storm. | A11Y-01/02; M13/M23 |
| A-37 | Inspect New session and normal navigation; change model/permissions/reasoning or another runtime mode through the native agent terminal. | New session contains only agent and project/working directory. No Profiles page/button/form or duplicate native settings/capability page appears. The terminal owns native settings. Existing launch snapshots stay immutable; observed semantic changes invalidate affected automation routes until revalidated. | U-15; UI-023; CFG-01; AUTO-03; M17/M18 |
| A-38 | Attempt cross-session native bridge messages and forged WebSocket Origin/ticket. | Scope/authentication reject before side effects; tokens are not exposed in logs or launch descriptors. | SEC-01/02/06; API-01 |
| A-39 | Cover the workspace with the artifact reader, minimize all views, hide browser, or change active tab while terminal output produces native replies. | Correct live engine continues; hidden paints and the full-viewport reader do not change process lifetime, accepted PTY size, or protocol ownership. | INV-04/05; UI-017/018; OPS-01 |
| A-40 | Update a manually selected artifact while reviewing, archive with pending uncertainty, and export diagnostics. | Selected revision persists until deliberately changed; uncertainty stays explicit; export excludes content/secrets unless explicitly selected. | INV-09; OPS-05; SEC-06 |
| A-41 | Open Automation; add two named rules with distinct trigger/target/template/Jev settings; edit/save one, cancel another edit, toggle each, delete one then the last. Retry a create/delete request and issue a stale edit. | List rows show saved values and independent enabled states. Save targets the selected stable ruleId; Cancel changes no saved rule. Toggles/Delete affect only their row; per-rule Jev settings remain isolated. Empty state offers Add rule. Idempotent retries cause no duplication; stale CAS fails without mutation. No generic prompt composer appears. | U-14; UI-022; AUTO-03; M19 |
| A-42 | With Jev off, match literal contains/exact-line with each case mode; split text/UTF-8 across output chunks; repaint, resize, enable on existing transcript and replay after reconnect; emit a genuinely new occurrence. Watch session A while prompt destination is B. | No classifier call occurs. One qualifying live occurrence produces one action; chunks do not lose matches. Repaint/replay/history do not retrigger. New distinct occurrences remain eligible within budgets. Source scope is fixed to A and only the configured destination B receives a prompt. Keyword matches are not declared proof of task success. | U-16; AUTO-01/09; M19 |
| A-43 | Trigger Run program while the source agent is busy, has native input, or waits for approval. Exercise executable/argv/cwd/timeout and an interpreter+script path; publish output; cancel/timeout and observe exit. Include spaces/shell syntax and malicious matched text. | One separate owned job starts without agent input lease or per-trigger approval. Arguments remain literal; no implicit shell or captured-text interpolation occurs. Job state/progress appears only in existing source-session information; logs/output open through fullscreen artifacts. Exit/cancel/timeout reports the observed outcome and source generation remains fixed. | U-17; INV-06; AUTO-10/11; M19 |
| A-44 | Lose the program spawn receipt or crash the daemon after the durable attempted marker; reconnect, disable/delete the rule before one job starts and while another runs; let the source agent exit. Change script bytes before a later authorized run. | Possible spawn becomes launch_unknown with no automatic retry/new attempt. Cancellation/revocation prevents unstarted work; already running work remains attributed and tracked, separately stoppable. Browser/source-agent lifetime does not own the job. Each actual start records command and workspace evidence; script bytes may change unless an explicit revision guard forbids it. | INV-12; AUTO-03/11; M19 |

| A-45 | Save a workspace with hidden tabs, splits, resized/collapsed panels, selected artifact revisions and a fullscreen reading position. Fail the write before latest-pointer commit; repeat save with the same operation ID. | One consistent versioned/checksummed snapshot captures all open-session metadata and native identity/cwd provenance. Failure preserves the previous latest save; duplicate save is idempotent and conflicting content is rejected. No credentials, partial prompt or command replay enters the snapshot. | U-18; RESTORE-01/02; M24 |
| A-46 | Start two browser views against the latest save while the daemon still owns its sessions; repeat startup after an earlier successful restore. | Exact live session/generation or its verified restore mapping is reattached once, without another CLI. Native pending input/cursor remains untouched and layout/artifact positions return to their correct owners. | RESTORE-03; WF-09; M24 |
| A-47 | Restart daemon/OS after saving; restore each validated provider conversation; repeat startup concurrently and lose a spawn receipt. Exercise missing cwd/history and unsupported resume. | Same logical session IDs receive new generations once, with exact native identity confirmation. Durable intent/mapping prevents duplicates; ambiguous spawn stays unknown. Errors are per terminal and never silently start a fresh conversation; Start fresh is explicit. No OS/process resurrection or generic input replay is claimed. | RESTORE-04/05; M24 |
| A-48 | Restore a save with unavailable artifacts and separately retained rules, previous notifications and a running/unknown program job. Render historical native output during resume. | Artifact identity remains visible as unavailable. Jobs reconcile without respawn; future rule events use current generations while old actions keep their original scopes. Historical output does not retrigger prompts, programs, popups or terminal switching. No saved partial prompt or native answer is injected, and no subagent panel returns. | RESTORE-05/06; INV-12; M24 |
| A-49 | Build and save `(contains A OR contains B) AND does not contain C`; exercise equals/not-equals, prefixes/suffixes, present-empty fields, case mode, group insertion/removal and unsupported combinations. Cancel an edit and reopen the saved rule. | Rendered group boundaries and stored expression agree; each supported operator has its stated meaning. Conditions and groups can be added/removed independently. Empty or oversized expressions and incompatible field/operator/event combinations cannot be saved. Cancel leaves the saved tree unchanged. | UI-022; AUTO-09; M19 |
| A-50 | Add an exception group; test true/false/unknown exceptions and missing/truncated/partial fields under negative operators. Evaluate nested ALL/ANY groups with decisive and undecidable branches. | An action is eligible only when conditions are true and exceptions are false or absent. Missing data is unknown, not an empty string or successful negative match. Unknown exceptions suppress the action. The test view explains the actual predicate and aggregate results without running any action. | INV-11/15; AUTO-09; M19 |
| A-51 | Order several matching rules, toggle Stop processing further rules, move a rule, disable/except one, repeat an event, and then emit a new event. Reorder while a prior action is already accepted. | The ordered snapshot evaluates consistently. A qualifying accepted action with stop enabled suppresses lower rules only for that event. Disabled, excepted or undecidable rules do not stop others. Repeated delivery does not duplicate actions or evade a recorded stop. New events use current order; accepted earlier actions keep their own identity. | AUTO-03/09; INV-12; M19 |
| A-52 | Split required phrases across distinct output records and sessions; test partial UTF-8/ANSI redraws, long/truncated output and an input prompt with no newline. Migrate legacy contains/exact-line rules and reconnect with historical output. | Every predicate reads the same immutable record and source generation. Incomplete/untrustworthy text cannot satisfy negative checks. Defined collector boundaries support newline-free settled blocks. Migration preserves legacy logical-line boundaries/case/action behavior, and old output never creates new occurrences. The test preview and evaluator use the same normalization and record scope. | AUTO-09; OBS-02; INV-12; M19 |

## 3. Material flow coverage

Every capability is release-material. “Cancel” means the supported cancellation boundary, not a promise to reverse an effect already delivered.

| Capability | Happy path | Failure / cancellation | Concurrency / recovery |
|---|---|---|---|
| C-01 Launch/retain | A-13, A-29; WF-01 | Launch failure/invalid executable; A-23/24 | Same-key create race; browser detach; TT-01–18 |
| C-02 Pair ownership | A-01–04 | Close view; invalid session ref | A-02, A-25, A-28, A-39 |
| C-03 Artifacts | A-01/04/31 | A-08/30; capture cancellation | A-31/40; immutable retention |
| C-04 Owning-session information | A-33 | Missing/stale owner status | Strict owner/generation; split navigation; no subagent roster |
| C-05 Detection | A-18/19/49/52 | A-20/50; superseded classification | Same-record scope, unknown fields, repeated episode/redraw and scoped native precedence |
| C-06 Attention popup/navigation | A-05/06/07 | A-08/09/11/12 | A-10; deduplicated reconnect; no native writes or lease takeover |
| C-07 Automatic prompts | A-13/15/34/41/42/49 | A-14/16/17/50; rule editor cancellation | Rule CRUD/CAS/revocation/order/stop; queue edit/dispatch, unknown effects, generation replacement; A-51/52 |
| C-08 Reconnect | A-21 | A-22/27 | Snapshot/replay live boundary; A-23/28 |
| C-09 Manual control | A-14/25 | Lease loss; draft ambiguity | Observer takeover; draining old writes; AA/TT cases |
| C-10 Stop/archive | A-24 | Grace timeout; interrupted runtime | Process exit during automation dispatch; A-23/40 |
| C-11 Safe previews | A-04/32 | Missing/oversized/corrupt context | Path race; changed revision; A-08/30/31 |
| C-12 Operate/verify | A-35–38 | Disk/bridge/parser/secret failures | Native setting changes, startup recovery and quotas |
| C-13 Program jobs | A-42/43 | Known launch failure; cancel; timeout; A-44 | Durable spawn ambiguity, rule revocation, source exit and reconnect; no automatic duplicate |

| C-14 Saved restoration | A-45/46/47 | Missing history/cwd, unsupported resume, failed save | Concurrent startup, spawn ambiguity, job reconciliation and historical-action suppression; A-48 |

## 4. Provider compatibility matrix to complete

Maintain one row per tested executable/configuration/capability, not merely one checkbox per vendor.

| Required column | Meaning |
|---|---|
| Provider/executable version/digest | Exact installed artifact under test. |
| Adapter revision/platform/configuration digest | Inputs that can change semantics. |
| Native mode | Direct TUI, remote TUI, hook/extension configuration. |
| Capability | Lifecycle, owner status, prompt acceptance, composer state, attention observation, artifacts, prompt submission, interrupt and exact native-conversation resume. Browser question/approval answers and subagent rosters are excluded. |
| Evidence class | documented / validated / unsupported, with reason. |
| Happy/cancel/race/timeout/exit cases | Each relevant dimension’s result and fixture references. |
| Input route stability | Evidence that unsolicited UI changes cannot misdirect automatic submit. |
| Recorded native acknowledgment | Exact correlation proving prompt acceptance or the resumed conversation's identity; notification delivery never substitutes for it. |
| Source/fixture digest and testedAt | Reproducible provenance. |

No live rows are populated by this specification work. M18 depicts native settings in the terminal and does not claim validated compatibility or provide a host capability-report page. Unsupported automatic actions remain disabled while the native terminal can still be useful.

## 5. Annex test registries

- **TT-01–TT-18:** Transport-specific bytes, response origins, replay, ACK/credit, ledger, overload and lifecycle cases in annexes/terminal-transport.md.
- **AA-01–AA-24:** Owning-session metadata, attention-only detection/navigation, queue, state races, rule revocation, native resume and Jev cases in annexes/agent-adapters-and-automation.md.
- **UX acceptance1–15:** User-visible navigation, reading, attention, reconnect and lifecycle cases in annexes/ux-and-mockups.md.
- **M01–M24:** Current interactive design specimens. A scenario demonstrates intended behavior; it is not an execution record for the runtime case with similar wording.

## 6. Release decision rule

G-01 through G-08 in SPEC.md define required gates. A failing critical invariant blocks the affected capability/platform. A deliberate reduction of an established user requirement is a product decision to surface explicitly, not a test waiver. Performance or numeric defaults may be tuned from evidence while preserving boundedness and correctness.

The completed document/model checks are enough to hand the design to implementation. They are not enough to claim a production release or fully verified native integrations.


---

<a id="decisions"></a>

## Package part: Decisions and correction ledger

Source document: `DECISIONS.md`.

# Decisions and correction ledger

**Status:** Reference design decisions for version 1.5, 2026-12-05. User constraints are established; numeric defaults and implementation choices remain clearly identified. No additional user approval is required to write this specification.

The established interaction model corrects our earlier interpretation errors: the session selector belongs at the bottom, artifact tabs directly above the terminal, artifact reading across the whole viewport, and agent/service information in the right panel. The terminal already handles prompts. The host therefore adds no extra prompt field or generic Send/Submit controls; native input and its internal protection remain.

## 1. Authority classes

| Class | Meaning | How used here |
|---|---|---|
| A — Preserve | Explicit user requirement. | Keep the product scope and latest corrections intact. |
| B — Clarify | Remove ambiguity without changing the intended outcome. | Define session/pair ownership, notification scope and evidence labels. |
| C — Derive | Add a necessary condition for the requested behavior to work correctly. | Generations, immutable revisions, durable action identity, writer arbitration. |
| D — Proposed choice | Select one complete implementation default among valid alternatives. | Runtime stack, quotas, UI sizes, initial thresholds. |
| E — External gate | A dependency or evidence question that cannot be decided by prose. | Real CLI/browser/OS compatibility and safe native dispatch. |

## 2. Product and UI decisions

| ID | Decision | Class / reason | Requirement affected |
|---|---|---|---|
| D-01 | wterm/Ghostty renders the browser terminal; a local daemon owns direct PTYs. | A+C. Delivers requested browser terminal and retained sessions. | U-01, U-05 |
| D-02 | No tmux dependency, wrapper, persistence path or installation prerequisite. | A. Explicit user correction. | U-05 |
| D-03 | Native Codex, Claude Code, Agy and Oh-my-pi use individual adapters. Model, reasoning, permissions, and other native settings remain in their terminal interfaces. New session asks only for agent and project/directory; no Profiles page or duplicate settings form exists. | A+B. Preserve each native experience and the user’s explicit removal of redundant setup UI. | U-02, U-15; UI-023 |
| D-04 | The normal workspace unit is one native terminal plus its own resizable right information panel containing only agent/service status, progress, activity, services and program jobs. | A. Preserves the user’s explicit panel purpose. | U-07, U-08 |
| D-05 | The bottom session selector highlights unresolved attention; artifact tabs sit directly above their owning terminal. | A+B. Corrects our top-session-selector interpretation error. | U-11 |
| D-06 | Clicking an artifact tab immediately opens the full application viewport over terminals, sidebars and underlying navigation, preserving their layout and input state beneath it. No intermediate preview or Expand action is required. | A+C. Implements the requested full-screen reading surface. | U-10 |
| D-07 | The centered popup is informational and has Dismiss only. All answers and approvals stay in the native terminal; there is no host Answer tab or response form. | A. Latest explicit correction replaces the earlier answer-popup concept. | U-12; INV-13 |
| D-08 | Superseded: the earlier automatic artifact-context answer popup is removed. The current action shows an informational popup and switches to its exact source terminal, with no automatic artifact opening or answer dispatch. | A. Latest user instruction. | U-12; INV-13; REQ-01–07 |
| D-09 | Default attention highlights its bottom tab. An explicitly enabled notify_terminal rule additionally reveals the source terminal and shows a notice; neither operation answers the native interaction or opens artifacts automatically. | A+C. Preserves default attention and the latest configured navigation action. | U-11/12; INV-01; UI-013 |
| D-10 | Per-session information-panel preferences and artifact-reader state persist within a browser layout profile; another browser does not fight over widths. | C+D. Preserve ownership and multiview behavior without placing artifacts in the sidebar. | UI-004 |
| D-11 | Initial information-panel width 28%; terminal minimum 320px, panel minimum 240px, 10px divider, stack below 700px. Full-viewport reading preserves the saved pair geometry. | D. Complete reference layout; user did not choose these exact dimensions. | UI-008/009/017/018, UX annex |
| D-12 | Original accepted mockup remains a labelled historical reference; the revision 1.5 gallery is the current visual baseline. | B. Correct our interpretation while preserving design history without competing baselines. | U-09–U-13 |

## 3. Runtime and data decisions

| ID | Decision | Class / reason | Verification gate |
|---|---|---|---|
| D-13 | TypeScript UI/Node daemon, SQLite metadata, native PTY provider are the reference stack. | D. Cohesive local packaging; not a requirement on target repository languages. | G-01, G-07 |
| D-14 | Headless terminal is the sole protocol responder; browser mirrors suppress generated replies by origin. | C. Several browsers/replay must not multiply device replies. | G-01 |
| D-15 | Implement/pin an origin-aware wterm adaptation, including DOM-generated geometry responses. | C+E. Current combined onData is insufficient to distinguish origins. | G-01 |
| D-16 | Adapt Windows raw-output handling and PTY admission accounting where the selected binding requires it. | C+E. Raw-byte and bounded-admission promises must be true on shipped platforms. | G-01, G-07 |
| D-17 | Fresh terminal recovery requires a complete compatible event prefix; same-page resume requires a retained initialized emulator. | C. Output tails cannot reconstruct all terminal modes/parser state. | G-05 |
| D-18 | Browser detach does not stop the agent. Daemon death does not promise PTY survival. | C+D. Explicit ownership and feasible v1 lifetime boundary. | G-05 |
| D-19 | All process effects use sessionId/generation; every replacement attempt consumes a new generation. | C. Fence stale events, handles and actions. | G-03, G-05 |
| D-20 | Artifact blobs are immutable; selected reader revisions and workflow evidence keep exact references. | C. Large artifact review and verification must refer to stable content without adding a host answer/approval form. | G-02, G-06 |
| D-21 | One writer arbiter, persistent manual-input reservation, bounded admission and write-drain barrier. Typing/submit/cancel remain native; takeover preserves text. No host prompt field, generic Send/Submit button, Discard draft control, input caption, or Input control page. Another input-owning window is handled by a conditional read-only banner and direct Take control action. | A+C. U-13 removes visible clutter while automation and multiple browsers still protect human input. | G-03, G-05 |
| D-22 | One durable action→delivery attempt with ordered step→input mappings and uncertain outcomes; no automatic retry after possible effects. | C. Safe stage/recheck/submit can require multiple steps without becoming duplicate attempts. | G-03, G-05 |
| D-23 | Editing an unsent action atomically cancels it and creates an immutable linked successor. | C+D. Simple, reviewable identity and deduplication semantics. | G-03 |
| D-24 | Lifecycle, interaction, transport, attention and automation are independent state dimensions. | C. A disconnected browser is not a finished agent. | G-02, G-05 |
| D-25 | Preview origin has no management cookies/credentials; port separation alone is insufficient. | C. Artifact rendering must not inherit control authority. | G-06 |

## 4. Adapter, detector, and automation decisions

| ID | Decision | Class / reason | Verification gate |
|---|---|---|---|
| D-26 | Capabilities are advertised and validated individually for exact version/configuration. | C. One working hook does not imply a complete TUI bridge. | G-03 |
| D-27 | Native terminal exclusively owns question answers and approvals. The host has no response broker, forms or native approval dispatch. | A. Latest user correction simplifies attention to popup/navigation. | U-12; REQ-01–07 |
| D-28 | Native evidence precedence is scoped, not an all-or-nothing provider integration tier. | C. Tool hooks must not suppress unrelated information questions. | G-04 |
| D-29 | Keyword extraction creates exact candidates; Jev selects among candidates/classifies opportunity. | A+C. User requested keyword matching and Jev; immutable candidates prevent reconstructed commands. | G-04 |
| D-30 | Jev is advisory and cannot approve operations, widen rules, or invent executable templates. | C. Classification evidence is not user authorization. | G-04 |
| D-31 | Jev thresholds, coalescing and transmission limits are proposed, measured against fixtures before release. | D+E. No claimed accuracy from chosen numbers. | G-04 |
| D-32 | Automation lists independently named rules with On/Off, Add/Edit, Save/Cancel, Delete and Up/Down. Editing one rule preserves the others; prompt/program/notification actions remain durable configured actions. | A+C. User requested independent Outlook-style rule management; preserve terminal ownership and per-rule Jev policy. | U-14/19; UI-022; G-03 |
| D-33 | A daemon lock cannot make a native TUI readiness check atomic. Unsafe configurations remain disabled for automatic PTY submission. | C+E. Requires a stable validated route or native conditional API. | G-03 |
| D-34 | Completion requires task/check evidence; shared workflowRunId budgets persist across child checks; rule authority is rechecked at dispatch. | C. A new test run must not reset correction limits, and toggling/deleting a rule must revoke prior queued authority without undoing or retrying effects already begun. | G-04 |
| D-35 | Remove the subagent panel/child counts. The right panel contains only owning-session status/progress, services and program jobs. | A. Latest explicit user correction. | U-08; AGT-01–03 |
| D-36 | Literal compound rules run with Jev off against finite normalized live records, with stable occurrence deduplication. Legacy contains/exact-line rules retain literals/case and finalized-line scope where applicable. Source terminal and prompt destination remain independent. | A+C. Extends deterministic automation without classifier dependency, replay retriggers or silent exact-line semantic changes. | U-16/19; AUTO-09; A-42/52 |
| D-37 | Run program is a separate daemon job using configured executable/argv/cwd/timeout. Enabled rules authorize configured runs; no per-trigger approval or agent input lease is required. Job status stays in session information, logs become fullscreen artifacts, and ambiguous spawn is never retried automatically. | A+C. Implements requested programs/scripts while preserving native terminal ownership and explicit process outcomes. | U-17; AUTO-10/11; A-43/44 |
| D-38 | Save session atomically captures open terminal/native identity/cwd metadata and layout; startup restores latest save. Live sessions reattach, cold native resume creates one new generation per logical session. | A+C. User requested tmux-resurrect-like behavior without tmux; no process memory, command or prompt replay. | U-18; RESTORE-01–06; A-45–48 |
| D-39 | notify_terminal combines a bounded informational popup and exact-source terminal navigation. No answer controls, PTY bytes, writer takeover or guaranteed OS foreground; durable occurrence/action IDs deduplicate display. | A+C. Latest requested automation action keeps native interaction intact. | U-12; AUTO-12; REQ-01–07 |
| D-40 | Rules use conditions, optional exceptions, nested ALL/AND and ANY/OR groups, compatible literal operators and one selected action. Check conditions has no effects; Simulate event is a separately labelled fixture demonstration. | A+C. Implements the requested mailbox-rule interaction without changing native terminal input or adding actions. | U-19; UI-022; AUTO-09; A-49–52 |
| D-41 | All predicates inspect one immutable bounded event; missing/incomplete/truncated fields are UNKNOWN. Fire only on TRUE conditions and FALSE/absent exceptions. Terminal blocks close at an explicit settled boundary. | C+D. Negative conditions need a finite complete scope; an unavailable field cannot prove absence and future output remains unknown. | AUTO-09; A-49/50 |
| D-42 | AutomationRuleSet array order is persistent. Stop processing more rules stops lower rows for the same event only after durable action acceptance. The stop flag defaults true for new rules and false for migrated rules. | A+C+D. Provides ordered mailbox-style processing while preserving legacy independent rules, durable effects and revocation. | AUTO-03/09; A-51/52 |


## 5. Proposed defaults collected in one place

| Category | Default |
|---|---|
| Product tenancy | Single local OS user; multiple browser views of that daemon. |
| Workspace layout | Information panel 28%, minimum 240px; terminal minimum 320px; divider 10px; stack below 700px. Artifact readers fill the viewport. |
| Platform scope | Linux/macOS/Windows, independently gated; no upstream binary substitution. |
| Output retention | 8MiB live ring/session; 512MiB complete prefix/session; 4GiB replay/workspace. |
| Artifact retention | 2GiB content/workspace; never silently evict referenced revisions. |
| Input bounds | 256KiB action; 64KiB chunks; 512KiB pending native writes/session. |
| Writer lease | 30 seconds, renew every10; manual draft is a distinct longer-lived reservation. |
| Jev notification | Noul0.95; kind probability0.90; margin0.20; separately valid candidate selection. |
| Jev scheduling | 1 in flight/session; 2 globally; 400ms settling; 16KiB redacted observation; 5s timeout. |
| Rule structure | Three group levels per tree; 24 total conditions across conditions/exceptions; 64 KiB encoded rule; 4,096 characters per literal. |
| Rule matching | New rules are case-insensitive, Jev off, output-block scope and Stop processing more rules on; migrated rules preserve case and prior independent processing. |
| Terminal rule record | 400 ms quiet closes a complete block; 64 KiB UTF-8 or five seconds forces truncated/UNKNOWN text. This collector is separate from Jev scheduling. |
| Correction workflow | 2 correction attempts; 5 prompts; 30 minutes per workflow run across all child check IDs. |
| Initial capacity | 8 live sessions; 100 queued prompts and 256 pending attention notices/session. |
| Historical logs | Exited-session replay retention7days, subject to pins and quotas. |

These values have not been benchmarked. Changing them is a configuration/design revision; dropping immutable ownership, safe dispatch, explicit gaps or unknown outcomes is not a numeric tuning decision.

## 6. Remaining external gates and decision closure

The package does not require a blocking product clarification to proceed with P0. The corrected layout and native-input presentation are established in U-10–U-13 and the current gallery. Full support remains conditional on the following external evidence:

1. Pin runtime/core/provider versions and implement/test the wterm reply-origin and PTY adaptations.
2. Validate each real CLI’s safe prompt-submission/acceptance and exact conversation-resume route; validate source-bound notification delivery without input effects.
3. Establish real browser layout, drag/focus/accessibility and informational-popup/source-navigation behavior across supported sizes.
4. Validate process ownership/stop and raw-byte semantics on each advertised OS.
5. Measure classifier fixtures, runtime capacity and replay/preview performance before choosing release defaults.

If a provider cannot satisfy a required automatic delivery capability, record the failing evidence and seek an explicit scope decision. Do not conceal it behind a different frontend or claim terminal typing proves success.

## 7. Change ledger from concept to specification

| Change | Reason | Outcome |
|---|---|---|
| Removed tmux from all runtime ownership paths. | Explicit user correction. | Direct PTY daemon with explicit recovery contract. |
| Made terminal/information-panel pairing immutable. | User’s central priority and asynchronous multi-session risk. | Stable ownership through tabs, splits, notices and full-viewport artifacts. |
| Corrected our top-session-selector and artifact-in-sidebar interpretation. | The user clarified the intended arrangement; the earlier layout was our error. | Session selector at the bottom with persistent attention; owning artifact tabs directly above each terminal; right panel only for agent/service information. |
| Made artifact selection open the full viewport immediately. | The intended reader covers the terminal and sidebar without an extra expansion step. | Close restores the saved terminal layout, scroll and input; no small preview or terminal drawer. |
| Replaced the earlier answer popup with informational notification and source-terminal navigation. | Latest explicit user correction. | No host answer form, native response dispatch or automatic artifact opening; all answers/approvals stay in the native terminal. |
| Removed the extra prompt field, generic Send/Submit controls, draft-discard control, and native-input helper caption. | The coding-agent terminal already provides native input. | Users type/submit/cancel in the native TUI; takeover preserves text and automation waits for a safe native editor state. All question answers and approvals remain native; the only attention popup is informational. Window takeover is a direct banner action; it exposes no lease administration or draft preview. |
| Separated supported provider hooks from live validated capabilities. | Documentation does not establish integration. | Capability gates and usable fallback routes. |
| Added uncertainty, manual drafts, deduplication and generation fences. | External effects cannot be made atomic with local metadata. | No silent retyping or answer redirection. |
| Defined large-artifact and preview boundaries. | Review is central, and content comes from agent/workspace output. | Immutable capture, full review surface, isolated viewers. |
| Added keyword-only rules and configured program actions. | User explicitly requested both. | Jev-off deterministic triggers; independently owned jobs, status/artifacts, cancellation/timeout and no ambiguous respawn. |
| Expanded rules into conditions, exceptions and ordered actions. | User requested Outlook-style contains/not-contains, AND and other operators. | Nested literal conditions, effects-free testing, honest UNKNOWN handling, complete finite records and accepted-action stop semantics. |
| Added fault/reconnect/resource scenarios and release gates. | Persistence requires explicit loss and capacity behavior. | Implementation-ready contracts without claiming completed runtime tests. |

Revision 1.4 removed the earlier child collector/roster and host question/approval bridge requirements. Revision 1.5 adds the mailbox-style rule builder and bounded evaluation contract without restoring those removed features. Older examples in the accepted-workspace design-history file are not current product requirements. Current gallery scenes and SPEC notification contracts take precedence.


---

<a id="sources"></a>

## Package part: Sources and evidence

Source document: `SOURCES.md`.

# Sources and evidence register

**Access dates:** original baseline 2026-12-04; provider lifecycle references S05–S11 and save/resume references S21–S26 and Outlook interaction references S27–S28 rechecked or added 2026-12-05. These are primary documentation/source references checked during specification work. They establish the documented surface, not successful integration of this application. URLs on moving branches are not dependency pins.

## Primary sources

| ID | Source | What it supports | What it does not establish |
|---|---|---|---|
| S01 | [wterm API reference](https://wterm.dev/api-reference) | Callback/transport surface; combined user-input/host-response callback; generic transport recovery and acknowledgment limits. | A complete persistent session server or an origin-separated adapter already exists. |
| S02 | [wterm configuration](https://wterm.dev/configuration) | Local workspace example, tabs/splits, inactive rendering, recovery behavior and retention choices. | This product must inherit the example’s detached-session expiry. |
| S03 | [Ghostty package](https://wterm.dev/ghostty) and [core/advanced](https://wterm.dev/core) | Bundled terminal core/WASM, headless state access, response queues and loader behavior. | A general verified terminal state serializer/importer. |
| S04 | [wterm source](https://github.com/vercel-labs/wterm), especially [DOM wterm.ts](https://github.com/vercel-labs/wterm/blob/main/packages/@wterm/dom/src/wterm.ts), [ghostty-core.ts](https://github.com/vercel-labs/wterm/blob/main/packages/@wterm/ghostty/src/ghostty-core.ts), and [wasm-bindings.ts](https://github.com/vercel-labs/wterm/blob/main/packages/@wterm/ghostty/src/wasm-bindings.ts) | Current locations of response handling, including DOM-generated geometry replies, and the need to inspect both DOM and core paths. | A pinned tested patch, browser compatibility, or hot upgrade protocol. |
| S05 | [Codex hooks](https://learn.chatgpt.com/docs/hooks) | Documented passive lifecycle/status integration surface; earlier response research is historical only. | Browser answers or a child-agent panel are not active product features. |
| S06 | [Codex app-server](https://learn.chatgpt.com/docs/app-server) | Structured app-server protocol and a remote native TUI route. | Safe simultaneous response ownership by independent clients without compatibility validation. |
| S07 | [Claude Code hooks](https://code.claude.com/docs/en/hooks) | Documented passive lifecycle/tool/status evidence. | It does not enable a host question/approval form in this product. |
| S08 | [Antigravity hooks](https://antigravity.google/docs/hooks) | Pre-tool/lifecycle hooks, tool-call fields, permission-decision semantics and artifact directory metadata. | `allow` means unconditional approval; or that a custom pre-tool gate observes every native permission dialog. |
| S09 | [Antigravity CLI statusline](https://antigravity.google/docs/cli/statusline/) | Agent state, pending confirmation, conversation/transcript and reported subagent/artifact metadata. | Full native worker lineage or a universal question responder. |
| S10 | [Antigravity ACP](https://antigravity.google/docs/cli/acp) and [official CLI codelab](https://codelabs.developers.google.com/build-deploy-embed-agy-agents-cli?hl=en) | Official `agy` CLI and alternate frontend integration surfaces. | ACP can be attached to an arbitrary independently running native TUI with identical semantics. |
| S11 | [Oh-my-pi extensions](https://github.com/can1357/oh-my-pi/blob/main/docs/extensions.md) | Supported extension events, prompt submission and session APIs. | This product collects a child roster or answers built-in dialogs. |
| S12 | [Oh-my-pi RPC](https://github.com/can1357/oh-my-pi/blob/main/docs/rpc.md) | Alternate RPC frontend contract. | RPC is a passive observer of an existing native terminal session. |
| S13 | [TypeSafe Choice](https://docs.typesafe.ai/primitives/choice) | Closed options, selected choice, per-option probabilities and distribution-derived confidence. | Empirically calibrated application accuracy or authorization. |
| S14 | [TypeSafe Noul](https://docs.typesafe.ai/primitives/noul) | Yes-probability question primitive. | An independent second confidence score. |
| S15 | [TypeSafe confidence](https://docs.typesafe.ai/confidence) and [confidence routing](https://docs.typesafe.ai/patterns/confidence-routing) | Meaning/use of returned confidence and probability-based routing. | The proposed notification thresholds are validated on coding-agent terminal data. |
| S16 | [Pre-parsed value extraction](https://docs.typesafe.ai/cookbooks/pre_parsed_value_extraction_cookbook) | Deterministic extraction followed by model selection among exact candidates. | Permission to let model output reconstruct arbitrary executable commands. |
| S17 | [RFC 6265, section 8.5](https://datatracker.ietf.org/doc/html/rfc6265#section-8.5) | Cookie isolation does not follow TCP port boundaries. | A complete local application authentication implementation. |
| S18 | [HTML Standard: iframe sandbox](https://html.spec.whatwg.org/multipage/iframe-embed-object.html#attr-iframe-sandbox) | Sandboxing behavior, opaque origins and same-origin/script escape concerns. | Any untested preview composition is safe by default. |
| S19 | [node-pty](https://github.com/microsoft/node-pty), [Unix terminal source](https://github.com/microsoft/node-pty/blob/main/src/unixTerminal.ts), [Windows terminal source](https://github.com/microsoft/node-pty/blob/main/src/windowsTerminal.ts), and [Windows PTY agent](https://github.com/microsoft/node-pty/blob/main/src/windowsPtyAgent.ts) | Platform PTY surface, asynchronous write behavior, platform-specific output decoding. | `write()` returning means complete OS delivery or agent acceptance. |
| S20 | [wterm WebMCP documentation](https://wterm.dev/webmcp) | Documented distinction between typing and submitting, mode-aware input and paste behavior. | This application needs WebMCP or can use typing as a universal permission responder. |
| S21 | [Oh-my-pi issue #14351](https://github.com/can1357/oh-my-pi/issues/14351) | Historical research on a proposed public live-state snapshot; closed not planned. | The proposed API exists. The host subagent feature is now removed. |
| S22 | [tmux-resurrect](https://github.com/tmux-plugins/tmux-resurrect) and [restoring programs](https://github.com/tmux-plugins/tmux-resurrect/blob/master/docs/restoring_programs.md) | Saving/restoring arrangement, cwd, focus and configured restart behavior as a product analogy. | OS memory resurrection, this application's implementation or a tmux dependency. |
| S23 | [Codex CLI reference](https://developers.openai.com/codex/cli/reference/) (redirects to [developer commands](https://learn.chatgpt.com/docs/developer-commands?surface=cli)) | Native exact-ID resume and explicit cwd options; local help additionally inspected. | A live resume/identity-verification test passed in this workspace. |
| S24 | [Claude Code CLI reference](https://code.claude.com/docs/en/cli-reference) | Native --resume by session identity; --continue selects recent history and is not the specified exact restore route. | A live restored process or its pending tool state is identical to the old process. |
| S25 | [Agy resume](https://antigravity.google/docs/cli/commands/resume/) | Startup --conversation with full native ID; recent-conversation shortcuts have different fallback semantics. | Missing history may silently count as a restored conversation. |
| S26 | [Oh-my-pi session switching](https://github.com/can1357/oh-my-pi/blob/main/docs/session-switching-and-recent-listing.md), [session operations](https://github.com/can1357/oh-my-pi/blob/main/docs/session-operations-export-share-fork-resume.md) and [session format](https://github.com/can1357/oh-my-pi/blob/main/docs/session.md) | Full-ID/exact-file --resume and native history identity; --restore can continue/retry unfinished work and is excluded from ordinary workspace restoration. | A prefix is an unambiguous exact ID, or a live resume round trip was performed here. |
| S27 | [Manage email messages by using rules in Outlook](https://support.microsoft.com/en-us/outlook/mail/manage-email-messages-by-using-rules-in-outlook) | Familiar user interaction of conditions, actions, exceptions and independently managed rules. | This application's terminal fields, nested Boolean grammar, truth semantics or runtime implementation are provided by Outlook. |
| S28 | [Stop processing more rules in Outlook](https://support.microsoft.com/en-us/outlook/mail/stop-processing-more-rules-in-outlook) | Ordered-rule interaction and a stop-processing control as the requested mailbox analogy. | Our durable acceptance/stop ledger, source generations or terminal record completeness rules are Microsoft behavior or already implemented. |

The adapter annex uses its own local S1–S10 reference labels. Those labels are scoped to that annex and have an explicit source list. Terminal/UX annexes also include direct source links. The S01–S28 labels above apply to SPEC.md and the package overview.

## Local source inspection

The specification work inspected the available Codex executable help, which reported `0.172.0-alpha.2`, and a locally available `codex-0.167.0` SDK audit tree. The executable help exposed remote/native-TUI-related options. This establishes only the observed CLI surface in that environment. It does not choose a minimum supported public version and did not launch a conversation or submit an approval.

Package validation inspected the HTML/JavaScript mockups and document contracts. Browser rendering was not executed: the inspected Chromium wrapper had no usable browser binary. Pure model checks are recorded separately and do not substitute for browser or provider integration tests.

## Evidence classes

| Class | Meaning in this package |
|---|---|
| User-established | Direct requirement or subsequent correction from the user. |
| Source-verified | Checked current primary documentation or source code. |
| Locally observed | A concrete local command/file inspection performed during this work. |
| Design-derived | A contract introduced to make the stated product requirements coherent. |
| Proposed default | A reference choice that can change without dropping a user requirement. |
| Fixture-validated | A property exercised by the supplied synthetic mockup/schema checks. |
| Runtime-unvalidated | Requires implementation and live platform/provider/browser testing. |

Native question/approval bridge and subagent collector research is retained only as source history; those product features were explicitly removed. No fact is promoted from documented to runtime-validated solely because it appears in a mockup. The release compatibility matrix must include exact executable, adapter, configuration, OS and fixture digests, with evidence for each enabled capability.

The revision 1.5 rule AST, finite record collector, three-valued matching, exception suppression, effects-free test path and durable ordered evaluation are design-derived contracts. Microsoft sources support the interaction analogy only; their documentation does not validate this product’s terminal automation. Supplied fixtures establish only the properties actually exercised and recorded in evidence/validation.json.

## Version and source drift

Before implementation pins dependencies, recheck the decision-critical surfaces: wterm input/reply origins and serializers; node-pty buffering and Windows decoding; provider passive status semantics and exact native-conversation resume; Oh-my-pi prompt submission; and Jev request/response shapes. New documentation may reduce the required adaptations, but does not remove their acceptance tests.

The source register deliberately contains no unofficial product lookalike domains, third-party capability summaries, or claims inferred from model names.


---

<a id="review"></a>

## Package part: Review and readiness

Source document: `REVIEW.md`.

# Review, corrections, and readiness

**Revision:** 1.5, 2026-12-05. **Verdict:** Automation now uses the requested Outlook-style condition/exception builder, with positive and negative text checks, nested AND/OR groups, rule order and stop-processing behavior. The right panel contains owning-session and service information; subagent lists and host question/approval forms remain removed. Automation may show a notification and switch to the triggering native terminal. Save session and automatic startup restoration remain required. This package specifies and demonstrates behavior; it is not a running terminal service.

## 1. Review scope

Review covers the source specification, current contracts and fixtures, interactive gallery, and preservation of the user's accepted terminal/artifact layout. ACCEPTANCE.md distinguishes required runtime results from checks completed on the specification and mockup. Earlier research about native question-response bridges or child-agent telemetry does not create a current product requirement.

The implementation must keep normal prompts, questions, approvals and native settings in the coding agent's terminal. Keyword and optional Jev detection may produce attention signals. An attention signal is sufficient to notify and select its source terminal; it does not need a parsed question form or a native answer callback.

## 2. Material findings and corrections

| Finding | Failure path | Current design |
|---|---|---|
| Wrong control placement | Artifact previews compete with the right panel; extra input duplicates the terminal. | Artifact tabs sit directly above their terminal and open across the entire app. The bottom selector owns session attention. The resizable right panel contains status, progress and service/job information only. |
| Misleading subagent roster | Independent sessions or invented children appear under Codex. | Remove the subagent list entirely. Each panel identifies its owning session. Other coding agents remain separate terminal sessions. |
| Simulated question mistaken for working integration | A sample question card suggests a generic browser-to-agent answer bridge exists. | Remove Needs your answer cards, question choices and approval/answer submission controls. The attention popup only notifies; the native terminal handles the response. |
| Notification switches the wrong terminal | An asynchronous event follows the currently selected tab. | Pin the action to its trigger's source session and generation; validate that identity before selecting the terminal. Never redirect a stale action to a replacement process. |
| Notification changes agent input | Focus/dismiss is treated as a response or input takeover. | Notification display, navigation and dismissal send no PTY bytes and acquire no writer lease. A read-only terminal keeps its existing Take control action. |
| Duplicate or stale attention | Repaint, reconnect history or repeated delivery reopens the same popup. | Use stable trigger/action identities, stream cursors, expiry and rule authority. Historical output and restored snapshots never create fresh automation occurrences. |
| Single-keyword editor cannot express intent | A rule cannot combine required text, alternative phrases and exclusions. | Named conditions and exceptions use explicit ALL/ANY groups and typed operators. Editing and test traces display the same saved expression tree. |
| Negative condition matches unavailable data | Missing, partial or truncated output is treated as an empty string and passes Does not contain. | Evaluate one immutable event record with true/false/unknown results. An absent or untrustworthy field is unknown; an unknown exception prevents an action. |
| Conditions accidentally span different events | One condition reuses earlier output from another block, session or generation. | All predicates share one pinned evaluation record. New output-block rules and migrated logical-line rules keep explicit boundaries and never scan old scrollback on enable/reconnect. |
| Rule ordering changes unrelated work | Stop-processing suppresses all future events or reordering mutates an already accepted action. | Process an ordered rule snapshot per event. Stop applies only after an eligible action is accepted, to lower rules for that event. Reordering affects future evaluations. |
| A pending classifier ignores a rule change | A frozen rule resumes after it was disabled, deleted or edited. | Recheck current rule existence, enabled state and revision/authority before accepting the action. Off then On does not revive a suspended occurrence's revoked authority. |
| Artifact navigation loses position | Switching to a terminal destroys the user's reading state. | Preserve selected revisions and reading positions so the user can reopen them. Attention does not invent artifact associations or replace revisions. |
| Save is confused with process checkpointing | Restart is represented as continuing old process memory. | Save workspace metadata and exact native conversation references. Reattach a verified live process or create a new generation through a supported native resume path. Missing history/cwd produces an explicit per-terminal result. |
| Concurrent startup duplicates agents | A second browser or lost spawn receipt launches the same saved session again. | Persist restore intent and operation identity; reconcile live ownership and prior attempts. An ambiguous spawn remains unknown instead of being retried automatically. |
| Restored history repeats effects | Saved terminal output retriggers prompts, scripts or popups. | Saved layout and retained output restore presentation only. Existing jobs reconcile; old prompt actions, notifications and program attempts never replay as new work. |
| Uncertain automated input duplicates work | Lost receipt creates a fresh prompt attempt or delayed Enter. | Durable action/attempt/step identity and the input arbiter preserve uncertainty; reconnect does not authorize resend. |
| Program launch is coupled to terminal readiness | A configured script waits on an unrelated agent prompt or is typed into the PTY. | Run program uses a separate supervised job with literal executable/argv/cwd/timeout and source-owned output artifacts. |
| Terminal replay creates replies or false readiness | Browser and server both answer queries, or a partial output tail is accepted as complete state. | One response owner, origin-aware handling, bounded write admission, complete compatible replay or an explicit unavailable state. |
| Preview crosses into management authority | Artifact content reuses management credentials or becomes an instruction. | Isolated preview origins/sandboxes, bounded parsing and immutable artifact capture keep content separate from host controls. |

## 3. Current product contract

The product header provides New session, Save session and Automation. Native agent settings remain inside the terminal. Automation lists named, ordered rules with Add, Edit, Save/Cancel, On/Off, Move up/down and Delete. A rule has conditions, optional exceptions and one selected action. ALL (AND) and ANY (OR) groups combine text and captured metadata checks; Contains and Does not contain are ordinary operators. The action is a registered agent prompt, a separate program job, or **Show popup and switch to terminal**. Deterministic conditions work with Jev off. Testing sample data shows condition results without dispatching an action; the gallery's explicit simulation control demonstrates effects using local fixtures.

The notification action may select a terminal inside the open application. It does not promise to foreground an inactive operating-system/browser window, start a missing agent, take input ownership, or answer a native request. Dismissal concerns the notice only.

Save session captures all open-session metadata and layout in one committed snapshot. Startup selects the latest valid save and restores its view around verified live sessions or explicit native resume outcomes. The implementation uses its own daemon and storage; tmux and tmux-resurrect are references for the requested behavior, not dependencies.

## 4. Completed package checks

The reproducible counts and outcomes are recorded in `evidence/validation.json`. Validation checks the active JSON schemas and positive/negative fixtures, document registries and links, JavaScript syntax and offline resources. The mockup validator exercises the state model and actual render functions/click handlers in a lightweight DOM harness.

The focused behavior checks cover condition/exception CRUD, nested Boolean evaluation, positive and negative operators, unknown fields, explicit completeness, encoded size limits, ordered processing, stop behavior, pending-classifier revocation and legacy rule migration. Render-function checks exercise add/remove groups, independent exceptions, unary-operator value controls, order buttons, unsaved-draft testing and effects-free condition traces. They also cover removal of subagent and answer controls, correct source-terminal selection, notification dismissal without native input, simulated program jobs and source-owned artifacts, and Save session followed by startup restoration. Existing bottom session tabs, full-viewport artifacts, native-only input/settings and input takeover behavior remain covered. Archive creation verifies ZIP CRC integrity and records content hashes.

The DOM harness does not render browser geometry, run an actual PTY, or validate a native CLI's resume behavior. The gallery and inline preview use illustrative local data. Gallery-only simulation controls are not proposed product navigation.

## 5. Explicitly not executed

- Real browser rendering, pointer/keyboard geometry or screen-reader testing. The inspected Chromium wrapper had no usable browser binary.
- Real native agent conversations, automated prompt acceptance or exact native conversation-resume round trips.
- A running direct-PTY daemon, operating-system process supervision, durable save/restore crash recovery, terminal replay or native provider patches.
- Real script execution, process cancellation, timeout or spawn-outcome reconciliation. The mockup job controls mutate simulated state.
- Jev requests, measured classifier accuracy/latency/cost, runtime benchmarks or cross-platform release packaging.

The PDF view is a representative mockup rather than a PDF renderer. No native prompts, answers, approvals, terminal commands or program jobs were submitted by the gallery checks. Native response bridges and subagent rosters are outside the current design, so they are not release gates.

## 6. Next implementation evidence

Implement the direct-PTY transport and session daemon, then prove reply-origin separation, raw-byte handling, bounded admission and complete replay on one supported platform. Build notification/focus automation with source-scoped event identities, then implement durable snapshots and provider-specific native resume. Validate automatic prompt submission separately from notification actions and program jobs. The relevant G-01–G-08 gates in SPEC.md remain required before claiming those runtime capabilities.


