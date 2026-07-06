// UNIT TESTS for the User model.
//
// Run with:  flutter test test/models/user_test.dart -r expanded
//
// Key ideas demonstrated:
//   * group()    - organizes related tests
//   * setUp()    - runs before EACH test (fresh state, no shared side effects)
//   * tearDown() - runs after EACH test (cleanup)
//   * test()     - a single test case
//   * expect()   - makes an assertion (actual, matcher)

import 'package:flutter_test/flutter_test.dart';
import 'package:week10_testing_demo/models/user.dart';

void main() {
  group('User', () {
    late User user;

    // setUp runs before every test in this group, so every test starts
    // with a brand-new User and tests never depend on each other.
    setUp(() {
      user = const User(name: 'Ada Lovelace', email: 'ada@nait.ca');
    });

    // tearDown runs after every test. Nothing to clean up here, but this
    // is where you would close files, streams, databases, etc.
    tearDown(() {
      // e.g. await database.close();
    });

    test('stores the name and email it was given', () {
      expect(user.name, equals('Ada Lovelace'));
      expect(user.email, equals('ada@nait.ca'));
    });

    test('toString returns "name <email>"', () {
      // This was the in-class exercise from the slides: test the
      // overridden toString() method.
      expect(user.toString(), equals('Ada Lovelace <ada@nait.ca>'));
    });

    test('two users with the same data are equal', () {
      const copy = User(name: 'Ada Lovelace', email: 'ada@nait.ca');
      expect(user, equals(copy));
      expect(user.hashCode, equals(copy.hashCode));
    });

    test('users with different emails are not equal', () {
      const other = User(name: 'Ada Lovelace', email: 'ada@example.com');
      expect(user, isNot(equals(other)));
    });
  });

  group('User.initials', () {
    test('uses first and last name', () {
      const user = User(name: 'Grace Hopper', email: 'grace@nait.ca');
      expect(user.initials, equals('GH'));
    });

    test('handles a single name', () {
      const user = User(name: 'Ada', email: 'ada@nait.ca');
      expect(user.initials, equals('A'));
    });

    test('handles middle names by using first and last', () {
      const user = User(name: 'Margaret Heafield Hamilton', email: 'm@n.ca');
      expect(user.initials, equals('MH'));
    });

    test('handles extra whitespace', () {
      const user = User(name: '  Alan   Turing  ', email: 'alan@nait.ca');
      expect(user.initials, equals('AT'));
    });

    test('returns "?" for an empty name', () {
      const user = User(name: '', email: 'x@nait.ca');
      expect(user.initials, equals('?'));
    });
  });

  group('User.hasValidEmail', () {
    test('accepts a normal email', () {
      const user = User(name: 'Ada', email: 'ada@nait.ca');
      expect(user.hasValidEmail, isTrue);
    });

    test('rejects an email without an @', () {
      const user = User(name: 'Ada', email: 'ada.nait.ca');
      expect(user.hasValidEmail, isFalse);
    });

    test('rejects an email without a domain', () {
      const user = User(name: 'Ada', email: 'ada@');
      expect(user.hasValidEmail, isFalse);
    });
  });
}
