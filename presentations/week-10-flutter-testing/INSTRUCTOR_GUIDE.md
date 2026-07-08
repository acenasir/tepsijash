# Instructor guide — Week 10: User Interaction & Integration Testing

**Course:** DMIT2504 · **Length:** 2 hours · **Format:** instructor-led
code-alongs + discussions

**Learning outcomes.** After participating in this session, students
should be able to:

1. Implement automated testing for user interaction in a Flutter application
2. Implement integration testing for a Flutter application

**Materials**

- `slides.md` / `slides.html` — the deck (HTML deck opens in any browser;
  `←`/`→` navigate, `N` toggles speaker notes, `D` toggles theme)
- `demo/` — the finished **Task Tracker** project (`task_tracker`)
- Students need: Flutter SDK, an editor, and an **Android emulator or
  physical device** (required for Activity 2 only)

## The demo app: Task Tracker

A small, real-looking Material 3 task list. Three interactions — each one
maps to a `WidgetTester` method the session teaches:

| The user… | The test does… |
|---|---|
| Types a task title into the field | `tester.enterText(find.byKey(Key('newTaskField')), …)` |
| Taps **Add** / taps a checkbox | `tester.tap(…)` |
| Swipes a task left to delete it | `tester.drag(…, Offset(-500, 0))` |

The app also has visible state to assert on: the empty-state message
(*"No tasks yet"*), the strikethrough on completed tasks, and the
progress label in the app bar (*"2 of 3 done"*).

```
demo/
  lib/
    main.dart                  TasksApp — MaterialApp + theme
    models/task.dart           Task (title, isDone)
    screens/tasks_screen.dart  state + input row + list + empty state
    widgets/task_tile.dart     Dismissible + CheckboxListTile
  test/
    task_test.dart             one unit test (for the pyramid recap)
    tasks_screen_test.dart     Activity 1 — four interaction tests
  integration_test/
    app_test.dart              Activity 2 — one end-to-end journey
```

The whole suite is verified: `flutter analyze` is clean and
`flutter test` passes (5 tests). The integration test additionally needs
a device.

---

## Pre-class checklist

- [ ] Post the starter zip to the LMS (the demo **without** `test/tasks_screen_test.dart`
      and without `integration_test/` — see "Starter state" below)
- [ ] `flutter test` passes in `demo/` on the classroom machine
- [ ] `flutter test integration_test/app_test.dart` passes on the
      classroom machine **with the emulator running**
- [ ] Emulator created and **booted before class** — cold boots eat
      5 minutes of Activity 2
- [ ] Know your projector: code slides assume the room can read a
      14pt-equivalent mono font

### Starter state (what students begin with)

Students receive the **complete app** (`lib/` exactly as in `demo/`) plus
`test/task_test.dart`, but **no widget tests and no integration test** —
the session is about writing tests, not building UI. To produce the
starter from `demo/`: delete `test/tasks_screen_test.dart` and the
`integration_test/` directory, and remove `integration_test` from
`pubspec.yaml` (students add it back in Activity 2, Step 2).

---

## Run sheet

| Clock | Min | Segment | Slides |
|---|---|---|---|
| 0:00 | 10 | Welcome, recap, objectives, roadmap | 1–4 |
| 0:10 | 5  | Concepts: WidgetTester interactions, `pump()` | 5–6 |
| 0:15 | 30 | **Activity 1** — interaction tests code-along | 7–14 |
| 0:45 | 10 | Concepts: integration testing, pyramid, package | 15–18 |
| 0:55 | 30 | **Activity 2** — integration test code-along | 19–27 |
| 1:25 | 5  | Buffer / catch-up (builds are slow) | — |
| 1:30 | 15 | **Discussion 1** — the mocking problem | 28–31 |
| 1:45 | 10 | **Discussion 2** — alternatives: environments & QA | 32–33 |
| 1:55 | 5  | Summary, resources | 34–35 |
| 2:00 | —  | Remaining time: project proposal work | 35 |

Timing pressure valve: if Activity 2 builds run long, start Discussion 1
while builds finish — it needs no computer.

---

## Segment notes

### 0:00 — Opening (10 min)

- Tell students to **start their emulators booting now** so they're warm
  by 0:55.
- Recap orally (cold-call): What does `find.text()` return? What do
  `findsOneWidget` / `findsNothing` mean? What does `pumpWidget` do?
- Frame the day: two code-alongs, two discussions, then proposal time.

