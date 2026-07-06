/// A simple user model.
///
/// This is a plain Dart class with no Flutter dependencies, which makes it
/// a perfect candidate for *unit* testing (see test/models/user_test.dart).
class User {
  final String name;
  final String email;

  const User({required this.name, required this.email});

  /// The user's initials, e.g. "Ada Lovelace" -> "AL".
  ///
  /// Handles single names ("Ada" -> "A") and extra whitespace.
  String get initials {
    final parts =
        name.trim().split(RegExp(r'\s+')).where((p) => p.isNotEmpty).toList();
    if (parts.isEmpty) return '?';
    if (parts.length == 1) return parts.first[0].toUpperCase();
    return (parts.first[0] + parts.last[0]).toUpperCase();
  }

  /// Whether the email looks valid (very naive check, good enough for demo).
  bool get hasValidEmail {
    return RegExp(r'^[^@\s]+@[^@\s]+\.[^@\s]+$').hasMatch(email);
  }

  @override
  String toString() => '$name <$email>';

  @override
  bool operator ==(Object other) =>
      other is User && other.name == name && other.email == email;

  @override
  int get hashCode => Object.hash(name, email);
}
