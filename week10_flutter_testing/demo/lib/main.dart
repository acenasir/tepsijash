import 'package:flutter/material.dart';

import 'models/user.dart';
import 'screens/task_screen.dart';

void main() {
  runApp(const TestingDemoApp());
}

class TestingDemoApp extends StatelessWidget {
  const TestingDemoApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Week 10 Testing Demo',
      debugShowCheckedModeBanner: false,
      theme: ThemeData(
        colorScheme: ColorScheme.fromSeed(seedColor: Colors.deepPurple),
        useMaterial3: true,
      ),
      home: const TaskScreen(
        user: User(name: 'Ada Lovelace', email: 'ada@nait.ca'),
      ),
    );
  }
}