### 0:10 — Concepts: interaction testing (5 min)

- The `WidgetTester` is a **robot user**: `tap()`, `enterText()`,
  `longPress()`, `drag()`, `fling()`.
- Hammer the one rule: **in tests, frames don't render themselves.**
  `setState` schedules a rebuild; `await tester.pump()` draws it.
  This is the #1 bug of the day — say it before they hit it.

### 0:15 — Activity 1: interaction tests (30 min)

Lead the class through, typing live. Wait for the room at each ✋.

1. **Tour the app** (5 min): everyone runs `flutter pub get` then
   `flutter run`. Add two tasks, check one off, swipe one away — every
   behavior demonstrated by hand is what the tests will automate.
   Point out the `Key('newTaskField')` and `Key('addTaskButton')` in
   `tasks_screen.dart` and why keys beat `find.byType` (stable handles
   that survive a redesign).
   ✋ Everyone has run the app.
2. **Step 1 — harness + empty state** (5 min): create
   `test/tasks_screen_test.dart`, write the `pumpTasksScreen` helper
   (ask *why* the `MaterialApp` wrapper), then the first test:
   `find.text('No tasks yet')` → `findsOneWidget`. Run it.
   ✋ Everyone green on a no-interaction test first — this isolates
   environment problems before interactions muddy the water.
3. **Step 2 — enterText + tap** (8 min): the "create a task" test.
   Three assertions: the task text exists, the empty state is gone, the
   progress label reads `0 of 1 done`. Run:
   `flutter test test/tasks_screen_test.dart`.
4. **Step 3 — tap the checkbox** (5 min): add a task, then
   `tester.tap(find.byType(Checkbox))`, `pump()`, assert `1 of 1 done`.
5. **Step 4 — drag to dismiss** (7 min):
   `tester.drag(find.text(…), const Offset(-500, 0))` then
   **`pumpAndSettle()`** — the `Dismissible` animates out over many
   frames. Assert the task is gone and the empty state is back.
   ✋ All four tests green.
6. **Break it on purpose** (if time): delete the `pump()` in Step 2 and
   re-run; then swap Step 4's `pumpAndSettle()` for `pump()` and re-run.
   Reading those two failures aloud teaches more than the passes.

**Debugging over shoulders — the usual suspects**

| Symptom | Cause |
|---|---|
| After-tap `expect`s fail, no error | Missing `await tester.pump()` |
| "No Directionality widget found" | Widget pumped without `MaterialApp` |
| Dismiss test fails mid-animation | `pump()` where `pumpAndSettle()` is needed |
| `drag()` does nothing | Wrong direction — `DismissDirection.endToStart` needs negative dx |
| Finder never matches | Text must match exactly: `'0 of 1 done'` |
| Weird async errors | A missing `await` on `tap`/`drag`/`pump` |

### 0:45 — Concepts: integration testing (10 min)

- Definition: testing **the application itself, inclusive of all its
  parts** — a.k.a. **end-to-end** testing.
- Pyramid + trade-off table: integration tests run **on a device**, are
  slow, but give the most confidence.
- Seed the later discussion: *"If they give the most confidence, why not
  write only integration tests?"* Take two answers, don't resolve it yet.
- Good news: `integration_test` uses the same `flutter_test` API — they
  already know 90% of it.

### 0:55 — Activity 2: integration test (30 min)

1. **Recall `main.dart`** (3 min): the test will pump `TasksApp` — the
   whole app, exactly as a user launches it.
2. **Add the package** (5 min):
   ```sh
   flutter pub add 'dev:integration_test:{"sdk":"flutter"}'
   ```
   PowerShell quoting fallback — edit `pubspec.yaml` by hand:
   ```yaml
   dev_dependencies:
     integration_test:
       sdk: flutter
   ```
3. **Files** (4 min): create `integration_test/` **at the same level as
   `lib/`** (the name matters), then `integration_test/app_test.dart`.
4. **Test code** (12 min): first line of `main()` is
   `IntegrationTestWidgetsFlutterBinding.ensureInitialized();`. Then one
   `testWidgets` that pumps **`const TasksApp()`** and replays the whole
   journey: empty → type + Add → `0 of 1 done` → check off → `1 of 1
   done` → swipe away → empty again. Ask the room: *what's different
   from this morning's tests?* (the binding + pumping the whole app;
   everything else identical). Also name the shift in mindset: widget
   tests covered the journey **piecewise**; the integration test runs it
   as **one continuous user story**.
