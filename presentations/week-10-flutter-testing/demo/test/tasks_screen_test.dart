import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:task_tracker/screens/tasks_screen.dart';

void main() {
  // Pump the screen inside a MaterialApp so it has Directionality,
  // theming, and a Navigator to live in.
  Future<void> pumpTasksScreen(WidgetTester tester) async {
    await tester.pumpWidget(const MaterialApp(home: TasksScreen()));
  }

  testWidgets('starts with the empty state', (tester) async {
    await pumpTasksScreen(tester);

    expect(find.text('No tasks yet'), findsOneWidget);
    expect(find.byType(CheckboxListTile), findsNothing);
  });

  testWidgets('typing a title and tapping Add creates a task',
      (tester) async {
    await pumpTasksScreen(tester);

    // enterText() emulates the user typing into the field.
    await tester.enterText(
        find.byKey(const Key('newTaskField')), 'Study for the exam');

    // tap() emulates the user pressing the Add button.
    await tester.tap(find.byKey(const Key('addTaskButton')));

    // setState() only schedules a rebuild — pump() renders the frame.
    await tester.pump();

    expect(find.text('Study for the exam'), findsOneWidget);
    expect(find.text('No tasks yet'), findsNothing);
    expect(find.text('0 of 1 done'), findsOneWidget);
  });

  testWidgets('tapping the checkbox marks the task as done',
      (tester) async {
    await pumpTasksScreen(tester);

    await tester.enterText(
        find.byKey(const Key('newTaskField')), 'Water the plants');
    await tester.tap(find.byKey(const Key('addTaskButton')));
    await tester.pump();

    await tester.tap(find.byType(Checkbox));
    await tester.pump();

    expect(find.text('1 of 1 done'), findsOneWidget);
  });

  testWidgets('swiping a task away deletes it', (tester) async {
    await pumpTasksScreen(tester);

    await tester.enterText(
        find.byKey(const Key('newTaskField')), 'Return the library book');
    await tester.tap(find.byKey(const Key('addTaskButton')));
    await tester.pump();

    // drag() emulates the swipe-to-dismiss gesture (right to left).
    await tester.drag(
        find.text('Return the library book'), const Offset(-500, 0));

    // The dismiss animation takes several frames — pumpAndSettle()
    // keeps pumping until the UI stops moving.
    await tester.pumpAndSettle();

    expect(find.text('Return the library book'), findsNothing);
    expect(find.text('No tasks yet'), findsOneWidget);
  });
}
