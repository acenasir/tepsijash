import 'package:flutter_test/flutter_test.dart';
import 'package:task_tracker/models/task.dart';

// A plain unit test, for contrast — no widgets, no pumping.
void main() {
  test('a new task starts not done', () {
    final task = Task(title: 'Read chapter 11');

    expect(task.title, 'Read chapter 11');
    expect(task.isDone, isFalse);
  });
}
