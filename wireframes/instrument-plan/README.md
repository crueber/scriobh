# Instrument mockups (reference)

Static mockups of every screen of Scríobh in the Instrument design, drawn before the build. They are a reference for judging a built screen, not the contract: the plan is [docs/plans/INSTRUMENT.md](../../docs/plans/INSTRUMENT.md) and the look is [docs/DESIGN.md](../../docs/DESIGN.md), and where a mockup and DESIGN.md differ, DESIGN.md wins (for example, a suggestion is turned down with Dismiss, and the page keeps today's prose defaults until the owner decides).

- `mockups/0-kit/kit.html`: every component on one page.
- `mockups/1-write-page/` to `mockups/9-editor-mode/`: the families. Each has its screens, a `family.css` and a `NOTES.md` (the screens with their feature ids, the decisions, what was not drawn, kit requests, and landing on the code).
- `kit/instrument.css`: the shared stylesheet. It loads the app's own fonts from `web/static/fonts/`.
- `INVENTORY.md`: the 335 features and states, each with its route or template and where it lives in Instrument.

Open any page in a browser; each draws light and dark at 1440 px and at 390 px. The screenshots the notes mention (`shots/`, and `today/` for the app as it was) are not committed.
