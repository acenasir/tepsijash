---
marp: true
theme: default
paginate: true
size: 16:9
header: 'DMIT2504 · Week 10'
footer: 'User Interaction & Integration Testing'
---

<!-- _class: lead -->

# User Interaction & Integration Testing

## DMIT2504 · Week 10 · 2-hour session

<!--
Welcome the class. This session is almost entirely hands-on: two code-alongs
and two discussions. Students should have Flutter + an emulator working
BEFORE the second activity — tell them to start their emulator booting now,
in the background, so it's warm by the time we need it.
-->

---

# After this session, you will be able to…

1. **Implement automated testing for user interaction** in a Flutter application
2. **Implement integration testing** for a Flutter application

…and you'll understand **why this gets hard in real apps** — and what teams
do about it (mocking, test environments, QA processes).

<!--
Read the two formal objectives, then set expectations: the last third of
class is discussion + project proposal time, not more typing.
-->

---

# Today's roadmap (120 minutes)

| When | What | How |
|---|---|---|
| 0:00–0:10 | Recap & concepts: interaction testing | Talk |
| 0:10–0:45 | **Activity 1** — build a user interaction test | Code-along |
| 0:45–0:55 | Concepts: integration testing | Talk |
| 0:55–1:30 | **Activity 2** — build & run an integration test | Code-along |
| 1:30–1:45 | Why this is hard without robust mocking | Discussion |
| 1:45–1:55 | Alternatives: test environments, QA processes | Discussion |
| 1:55–2:00 | Summary & resources | Talk |
| Remaining | Project proposal work time | You |

<!--
Emphasize: everyone codes along. Starter code is on the LMS
(week_10_integration_test.zip). Have them download and `flutter pub get` now.
-->

---

# Recap: the testing story so far

- **Unit tests** — plain Dart classes and functions, `package:test`
- **Widget tests** — pump a widget with `testWidgets`, find things with
  `find.text()` / `find.byType()`, assert with `expect(finder, matcher)`
- Both run **headless on your machine** — fast, no device needed

**But so far our widgets just sat there.** Real apps only do something
when the user *does* something.

<!--
Quick oral quiz: "What does find.text return? What are findsOneWidget /
findsNothing?" — this vocabulary is reused constantly today.
-->

---

# User interaction testing

Testing Dart classes, functions, and *static* widgets is straightforward.
Sometimes you need to test how a widget **responds to user interaction**.

The `WidgetTester` provides methods that *emulate the user*:

| Method | Emulates |
|---|---|
| `tester.tap(finder)` | A tap on a widget |
| `tester.enterText(finder, 'hi')` | Typing into a text field |
| `tester.longPress(finder)` | Press-and-hold |
| `tester.drag(finder, Offset(dx, dy))` | A drag gesture |
| `tester.fling(...)` | A fast swipe |

…and many more.

<!--
Key mental model: the WidgetTester is a robot user. Your test script is:
arrange (pump widget) → act (interact) → pump a frame → assert.
-->

---

# One rule you must internalize: `pump()`

In a test, **the UI does not repaint by itself.**

- `setState()` only *schedules* a rebuild
- `await tester.pump()` — renders **one** frame
- `await tester.pumpAndSettle()` — keeps pumping frames until nothing is
  animating (great after taps that trigger animations/navigation)

> Symptom of forgetting it: you tap the button, the state changed, but
> your `expect` still sees the old UI.

<!--
This is THE most common bug students will hit in Activity 1. Say it twice.
-->

---

<!-- _class: lead -->

# Activity 1 — code-along (35 min)

## Test a widget that reacts to a tap

Goal: `UserWidget` must hide the user's info until a button is pressed —
and we prove it works **without ever launching the app**.

---

# The starter (from Week 9)

```dart
// lib/models/user.dart
class User {
  const User({required this.name, required this.email});
  final String name;
  final String email;
}
```

```dart
// lib/widgets/user_widget.dart — static version
class UserWidget extends StatelessWidget {
  const UserWidget({required this.user, super.key});
  final User user;

  @override
  Widget build(BuildContext context) => Column(children: [
        Text('Name: ${user.name}'),
        Text('Email: ${user.email}'),
      ]);
}
```

<!--
Everyone runs `flutter pub get` and confirms the project analyzes clean.
-->

---

# Step 1 — new requirement: hide info behind a button

