/// A single task in the list.
class Task {
  final String title;
  bool isDone;

  Task(this.title, {this.isDone = false});
}

/// Pure-Dart business logic for the task list.
///
/// No Flutter imports here! Keeping logic out of your widgets makes it easy
/// to unit test (see test/models/task_list_test.dart).
class TaskList {
  final List<Task> _tasks = [];

  /// A read-only view of the tasks.
  List<Task> get tasks => List.unmodifiable(_tasks);

  int get count => _tasks.length;

  int get completedCount => _tasks.where((t) => t.isDone).length;

  bool get isEmpty => _tasks.isEmpty;

  /// Fraction of tasks completed, from 0.0 to 1.0.
  /// An empty list counts as 0.0 (watch out: naive code divides by zero!).
  double get progress => isEmpty ? 0.0 : completedCount / count;

  /// Adds a task. Titles are trimmed; blank titles are rejected.
  void add(String title) {
    final trimmed = title.trim();
    if (trimmed.isEmpty) {
      throw ArgumentError('Task title cannot be empty');
    }
    _tasks.add(Task(trimmed));
  }

  /// Flips the done state of the task at [index].
  void toggle(int index) {
    final task = _tasks[index];
    task.isDone = !task.isDone;
  }

  /// Removes and returns the task at [index].
  Task removeAt(int index) => _tasks.removeAt(index);

  /// Removes every completed task and returns how many were removed.
  int clearCompleted() {
    final before = count;
    _tasks.removeWhere((t) => t.isDone);
    return before - count;
  }
}
