# Week 10 — User Interaction & Integration Testing (DMIT2504)

A complete 2-hour instructor-led session package. After participating,
students should be able to:

1. Implement automated testing for user interaction in a Flutter application
2. Implement integration testing for a Flutter application

## What's in here

| File | What it is |
|---|---|
| `slides.html` | The presentation deck — open in any browser. `←`/`→` to navigate, `N` toggles speaker notes, `D` toggles light/dark, `#n` in the URL deep-links to slide *n*. Fully self-contained, works offline. |
| `slides.md` | The same deck as [Marp](https://marp.app) Markdown, with speaker notes in HTML comments — edit this if you prefer Markdown tooling, or export to PPTX/PDF with `marp slides.md`. |
| `INSTRUCTOR_GUIDE.md` | Minute-by-minute run sheet, pre-class checklist, per-activity walkthroughs, debugging table, discussion answer keys, checkpoint quiz answers, and contingency plans. |
| `demo/` | **Task Tracker** (`task_tracker`) — the finished code-along project: a Material 3 task list whose features map one-to-one onto `enterText`, `tap`, and `drag`, with four widget interaction tests and one end-to-end integration test. Verified: analyzer clean, all host tests passing. |

## Session shape (120 min)

1. **Recap & concepts** (15 min) — `WidgetTester` interaction methods, the `pump()` rule
2. **Activity 1** (30 min, code-along) — write interaction tests for Task
   Tracker: `enterText` a title, `tap` Add and a checkbox, `drag` a task
   away, `pump()` between every act and assert
3. **Concepts** (10 min) — integration testing, testing pyramid, the `integration_test` package
4. **Activity 2** (30 min, code-along) — one end-to-end journey
   (add → complete → delete) on an emulator/device
5. **Discussion** (15 min) — why this is hard without robust mocking
6. **Discussion** (10 min) — alternatives: test environments, QA processes
7. **Summary** (5 min), then remaining time goes to project proposal work

## Resources

- *Flutter for Beginners*, Chapter 11
- [Tap, drag, and enter text](https://docs.flutter.dev/cookbook/testing/widget/tap-drag)
- [An introduction to integration testing](https://docs.flutter.dev/cookbook/testing/integration/introduction)
- `week_10_integration_test.zip` (course LMS)
