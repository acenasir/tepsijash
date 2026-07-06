import 'package:flutter/material.dart';

import '../models/task_list.dart';
import '../models/user.dart';
import '../widgets/user_card.dart';

/// The main screen: shows the signed-in user, a field to add tasks,
/// the task list itself, and a progress bar.
///
/// Widget tests for this screen live in test/screens/task_screen_test.dart.
class TaskScreen extends StatefulWidget {
  final User user;

  const TaskScreen({super.key, required this.user});

  @override
  State<TaskScreen> createState() => _TaskScreenState();
}

class _TaskScreenState extends State<TaskScreen> {
  final TaskList _taskList = TaskList();
  final TextEditingController _controller = TextEditingController();
  String? _errorText;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  // DEBUGGING DEMO: set a breakpoint on the first line of this method,
  // then click "+" in the running app. Step through with F8 (step over)
  // and F7 (step into) in Android Studio and watch _errorText / _taskList.
  void _addTask() {
    setState(() {
      try {
        _taskList.add(_controller.text);
        _controller.clear();
        _errorText = null;
      } on ArgumentError catch (e) {
        _errorText = e.message as String;
      }
    });
  }

  void _toggleTask(int index) {
    setState(() => _taskList.toggle(index));
  }

  void _deleteTask(int index) {
    setState(() => _taskList.removeAt(index));
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: const Text('Week 10 – Testing Demo'),
        backgroundColor: Theme.of(context).colorScheme.inversePrimary,
      ),
      body: Column(
        children: [
          UserCard(user: widget.user),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 12),
            child: Row(
              children: [
                Expanded(
                  child: TextField(
                    key: const Key('taskField'),
                    controller: _controller,
                    decoration: InputDecoration(
                      labelText: 'New task',
                      errorText: _errorText,
                      border: const OutlineInputBorder(),
                    ),
                    onSubmitted: (_) => _addTask(),
                  ),
                ),
                const SizedBox(width: 8),
                IconButton.filled(
                  key: const Key('addButton'),
                  icon: const Icon(Icons.add),
                  tooltip: 'Add task',
                  onPressed: _addTask,
                ),
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.all(12),
            child: Column(
              children: [
                LinearProgressIndicator(
                  key: const Key('progressBar'),
                  value: _taskList.progress,
                ),
                const SizedBox(height: 4),
                Text(
                  '${_taskList.completedCount} of ${_taskList.count} done',
                  key: const Key('progressLabel'),
                ),
              ],
            ),
          ),
          Expanded(
            child: _taskList.isEmpty
                ? const Center(
                    child: Text(
                      'No tasks yet. Add one above!',
                      key: Key('emptyMessage'),
                    ),
                  )
                : ListView.builder(
                    itemCount: _taskList.count,
                    itemBuilder: (context, index) {
                      final task = _taskList.tasks[index];
                      return CheckboxListTile(
                        key: Key('task_$index'),
                        value: task.isDone,
                        onChanged: (_) => _toggleTask(index),
                        title: Text(
                          task.title,
                          style: task.isDone
                              ? const TextStyle(
                                  decoration: TextDecoration.lineThrough,
                                )
                              : null,
                        ),
                        secondary: IconButton(
                          key: Key('delete_$index'),
                          icon: const Icon(Icons.delete_outline),
                          tooltip: 'Delete task',
                          onPressed: () => _deleteTask(index),
                        ),
                        controlAffinity: ListTileControlAffinity.leading,
                      );
                    },
                  ),
          ),
        ],
      ),
    );
  }
}
