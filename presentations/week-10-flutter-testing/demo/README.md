# Week 10 demo — `week_10_testing`

The finished code-along project for the Week 10 session on user
interaction and integration testing. This is the state of the project at
the **end** of the session; the instructor guide shows the starter
snippets to roll back to before class.

## Layout

```
lib/
  main.dart                 MainApp — renders UserWidget for Nate
  models/user.dart          Plain Dart User model (name, email)
  widgets/user_widget.dart  StatefulWidget — info hidden until FAB tapped
test/
  user_widget_test.dart     Activity 1 — user interaction (widget) test
integration_test/
  app_test.dart             Activity 2 — end-to-end integration test
```

## Run it

```sh
flutter pub get

# Activity 1 — interaction test (runs headless on your machine)
flutter test test/user_widget_test.dart

# Activity 2 — integration test (needs an emulator or device running)
flutter test integration_test/app_test.dart

# Or just run the app
flutter run
```
