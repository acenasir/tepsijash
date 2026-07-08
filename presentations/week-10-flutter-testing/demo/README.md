# Task Tracker — Week 10 demo (`task_tracker`)

The code-along project for the Week 10 session on user interaction and
integration testing. A small Material 3 task list where **every feature
maps to a `WidgetTester` interaction**:

| The user… | The test does… |
|---|---|
| Types a task title | `tester.enterText(find.byKey(Key('newTaskField')), …)` |
| Taps **Add** / a checkbox | `tester.tap(…)` |
| Swipes a task left to delete | `tester.drag(…, const Offset(-500, 0))` |

Visible state to assert on: the *"No tasks yet"* empty state, the
strikethrough on completed tasks, and the *"2 of 3 done"* progress label.

## Layout

```
lib/
  main.dart                  TasksApp — MaterialApp + theme
  models/task.dart           Task (title, isDone)
  screens/tasks_screen.dart  state + input row + list + empty state
  widgets/task_tile.dart     Dismissible + CheckboxListTile
test/
  task_test.dart             one unit test (pyramid recap)
  tasks_screen_test.dart     Activity 1 — four interaction tests
integration_test/
  app_test.dart              Activity 2 — one end-to-end journey
```

## Run it

```sh
flutter pub get

# Run the app (pick a device, or chrome/linux/windows)
flutter run

# Activity 1 — interaction tests (headless, no device needed)
flutter test

# Activity 2 — integration test (emulator or device required)
flutter test integration_test/app_test.dart
```

Verified with Flutter 3.32: `flutter analyze` clean, all 5 host tests
passing.
