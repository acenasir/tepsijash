// WIDGET TESTS for the full TaskScreen - testing real interactions.
//
// Run with:  flutter test test/screens/task_screen_test.dart -r expanded
//
// Key ideas demonstrated:
//   * tester.enterText() - types into a TextField
//   * tester.tap()       - taps a widget
//   * tester.pump()      - rebuilds the UI after an interaction
//                          (the test environment does NOT rebuild on its own!)
//   * find.byKey()       - the most reliable way to find a specific widget
//   * findsNWidgets(n)   - expects exactly n matches
//   * tester.widget<T>() - grabs the actual widget to inspect its properties

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:week10_testing_demo/models/user.dart';
import 'package:week10_testing_demo/screens/task_screen.dart';

void main() {
  const user = User(name: 'Ada Lovelace', email: 'ada@nait.ca');

  Widget buildScreen() => const MaterialApp(home: TaskScreen(user: user));

  // A reusable helper: type a title and tap the add button.
  Future<void> addTask(WidgetTester tester, String title) async {
    await tester.enterText(find.byKey(const Key('taskField')), title);
    await tester.tap(find.byKey(const Key('addButton')));
    await tester.pump(); // trigger the rebuild after setState
  }

  group('TaskScreen - initial state', () {
    testWidgets('shows the empty message and zero progress', (tester) async {
      await tester.pumpWidget(buildScreen());

      expect(find.byKey(const Key('emptyMessage')), findsOneWidget);
      expect(find.text('0 of 0 done'), findsOneWidget);
      expect(find.byType(CheckboxListTile), findsNothing);
    });

    testWidgets('shows the signed-in user', (tester) async {
      await tester.pumpWidget(buildScreen());

      expect(find.text('Ada Lovelace'), findsOneWidget);
    });
  });

  group('TaskScreen - adding tasks', () {
    testWidgets('adding a task shows it in the list', (tester) async {
      await tester.pumpWidget(buildScreen());

      await addTask(tester, 'Study for the exam');

      expect(find.text('Study for the exam'), findsOneWidget);
      expect(find.byKey(const Key('emptyMessage')), findsNothing);
      expect(find.text('0 of 1 done'), findsOneWidget);
    });

    testWidgets('adding three tasks shows exactly three tiles',
        (tester) async {
      await tester.pumpWidget(buildScreen());

      await addTask(tester, 'One');
      await addTask(tester, 'Two');
      await addTask(tester, 'Three');

      expect(find.byType(CheckboxListTile), findsNWidgets(3));
    });

    testWidgets('adding clears the text field', (tester) async {
      await tester.pumpWidget(buildScreen());

      await addTask(tester, 'Walk the dog');

      final field =
          tester.widget<TextField>(find.byKey(const Key('taskField')));
      expect(field.controller!.text, isEmpty);
    });

    testWidgets('a blank title shows an error and adds nothing',
        (tester) async {
      await tester.pumpWidget(buildScreen());

      await addTask(tester, '   ');

      expect(find.text('Task title cannot be empty'), findsOneWidget);
      expect(find.byType(CheckboxListTile), findsNothing);
      expect(find.byKey(const Key('emptyMessage')), findsOneWidget);
    });

    testWidgets('the error goes away after a successful add', (tester) async {
      await tester.pumpWidget(buildScreen());

      await addTask(tester, '   ');
      expect(find.text('Task title cannot be empty'), findsOneWidget);

      await addTask(tester, 'A real task');
      expect(find.text('Task title cannot be empty'), findsNothing);
    });
  });

  group('TaskScreen - completing and deleting', () {
    testWidgets('tapping the checkbox marks the task done', (tester) async {
      await tester.pumpWidget(buildScreen());
      await addTask(tester, 'Finish the lab');

      await tester.tap(find.byType(Checkbox));
      await tester.pump();

      final tile = tester
          .widget<CheckboxListTile>(find.byKey(const Key('task_0')));
      expect(tile.value, isTrue);
      expect(find.text('1 of 1 done'), findsOneWidget);
    });

    testWidgets('progress bar reflects completion', (tester) async {
      await tester.pumpWidget(buildScreen());
      await addTask(tester, 'One');
      await addTask(tester, 'Two');

      await tester.tap(find.byType(Checkbox).first);
      await tester.pump();

      final bar = tester.widget<LinearProgressIndicator>(
          find.byKey(const Key('progressBar')));
      expect(bar.value, equals(0.5));
      expect(find.text('1 of 2 done'), findsOneWidget);
    });

    testWidgets('tapping delete removes the task', (tester) async {
      await tester.pumpWidget(buildScreen());
      await addTask(tester, 'Doomed task');

      await tester.tap(find.byKey(const Key('delete_0')));
      await tester.pump();

      expect(find.text('Doomed task'), findsNothing);
      expect(find.byKey(const Key('emptyMessage')), findsOneWidget);
      expect(find.text('0 of 0 done'), findsOneWidget);
    });
  });
}