5. **Run it** (6 min + build time):
   ```sh
   flutter test integration_test/app_test.dart
   ```
   Emulator running or device connected. Students watch the field get
   typed into, the checkbox tick itself, and the task swipe away. First
   build takes minutes — start it, then move to the comparison slide /
   Discussion 1 while it churns.

**Contingencies:** emulator won't boot → pair students up; classroom
demo machine fails → the finished project in `demo/` is the fallback;
whole lab's emulators are broken → run it once on the projector, students
follow, and Activity 2 becomes writing the code + the comparison table
(outcome still met if they've written the test).

### 1:30 — Discussion 1: hard without robust mocking (15 min)

Prompt sequence:

1. *"Task Tracker has no network, no database, no login. What would
   happen to these tests if it did?"* — collect answers.
2. Round-robin against **their project proposals**: every group names one
   real dependency their app will have (API, DB, auth, GPS, camera, time).
3. Draw out the failure modes:
   - **Flaky**: network weather decides pass/fail → people stop trusting,
     then stop running, the suite. A test you don't trust is worse than
     no test.
   - **Slow**: real round-trips × every test × every CI run.
   - **Destructive**: tests that hit real systems mutate real data
     ("the test ordered 400 pizzas").
   - **Unreproducible**: server data changed overnight; yesterday's pass
     is today's fail.
   - **Expensive**: paid APIs, rate limits, CI minutes.
4. Name the standard answer: **dependency injection + mocks/fakes**
   (`mockito`/`mocktail`, `http.MockClient`, in-memory DBs) — and its
   limit: **mock drift** (the mock still returns `name`; the API renamed
   it `fullName`; tests green, production broken). Robust mocking is a
   design discipline — code must be *structured* for substitution — not
   a library import. Implementation is beyond today's scope; the goal is
   recognition and vocabulary. Concrete hook back to the demo: imagine
   `TasksScreen` saved to a REST API — what would `_addTask` need to look
   like for a test to substitute the network? (Answer shape: the API
   client passed in, not constructed inside.)

### 1:45 — Discussion 2: alternatives (10 min)

Steer toward two families:

- **Test environments**: dev → staging/QA → prod; integration tests point
  at staging, never prod; seeded/resettable data; sandbox APIs (Stripe
  test mode, PayPal sandbox, Firebase Emulator Suite); local backends in
  Docker.
- **QA processes**: manual test plans for critical paths; exploratory
  testing; UAT sign-off; beta channels (TestFlight / Play internal
  testing); CI running unit+widget tests per push and integration tests
  nightly on device farms (Firebase Test Lab).

Closing line: *automation doesn't replace process — automated tests plus
a QA process is a release you can defend.*

### 1:55 — Summary & proposal time

- Recap the four beats: WidgetTester interactions + `pump()`;
  integration = whole app on a device; `integration_test` package and
  directory; mocking/environments/QA make it sustainable at scale.
- Remaining time is **project proposal work**. Circulate; push each
  group to write into their proposal one widget test and one integration
  test they commit to, and what they'd have to mock or fake.

---

## Checkpoint quiz answer key

**Activity 1 checkpoint (slide 14)**

1. *Why `find.byKey(Key('newTaskField'))` instead of
   `find.byType(TextField)`?* — `byType` works until the screen grows a
   second `TextField`; a `Key` is a stable, unambiguous handle that
   survives redesigns.
2. *Why did Step 4 need `pumpAndSettle()`?* — the `Dismissible` animates
   out over many frames; `pumpAndSettle()` keeps rendering frames until
   the UI stops changing. A single `pump()` catches it mid-animation.
3. *What breaks without `pump()` after tapping Add?* — the frame after
   `setState` is never rendered, so all three assertions see the old UI.

**Activity 2 checkpoint (slide 27)**

1. *What does `ensureInitialized()` do?* — initializes the integration
   test binding so the test drives a real app instance on the device and
   reports results back to the host.
2. *Why does this one need an emulator?* — integration tests build,
   install, and run the actual app on a target device; widget tests run
   headless on the host with a simulated canvas.
3. *What if the app had network/DB/auth?* — open question; harvest the
   answers as the bridge into Discussion 1.

---

## Resources

- *Flutter for Beginners*, Chapter 11
- https://docs.flutter.dev/cookbook/testing/widget/tap-drag
- https://docs.flutter.dev/cookbook/testing/integration/introduction
- `demo/` — the finished Task Tracker project (post as the week's zip)