Convert `UserWidget` to a **StatefulWidget**:

```dart
class _UserWidgetState extends State<UserWidget> {
  var showInfo = false;

  @override
  Widget build(BuildContext context) {
    return Column(children: [
      if (showInfo) Text('Name: ${widget.user.name}'),
      if (showInfo) Text('Email: ${widget.user.email}'),
      FloatingActionButton(
        onPressed: () => setState(() => showInfo = true),
        child: const Text('Show User Info'),
      ),
    ]);
  }
}
```

<!--
Point out: fields move to State; the widget's user is now widget.user;
collection-if hides the two Text widgets until showInfo flips.
-->

---

# Step 2 — pump the widget, set up finders

```dart
testWidgets('UserWidget reveals info after tapping the button',
    (tester) async {
  const user = User(name: 'Nate', email: 'nate@nait.ca');

  await tester.pumpWidget(const MaterialApp(
    home: Scaffold(body: UserWidget(user: user)),
  ));

  final nameFinder = find.text('Name: Nate');
  final emailFinder = find.text('Email: nate@nait.ca');
  final fabFinder = find.byType(FloatingActionButton);   // NEW
```

<!--
fabFinder is the new idea vs. Week 9: a finder for the thing we will
interact with, not just things we assert on.
-->

---

# Step 3 — assert, tap, pump, assert

```dart
  // Before: nothing visible
  expect(nameFinder, findsNothing);
  expect(emailFinder, findsNothing);

  // Act: the robot user taps the button
  await tester.tap(fabFinder);

  // Render the next frame — REQUIRED
  await tester.pump();

  // After: info is visible
  expect(nameFinder, findsOneWidget);
  expect(emailFinder, findsOneWidget);
});
```

Run it: `flutter test test/user_widget_test.dart` → **All tests passed!**

<!--
Have someone delete the pump() line and re-run — watch it fail — then
restore it. Cheap, memorable demonstration.
-->

---

# Activity 1 gotchas

- **Forgot `await tester.pump()`** → assertions see the stale frame
- **Forgot `await`** entirely → test may pass/fail unpredictably
- **Widget not wrapped** in `MaterialApp`/`Directionality` → render errors
- **"Tap was not hit-tested"** warning → widget is off-screen or covered;
  check your layout, or scroll it into view first
- Finder text must match **exactly** — `'Name: Nate'`, not `'name: Nate'`

<!--
These map to the errors you'll be debugging over shoulders. Leave this
slide up while circulating.
-->

---

# Same pattern, other interactions

```dart
// Typing into a TextField
await tester.enterText(find.byType(TextField), 'hi');
await tester.pump();

// Dragging a list (e.g., to reveal an item)
await tester.drag(find.byType(ListView), const Offset(0, -300));
await tester.pumpAndSettle();   // wait for the scroll to settle
```

Cookbook: *Tap, drag, and enter text* —
https://docs.flutter.dev/cookbook/testing/widget/tap-drag

<!--
Don't code these live unless ahead of schedule; the point is that the
arrange → act → pump → assert shape never changes.
-->

---

# Checkpoint ✋

1. Why do we need `fabFinder` when we never `expect` anything about it?
2. What breaks if we swap `pump()` for nothing at all?
3. When would you reach for `pumpAndSettle()` instead of `pump()`?

<!--
Answers: (1) tap() needs a finder to know WHERE to tap. (2) The frame
after setState is never rendered, so the after-assertions fail.
(3) When the tap starts an animation or navigation — keep pumping until
the UI settles.
-->

---

<!-- _class: lead -->

# Part 2 — Integration testing

## Testing the whole app, together

---

# Why integration testing?

- So far we tested **pieces in isolation** — a class, a widget
- Widgets and Dart code **do not live in isolation**
- Sometimes it is desirable to test **the application itself, inclusive
  of all its parts** — how everything works *together*
- Integration testing verifies the behavior of the **complete app**
- Also known as **end-to-end (E2E) testing**

<!--
Analogy: unit tests check the ingredients, widget tests check each dish,
integration tests taste the full meal as served.
-->

---

# The testing pyramid

```
        /  E2E / Integration  \      few — slow, high confidence
       /     Widget tests      \     more — fast, medium scope
      /       Unit tests        \    many — instant, tiny scope
```

