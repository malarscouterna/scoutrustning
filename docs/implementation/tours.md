# Guided tours

## Status

Design only. Nothing is implemented.

## Purpose

Show new users where things are in the interface. Tours do not replace the user
guide ([guide.md](../guide.md)):

- **Tours show where things are.**
- **The guide explains how they work** - approval, item assignment,
  notifications and other rules that do not fit in a popover.

## Library

[driver.js](https://github.com/nilbuild/driver.js) **1.14.0** (latest on npm
when this was written, 2026-12-26), MIT, no dependencies, framework-agnostic.
Check for a newer release before implementing.

Intro.js was ruled out (AGPL or paid). Shepherd.js was not pursued: secondary
sources disagreed about its licence.

Options used by this design (present in the 1.14.0 type definitions):

| Option | Use |
|---|---|
| `disableActiveInteraction: true` | The highlighted element cannot be used during a tour |
| `skipMissingElement` | Skip a step whose element is not in the DOM |
| `onDestroyed` | Record that the tour was finished or dismissed |
| `nextBtnText`, `prevBtnText`, `doneBtnText`, `progressText` | Translated button texts |

`skipMissingElement` does not cover elements that exist but are hidden (for
example by a responsive breakpoint). Filter the steps to visible elements
before starting the tour.

The package also ships `checklist` and `hints` modules. The first version does
not use them.

Mobile behaviour, keyboard use and screen reader support have not been
verified. Verify them before committing to the library.

## Rules

1. **A tour never creates or changes data.** No temporary bookings, no sample
   records in the database, no clicks on the user's behalf.
2. **Anchors are `data-tour="..."` attributes.** Never CSS classes, ids used
   for other purposes, or visible text.
3. **Short tours**, 3-5 steps, one per page or view.
4. **One definition module** in `web/src/lib/`, with all texts in the sv/en
   message files.
5. **Browser only.** Import driver.js on mount and destroy the tour on
   navigation.

## Saving status

Status is stored per user. Users are stored per group, so a user in two groups
may be offered a tour in each, which suits roles that differ between them.

Proposed: `users.tour_state jsonb`, one entry per tour id:

```json
{ "dashboard": { "version": 1, "outcome": "completed", "at": "2027-01-10T12:00:00Z" } }
```

`outcome` is `completed` or `dismissed`. Closing a tour halfway counts as
dismissed. The API only reads and writes the caller's own state.

**Demo mode** (and dev mode) stores the same structure in `localStorage`
instead. Personas are shared, so server-side state would let one visitor
dismiss a tour for everyone.

## When tours are offered

A tour is never started automatically. The user gets a small "Want a quick
tour?" prompt.

| Situation | Behaviour |
|---|---|
| Never seen | Prompt on first arrival at the page or view |
| Completed or dismissed | Never prompted again for that version |
| Tour has a new version | A quiet "What's new" link showing only the new steps |
| User gains a role | Manager tours have their own ids, so they are offered then |
| No step has a visible target | Nothing is shown or saved |
| User wants to see it again | Replay from the guide page, any number of times |

- At most one prompt per visit.
- No prompt while a dialog is open or a checklist is partly done.

### Views that need a real booking

Editing, pickup and return only exist when there is a booking to act on. Their
tours are offered the first time the user arrives there for real.

"Show me" on the guide page for such a tour:

- if the user has a suitable booking, offers to go to it;
- otherwise opens the guide section and says the tour will be offered next time.

Demo mode is where the whole flow can be practised freely.

Opening the pickup list does not change a booking (the first ticked item does),
so a tour of that view is safe.

## Updates

Each tour has an integer `version`, and each step records the version it was
added in (`since`).

- Raise the version by hand, only when returning users should hear about a
  change.
- Moving or restyling a control is not a reason.
- "What's new" shows the steps with `since` greater than the stored version.

A test must fail if a tour definition names a `data-tour` anchor that no longer
exists in the source. Without it, tours break silently.

## Fit with the user guide

- The guide page is the hub: sections with a matching tour get a "Show me"
  button.
- Once a tour works, trim the "click here" text in that section. Keep the
  explanations.
- The guide is currently Swedish only, while tours are in both languages.

## Implementation phases

1. Migration, API for reading and writing own tour state, demo-mode storage.
2. Tour module, prompt component, anchor test.
3. Dashboard and booking creation tours.
4. "Show me" buttons on the guide page.
5. Booking editing, pickup, return and manager tours.

## Open question

Should users be able to turn off all tour prompts? Proposed: yes, a single
setting on the profile. Not yet decided.
