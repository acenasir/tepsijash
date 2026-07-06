# Week 10 Testing Demo (DMIT2504)

A small task-manager app built to demonstrate **unit testing**, **widget
testing**, the **debugger**, and **DevTools** — no mocking required.

The app shows a signed-in user (a `UserCard` widget) and a task list you can
add to, check off, and delete, with a progress bar. All the business logic
lives in plain Dart classes (`lib/models/`) so it can be unit tested, and all
the UI is exercised by widget tests.

## Project layout

```
lib/
  main.dart                    # App entry point
  models/
    user.dart                  # Plain Dart model  -> unit tested
    task_list.dart             # Business logic    -> unit tested
  widgets/
    user_card.dart             # Small widget      -> widget tested
  screens/
    task_screen.dart           # Full screen       -> widget tested (interactions)
test/
  models/
    user_test.dart             # group, setUp, tearDown, expect, matchers
    task_list_test.dart        # edge cases, throwsArgumentError, closeTo
  widgets/
    user_card_test.dart        # pumpWidget, find.text/byType/byIcon, findsNothing
  screens/
    task_screen_test.dart      # enterText, tap, pump, byKey, findsNWidgets
```

## Run the app in Android Studio (Chrome)

1. Open **this `demo` folder** in Android Studio (`File > Open...`).
2. Wait for `pub get` to finish (or run `flutter pub get` in the terminal).
3. In the device dropdown in the toolbar, select **Chrome (web)**.
4. Click the **Run** button (green ▶), or run from the terminal:

   ```
   flutter run -d chrome
   ```

## Run the tests

Run everything:

```
flutter test
```

Run one file, with every test name printed:

```
flutter test test/models/user_test.dart -r expanded
```

In Android Studio you can also right-click any test file, `main()`, `group()`,
or `test()` and choose **Run** — or click the green gutter icons.

Expected result: **39 tests, all passing.**

### Try breaking one on purpose

Open `lib/models/user.dart` and change `toString()` to return only the name,
then re-run `flutter test test/models/user_test.dart`. Read the failure
output: it tells you the *expected* value, the *actual* value, and exactly
which test failed. Undo the change and watch it go green again.

## Debugger walkthrough

1. Open `lib/screens/task_screen.dart` and find the `_addTask()` method —
   there's a comment marking the spot.
2. Click in the **gutter** (left of the line numbers) on the first line inside
   the method to set a breakpoint (red dot).
3. Start the app with the **Debug** button (green bug 🐞) instead of Run.
4. In the running app, type a task and click **+**. Execution pauses on your
   breakpoint.
5. Use the debug controls:
   - **Step Over (F8)** — run the current line, stay in this method
   - **Step Into (F7)** — follow the call into `_taskList.add(...)`
   - **Step Out (Shift+F8)** — finish the current method and return
   - **Resume (F9)** — keep running until the next breakpoint
6. Watch the **Variables** pane: inspect `_controller.text`, `_taskList`,
   and `_errorText` as you step. Try it with a blank title to watch the
   `ArgumentError` get caught.

## DevTools walkthrough

1. Run the app in **debug** mode.
2. In Android Studio: **View menu > Tool Windows > Flutter Inspector**, or click the
   **Open Flutter DevTools** icon in the Run/Debug toolbar (opens in the browser).
3. Things to try:
   - **Widget Inspector**: enable *Select Widget Mode*, click the progress bar
     in the app, and see exactly where it lives in the widget tree.
   - **Performance**: toggle *Track widget rebuilds* and add a few tasks —
     see which widgets rebuild on every `setState`.
   - **Logging / Network / Memory** tabs: browse what's available.