| | Unit | Widget | Integration |
|---|---|---|---|
| Runs on | your machine | your machine | **a device/emulator** |
| Speed | ms | ms–s | **seconds–minutes** |
| Scope | one class | one widget tree | **the whole app** |
| Confidence | low | medium | **high** |

<!--
Ask: "If integration tests give the most confidence, why not write ONLY
integration tests?" → cost/speed/flakiness. This seeds the mocking
discussion later.
-->

---

# The `integration_test` package

Tests written with `integration_test` can:

- **Run on the target device** — where the app will actually live
  (emulator, physical phone)
- Be driven from the **host machine** — where you develop
- Use the same **`flutter_test` APIs** — so integration tests look
  almost identical to the widget tests you just wrote

The skills transfer directly. Only the *boot* and the *run command* change.

<!--
This is the encouraging slide: they already know 90% of the API.
-->

---

<!-- _class: lead -->

# Activity 2 — code-along (35 min)

## Boot the real app on a device and test it end-to-end

**Start your emulator now if it isn't already running.**

---

# Step 1 — an app worth booting

```dart
// lib/main.dart
void main() {
  runApp(const MainApp());
}

class MainApp extends StatelessWidget {
  const MainApp({super.key});

  @override
  Widget build(BuildContext context) {
    return const MaterialApp(
      home: Scaffold(
        body: Center(
          child: UserWidget(
            user: User(name: 'Nate', email: 'nate@nait.ca'),
          ),
        ),
      ),
    );
  }
}
```

<!--
Nothing new here — main.dart now renders the UserWidget for a real user.
`flutter run` it once so students see what the test will drive.
-->

---

# Step 2 — add the package

```sh
flutter pub add 'dev:integration_test:{"sdk":"flutter"}'
```

Which adds to `pubspec.yaml`:

```yaml
dev_dependencies:
  integration_test:
    sdk: flutter
```

<!--
Note the odd quoting: it's a dev dependency sourced from the Flutter SDK
itself, not pub.dev. Windows PowerShell users may need to write it into
pubspec.yaml by hand if quoting fights them.
-->

---

# Step 3 — where integration tests live

```
week_10_testing/
├── lib/
│   ├── main.dart
│   ├── models/user.dart
│   └── widgets/user_widget.dart
├── test/                      ← widget & unit tests
│   └── user_widget_test.dart
└── integration_test/          ← NEW — same level as lib/
    └── app_test.dart
```

The directory name **matters** — tooling looks for `integration_test/`.

---

# Step 4 — the integration test

```dart
import 'package:integration_test/integration_test.dart';
import 'package:week_10_testing/main.dart';

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();

  group('end-to-end test', () {
    testWidgets('tap the FAB, verify name and email', (tester) async {
      await tester.pumpWidget(const MainApp());   // the REAL app

      expect(find.text('Name: Nate'), findsNothing);

      await tester.tap(find.byType(FloatingActionButton));
      await tester.pumpAndSettle();

      expect(find.text('Name: Nate'), findsOneWidget);
      expect(find.text('Email: nate@nait.ca'), findsOneWidget);
    });
  });
}
```

<!--
Two differences from Activity 1, everything else identical:
1. ensureInitialized() — hooks the test binding to a real device.
2. We pump MainApp — the entire application — not one widget in a jig.
-->

---

# Step 5 — run it on a device

```sh
# emulator running, or device plugged in
flutter test integration_test/app_test.dart
```

- Select the target device if prompted
- Flutter **builds and installs the app**, runs the test **on the
  device**, and reports back to your terminal
- You will literally watch the app boot and the button get tapped

Expect this to take **minutes**, not milliseconds. That's the trade-off.

