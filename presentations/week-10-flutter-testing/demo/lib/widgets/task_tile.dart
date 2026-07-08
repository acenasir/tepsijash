import 'package:flutter/material.dart';
import 'package:task_tracker/models/task.dart';

class TaskTile extends StatelessWidget {
  const TaskTile({
    required this.task,
    required this.onToggle,
    required this.onDismissed,
    super.key,
  });

  final Task task;
  final ValueChanged<bool> onToggle;
  final VoidCallback onDismissed;

  @override
  Widget build(BuildContext context) {
    final colors = Theme.of(context).colorScheme;
    return Dismissible(
      key: ValueKey(task),
      direction: DismissDirection.endToStart,
      onDismissed: (_) => onDismissed(),
      background: Container(
        alignment: Alignment.centerRight,
        padding: const EdgeInsets.only(right: 24),
        margin: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
        decoration: BoxDecoration(
          color: colors.errorContainer,
          borderRadius: BorderRadius.circular(12),
        ),
        child: Icon(Icons.delete_outline, color: colors.onErrorContainer),
      ),
      child: Card(
        margin: const EdgeInsets.symmetric(horizontal: 16, vertical: 4),
        child: CheckboxListTile(
          value: task.isDone,
          onChanged: (checked) => onToggle(checked ?? false),
          controlAffinity: ListTileControlAffinity.leading,
          title: Text(
            task.title,
            style: task.isDone
                ? TextStyle(
                    decoration: TextDecoration.lineThrough,
                    color: colors.outline,
                  )
                : null,
          ),
        ),
      ),
    );
  }
}
