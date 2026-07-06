// WIDGET TESTS for UserCard.
//
// Run with:  flutter test test/widgets/user_card_test.dart -r expanded
//
// Key ideas demonstrated:
//   * testWidgets() - like test(), but gives you a WidgetTester
//   * tester.pumpWidget() - builds a widget tree in the test environment
//   * find.text / find.byType / find.byIcon - Finders locate widgets
//   * findsOneWidget / findsNothing - Matchers verify what was found
//   * widgets must be wrapped in MaterialApp so they have Directionality,
//     theme, etc.

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:week10_testing_demo/models/user.dart';
import 'package:week10_testing_demo/widgets/user_card.dart';

void main() {
  // A tiny helper so every test doesn't repeat the MaterialApp boilerplate.
  Widget wrap(Widget child) => MaterialApp(home: Scaffold(body: child));

  group('UserCard', () {
    const user = User(name: 'Ada Lovelace', email: 'ada@nait.ca');

    testWidgets('shows the user name and email', (tester) async {
      await tester.pumpWidget(wrap(const UserCard(user: user)));

      expect(find.text('Ada Lovelace'), findsOneWidget);
      expect(find.text('ada@nait.ca'), findsOneWidget);
    });

    testWidgets('shows the initials in a CircleAvatar', (tester) async {
      await tester.pumpWidget(wrap(const UserCard(user: user)));

      expect(find.byType(CircleAvatar), findsOneWidget);
      expect(find.text('AL'), findsOneWidget);
    });

    testWidgets('does NOT show some other user', (tester) async {
      await tester.pumpWidget(wrap(const UserCard(user: user)));

      // findsNothing: asserting what is absent is just as useful as
      // asserting what is present.
      expect(find.text('Grace Hopper'), findsNothing);
    });

    testWidgets('shows a verified icon for a valid email', (tester) async {
      await tester.pumpWidget(wrap(const UserCard(user: user)));

      expect(find.byIcon(Icons.verified), findsOneWidget);
      expect(find.byIcon(Icons.error_outline), findsNothing);
    });

    testWidgets('shows an error icon for an invalid email', (tester) async {
      const badUser = User(name: 'Bad Email', email: 'not-an-email');
      await tester.pumpWidget(wrap(const UserCard(user: badUser)));

      expect(find.byIcon(Icons.error_outline), findsOneWidget);
      expect(find.byIcon(Icons.verified), findsNothing);
    });
  });
}
