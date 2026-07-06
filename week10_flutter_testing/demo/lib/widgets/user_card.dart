import 'package:flutter/material.dart';

import '../models/user.dart';

/// Displays a [User]'s avatar (initials), name, and email.
///
/// A small, self-contained widget like this is the classic target for a
/// *widget* test (see test/widgets/user_card_test.dart).
class UserCard extends StatelessWidget {
  final User user;

  const UserCard({super.key, required this.user});

  @override
  Widget build(BuildContext context) {
    return Card(
      margin: const EdgeInsets.all(12),
      child: ListTile(
        leading: CircleAvatar(
          child: Text(user.initials),
        ),
        title: Text(user.name),
        subtitle: Text(user.email),
        trailing: user.hasValidEmail
            ? const Icon(Icons.verified, color: Colors.green)
            : const Icon(Icons.error_outline, color: Colors.red),
      ),
    );
  }
}
