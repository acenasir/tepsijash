# Instructor guide — Week 10: User Interaction & Integration Testing

**Course:** DMIT2504 · **Length:** 2 hours · **Format:** instructor-led
code-alongs + discussions

**Learning outcomes.** After participating in this session, students
should be able to:

1. Implement automated testing for user interaction in a Flutter application
2. Implement integration testing for a Flutter application

**Materials**

- `slides.md` / `slides.html` — the deck (HTML deck opens in any browser;
  press `?` in it for presenter shortcuts)
- `demo/` — the finished code-along project (`week_10_testing`)
- Students need: Flutter SDK, an editor, and an **Android emulator or
  physical device** (required for Activity 2 only)

---

## Pre-class checklist

- [ ] Post the starter zip (`week_10_integration_test.zip`) to the LMS
- [ ] `flutter test` and `flutter test integration_test/app_test.dart`
      pass in `demo/` on the classroom machine
- [ ] Emulator created and **booted before class** — cold boots eat
      5 minutes of Activity 2
- [ ] Roll the demo back to the *starter state* for the live code-along
      (see "Starter state" below), or keep a second copy at the finished
      state as your safety net
- [ ] Know your projector: code slides assume the room can read a
      14pt-equivalent mono font

### Starter state (what students begin with)

`lib/models/user.dart` and `pubspec.yaml` as in `demo/`, but:

- `lib/widgets/user_widget.dart` is the **stateless** Week 9 version
  (always shows name/email, no button)
- no `test/user_widget_test.dart` interaction test (or only the static
  Week 9 assertions)
- no `integration_test/` directory, no `integration_test` dependency
- `lib/main.dart` can be anything runnable; you'll rewrite it in Activity 2

Stateless starter for `user_widget.dart`:

```dart
import 'package:flutter/material.dart';
import 'package:week_10_testing/models/user.dart';

class UserWidget extends StatelessWidget {
  const UserWidget({required this.user, super.key});

  final User user;

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        Text('Name: ${user.name}'),
        Text('Email: ${user.email}'),
      ],
    );
  }
}
```

---

## Run sheet

| Clock | Min | Segment | Slides |
|---|---|---|---|
| 0:00 | 10 | Welcome, recap, objectives, roadmap | 1–4 |
| 0:10 | 5  | Concepts: WidgetTester interactions, `pump()` | 5–6 |
| 0:15 | 30 | **Activity 1** — user interaction test code-along | 7–14 |
| 0:45 | 10 | Concepts: integration testing, pyramid, package | 15–18 |
| 0:55 | 30 | **Activity 2** — integration test code-along | 19–25 |
| 1:25 | 5  | Buffer / catch-up (builds are slow) | — |
| 1:30 | 15 | **Discussion 1** — the mocking problem | 26–28 |
| 1:45 | 10 | **Discussion 2** — alternatives: environments & QA | 29–30 |
| 1:55 | 5  | Summary, resources | 31–32 |
| 2:00 | —  | Remaining time: project proposal work | 32 |

Timing pressure valve: if Activity 2 builds run long, start Discussion 1
while builds finish — it needs no computer.

---

## Segment notes

### 0:00 — Opening (10 min)

- Tell students to **start their emulators booting now** so they're warm
  by 0:55.
- Recap orally (cold-call): What does `find.text()` return? What do
  `findsOneWidget` / `findsNothing` mean? What does `pumpWidget` do?
  Today reuses all of this vocabulary.
- Frame the day: two code-alongs, two discussions, then proposal time.

### 0:10 — Concepts: interaction testing (5 min)

- The `WidgetTester` is a **robot user**: `tap()`, `enterText()`,
  `longPress()`, `drag()`, `fling()`.
- Hammer the one rule: **in tests, frames don't render themselves.**
  `setState` schedules a rebuild; `await tester.pump()` draws it.
  This is the #1 bug of the day — say it before they hit it.

### 0:15 — Activity 1: user interaction test (30 min)

Lead the class through, typing live. Checkpoints below; wait for the
room at each ✋.

1. **New requirement** (5 min): the user must press a button before the
   info appears. Convert `UserWidget` to a `StatefulWidget`
   (`demo/lib/widgets/user_widget.dart` is the target). Editor tip:
   put the caret on `StatelessWidget` → quick-fix → *Convert to
   StatefulWidget*, then add `showInfo`, the two collection-`if`s, and
   the `FloatingActionButton`.
   ✋ Everyone's analyzer is clean.
2. **Test skeleton** (5 min): `test/user_widget_test.dart` — `testWidgets`,
   `pumpWidget` wrapping the widget in `MaterialApp`/`Scaffold`. Ask *why*
   the wrapper (Directionality, theme, layout context).
