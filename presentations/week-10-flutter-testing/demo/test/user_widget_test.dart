import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:week_10_testing/models/user.dart';
import 'package:week_10_testing/widgets/user_widget.dart';

void main() {
  testWidgets('UserWidget reveals name and email after tapping the button',
      (tester) async {
    const user = User(name: 'Nate', email: 'nate@nait.ca');

    // Pump the widget inside a MaterialApp so it has Directionality,
    // theming, and a Scaffold to live in.
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(body: UserWidget(user: user)),
      ),
    );

    // Finders describe WHAT to look for; they don't search until used.
    final nameFinder = find.text('Name: Nate');
    final emailFinder = find.text('Email: nate@nait.ca');
    final fabFinder = find.byType(FloatingActionButton);

    // When the widget first renders, no user info should be visible.
    expect(nameFinder, findsNothing);
    expect(emailFinder, findsNothing);

    // Emulate the user tapping the button.
    await tester.tap(fabFinder);

    // setState() schedules a rebuild, but the test environment does not
    // render new frames on its own — pump() draws the next frame.
    await tester.pump();

    // Now the user info should be on screen.
    expect(nameFinder, findsOneWidget);
    expect(emailFinder, findsOneWidget);
  });
}
