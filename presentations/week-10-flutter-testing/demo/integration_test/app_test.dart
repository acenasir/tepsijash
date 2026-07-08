import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';
import 'package:task_tracker/main.dart';

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();

  group('end-to-end test', () {
    testWidgets('add, complete, and delete a task', (tester) async {
      // Boot the REAL app — not a widget in a test jig.
      await tester.pumpWidget(const TasksApp());

      // The app starts empty.
      expect(find.text('No tasks yet'), findsOneWidget);

      // The user types a task and taps Add.
      await tester.enterText(
          find.byKey(const Key('newTaskField')), 'Finish project proposal');
      await tester.tap(find.byKey(const Key('addTaskButton')));
      await tester.pumpAndSettle();

      expect(find.text('Finish project proposal'), findsOneWidget);
      expect(find.text('0 of 1 done'), findsOneWidget);

      // The user checks it off.
      await tester.tap(find.byType(Checkbox));
      await tester.pumpAndSettle();

      expect(find.text('1 of 1 done'), findsOneWidget);

      // The user swipes it away.
      await tester.drag(
          find.text('Finish project proposal'), const Offset(-500, 0));
      await tester.pumpAndSettle();

      expect(find.text('No tasks yet'), findsOneWidget);
    });
  });
}