3. **Finders** (5 min): `nameFinder`, `emailFinder`, and the new idea —
   `fabFinder = find.byType(FloatingActionButton)`. A finder for the
   thing we *interact with*, not just assert on.
4. **Assert → act → pump → assert** (10 min): `findsNothing` twice, then
   `await tester.tap(fabFinder)`, `await tester.pump()`, then
   `findsOneWidget` twice. Run:
   `flutter test test/user_widget_test.dart` → *All tests passed!*
   ✋ Everyone green.
5. **Break it on purpose** (5 min): delete the `pump()` line, re-run,
   read the failure together ("Expected: exactly one matching candidate,
   Actual: zero"), restore it. Cheap and memorable.

**Debugging over shoulders — the usual suspects**

| Symptom | Cause |
|---|---|
| After-tap `expect`s fail, no error | Missing `await tester.pump()` |
| "No Directionality widget found" | Widget pumped without `MaterialApp` |
| "was not hit-tested" warning | Widget off-screen/covered; check layout |
| `findsNothing` fails *before* the tap | They still have the stateless widget |
| Weird async errors | A missing `await` on `tap`/`pump` |

### 0:45 — Concepts: integration testing (10 min)

- Definition per the textbook slide: testing **the application itself,
  inclusive of all its parts** — a.k.a. **end-to-end** testing.
- Pyramid + trade-off table: integration tests run **on a device**, are
  slow, but give the most confidence.
- Seed the later discussion with the question: *"If they give the most
  confidence, why not write only integration tests?"* Take two answers,
  don't resolve it yet.
- Good news slide: `integration_test` uses the same `flutter_test` API —
  they already know 90% of it.

### 0:55 — Activity 2: integration test (30 min)

1. **main.dart** (5 min): render `MainApp` → `MaterialApp` → `Scaffold` →
   centered `UserWidget(user: User(name: 'Nate', email: 'nate@nait.ca'))`.
   `flutter run` once so students see the app the test will drive.
2. **Add the package** (5 min):
   ```sh
   flutter pub add 'dev:integration_test:{"sdk":"flutter"}'
   ```
   Windows/PowerShell quoting fights back sometimes — fallback is editing
   `pubspec.yaml` by hand:
   ```yaml
   dev_dependencies:
     integration_test:
       sdk: flutter
   ```
3. **Files** (5 min): create `integration_test/` **at the same level as
   `lib/`** (the name matters to the tooling), then
   `integration_test/app_test.dart`.
4. **Test code** (10 min): first line of `main()` is
   `IntegrationTestWidgetsFlutterBinding.ensureInitialized();` — this
   hooks the test binding to a real device. Then a `group` + `testWidgets`
   that pumps **`const MainApp()`** — the whole app, not a widget in a
   jig — and repeats the Activity 1 flow (`findsNothing` → `tap` →
   `pumpAndSettle` → `findsOneWidget`). Ask the room: *what's different
   from this morning's test?* (binding + what we pump; everything else
   identical).
5. **Run it** (5 min + build time):
   ```sh
   flutter test integration_test/app_test.dart
   ```
   Emulator running or device connected; select the target if prompted.
   The app visibly boots and the button taps itself. First build takes
   minutes — start it, then move to the comparison slide / Discussion 1
   while it churns.

**Contingencies:** emulator won't boot → pair students up; classroom
demo machine fails → the finished project in `demo/` is your fallback;
whole lab's emulators are broken → run it once on the projector, students
follow, and Activity 2 for them becomes reading + the comparison table
(outcome still met if they've written the code).

### 1:30 — Discussion 1: hard without robust mocking (15 min)

Prompt sequence (slides 26–28):

1. *"Our app had no network, no database, no login. What would happen to
   this test if it did?"* — collect answers.
2. Round-robin against **their project proposals**: every group names one
   real dependency their app will have (API, DB, auth, GPS, camera, time).
3. Draw out the failure modes — the answer key you're steering toward:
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
   limit: **mock drift** (the mock still returns `name`; the API team
   renamed it `fullName`; tests green, production broken). Robust mocking
   is a design discipline — code must be *structured* for substitution —
   not a library import. Implementation is beyond today's scope; the goal
   is recognition and vocabulary.

### 1:45 — Discussion 2: alternatives (10 min)

Steer toward two families (slides 29–30):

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

1. *Why `fabFinder` if we never `expect` on it?* — `tester.tap()` takes a
   finder to know where to tap; finders locate widgets for interaction,
   not just assertion.
2. *What breaks without `pump()`?* — the frame after `setState` is never
   rendered; the after-tap assertions still see the old UI and fail.
3. *When `pumpAndSettle()` over `pump()`?* — when the interaction starts
   animations or navigation; it pumps frames until the UI stops changing.

**Activity 2 checkpoint (slide 25)**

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
- `week_10_integration_test.zip` (LMS) — the finished example, mirrored
  in `demo/`