<!--
While builds run (they're slow the first time), do the compare-slide next.
If someone's emulator is broken, pair them up — the discussion sections
don't need one.
-->

---

# Widget test vs. integration test — spot the diff

| | Widget test (Activity 1) | Integration test (Activity 2) |
|---|---|---|
| Binding | automatic | `IntegrationTestWidgetsFlutterBinding.ensureInitialized()` |
| What we pump | `UserWidget` in a test jig | `MainApp` — the real app |
| Where it runs | host machine (headless) | **device/emulator** |
| Command | `flutter test test/…` | `flutter test integration_test/…` |
| API | `flutter_test` | same `flutter_test` |

<!--
The APIs being identical is a deliberate Flutter design decision — your
widget-testing skills ARE your integration-testing skills.
-->

---

# Checkpoint ✋

1. What does `ensureInitialized()` do for us?
2. Why does the integration test need an emulator when the widget test
   didn't?
3. Our app has no network, no database, no login. What would happen to
   this test if it did?

<!--
Q3 is the pivot into the next section — let students speculate before
advancing.
-->

---

<!-- _class: lead -->

# Discussion — the catch

## Our app was a toy. Real apps have *dependencies*.

---

# What real apps do during an integration test

- Call **HTTP APIs** — which may be down, slow, rate-limited, or billing you
- Read/write a **database** — your test just *modified production data*
- Require **auth** — now your test suite owns a password
- Use **device services** — GPS, camera, push notifications
- Depend on **time** — "show items from the last hour"

**Every one of these makes the test slow, flaky, or dangerous.**

*Discussion: which of these will YOUR project hit?*

<!--
Run this as a round-robin against their actual project proposals —
every group should name at least one real dependency.
-->

---

# Without robust mocking, integration tests become…

- **Flaky** — pass/fail depending on network weather; people stop
  trusting (then stop running) the suite
- **Slow** — real round-trips × every test × every run
- **Destructive** — "the test ordered 400 pizzas" is a real class of bug
- **Unreproducible** — server data changed, so yesterday's pass is
  today's fail
- **Expensive** — paid APIs, rate limits, CI minutes

<!--
Share a war story here if you have one. Key line: a test you don't trust
is worse than no test — it trains people to ignore red.
-->

---

# Mocking: the standard answer (and its limits)

- **Inject** dependencies so tests can substitute them
  (constructor parameters, `Provider`, service locators)
- **Fake/mock** the boundary: `mockito` / `mocktail`,
  `http.MockClient`, in-memory databases
- Now tests are fast, deterministic, offline

**But:** mocks must be *written* and *maintained*; a mock can drift from
the real API and your tests pass while production burns.

> Robust mocking is a design discipline, not a library import.

<!--
Full mocking implementation is beyond today's scope — the point is they
recognize the problem and the vocabulary. Mock drift: the mock says the
API returns `name`, the API team renamed it `fullName`. Tests green,
app broken.
-->

---

# Alternatives & complements — test environments

- **Separate environments**: dev → staging/QA → production; integration
  tests point at staging, never prod
- **Seeded, resettable data**: environment resets to a known state
  before each run
- **Sandbox APIs**: Stripe test mode, PayPal sandbox — real behavior,
  fake money
- **Local backends**: run the API in Docker on the test machine

<!--
Ask: "For your project's backend, what would a 'staging' even look like?"
Firebase users: mention the Firebase Emulator Suite.
-->

---

# Alternatives & complements — QA processes

- **Manual test plans** — scripted click-throughs of critical paths
  before release
- **Exploratory testing** — skilled humans trying to break the app
- **UAT** — real users sign off before ship
- **Beta channels** — TestFlight / Play internal testing; real devices,
  real users, contained blast radius
- **CI + device farms** — run unit/widget tests every push; run
  integration tests nightly on services like Firebase Test Lab

**Automated tests + QA process = a release you can defend.**

<!--
Point: automation doesn't replace process. Even Google runs the
integration suite on a schedule, not on every keystroke.
-->

---

# Summary

- Most apps require **user interaction** to be fully utilized —
  test it with the **`WidgetTester`**'s methods
  (`tap`, `enterText`, `longPress`, `drag`) + **`pump()`**
- Widgets and Dart code **don't live in isolation** —
  **integration testing** (end-to-end) verifies the complete app
  on a real device
- Add the **`integration_test`** dependency; tests live in
  `integration_test/`; run with `flutter test integration_test/…`
- Real apps need **mocking**, **test environments**, and **QA process**
  to make this sustainable

---

# Resources & what's next

- *Flutter for Beginners*, **Chapter 11**
- Cookbook: **Tap, drag, and enter text** —
  docs.flutter.dev/cookbook/testing/widget/tap-drag
- Cookbook: **An introduction to integration testing** —
  docs.flutter.dev/cookbook/testing/integration/introduction
- `week_10_integration_test.zip` — today's finished code (LMS)

## Remaining time → project proposals

Consider in your proposal: what will you test, and what will you have to
mock or fake to test it?

<!--
Circulate during proposal time; push each group to identify one widget
test and one integration test they could commit to.
-->
