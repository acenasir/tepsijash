// UNIT TESTS for the TaskList business logic.
//
// Run with:  flutter test test/models/task_list_test.dart -r expanded
//
// Extra ideas demonstrated here (beyond user_test.dart):
//   * testing edge cases (empty list, divide-by-zero style bugs)
//   * testing that errors are thrown: expect(() => ..., throwsArgumentError)
//   * common matchers: isEmpty, isTrue/isFalse, closeTo, equals

import 'package:flutter_test/flutter_test.dart';
import 'package:week10_testing_demo/models/task_list.dart';

void main() {
  late TaskList taskList;

  // No group() wrapper is required - setUp works at the top level too.
  setUp(() {
    taskList = TaskList();
  });

  group('adding tasks', () {
    test('a new list starts empty', () {
      expect(taskList.isEmpty, isTrue);
      expect(taskList.count, equals(0));
      expect(taskList.tasks, isEmpty);
    });

    test('add() appends a task with isDone = false', () {
      taskList.add('Study for the exam');

      expect(taskList.count, equals(1));
      expect(taskList.tasks.first.title, equals('Study for the exam'));
      expect(taskList.tasks.first.isDone, isFalse);
    });

    test('add() trims whitespace from the title', () {
      taskList.add('   Walk the dog   ');
      expect(taskList.tasks.first.title, equals('Walk the dog'));
    });

    test('add() throws an ArgumentError for a blank title', () {
      // NOTE: the code that throws must be wrapped in a closure () => ...
      // If you call it directly, the error happens before expect() runs.
      expect(() => taskList.add(''), throwsArgumentError);
      expect(() => taskList.add('    '), throwsArgumentError);
      expect(taskList.isEmpty, isTrue, reason: 'nothing should be added');
    });
  });

  group('toggling and removing', () {
    setUp(() {
      // This setUp runs IN ADDITION to the top-level one, after it.
      taskList.add('Task A');
      taskList.add('Task B');
    });

    test('toggle() marks a task as done', () {
      taskList.toggle(0);
      expect(taskList.tasks[0].isDone, isTrue);
      expect(taskList.tasks[1].isDone, isFalse, reason: 'only index 0 flips');
    });

    test('toggle() twice returns the task to not-done', () {
      taskList.toggle(0);
      taskList.toggle(0);
      expect(taskList.tasks[0].isDone, isFalse);
    });

    test('removeAt() removes and returns the task', () {
      final removed = taskList.removeAt(0);

      expect(removed.title, equals('Task A'));
      expect(taskList.count, equals(1));
      expect(taskList.tasks.first.title, equals('Task B'));
    });

    test('clearCompleted() removes only finished tasks', () {
      taskList.toggle(0); // Task A done
      final removedCount = taskList.clearCompleted();

      expect(removedCount, equals(1));
      expect(taskList.count, equals(1));
      expect(taskList.tasks.first.title, equals('Task B'));
    });
  });

  group('progress', () {
    test('is 0.0 for an empty list (no divide-by-zero!)', () {
      expect(taskList.progress, equals(0.0));
    });

    test('is 0.5 when half the tasks are done', () {
      taskList.add('One');
      taskList.add('Two');
      taskList.toggle(0);

      expect(taskList.progress, equals(0.5));
      expect(taskList.completedCount, equals(1));
    });

    test('is 1.0 when everything is done', () {
      taskList.add('One');
      taskList.add('Two');
      taskList.add('Three');
      taskList.toggle(0);
      taskList.toggle(1);
      taskList.toggle(2);

      expect(taskList.progress, equals(1.0));
    });

    test('handles thirds with closeTo()', () {
      taskList.add('One');
      taskList.add('Two');
      taskList.add('Three');
      taskList.toggle(0);

      // Never use equals() with floating point math - use closeTo().
      expect(taskList.progress, closeTo(0.333, 0.001));
    });
  });
}
