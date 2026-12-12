import 'dart:io';

import 'package:clio_flutter_probe/frame_stats.dart';
import 'package:clio_flutter_probe/main.dart';
import 'package:clio_flutter_probe/reply.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

final sample = File('assets/reading-sample.md').readAsStringSync();

Future<void> pumpProbe(WidgetTester tester, {bool autoStart = false}) async {
  tester.view.physicalSize = const Size(390, 760);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(ProbeApp(sample: sample, stats: FrameStats(), autoStart: autoStart));
  await tester.pump();
}

ScrollPosition replyScroll(WidgetTester tester) => tester
    .state<ScrollableState>(find.descendant(of: find.byKey(const Key('reply')), matching: find.byType(Scrollable)).first)
    .position;

void main() {
  test('the sample parses into the blocks the MyGo probe shows', () {
    final blocks = parse(sample);
    expect(blocks.whereType<Heading>().length, 11);
    expect(blocks.whereType<TableBlock>().length, 1);
    final table = blocks.whereType<TableBlock>().single;
    expect(table.header.length, 10);
    expect(table.rows.length, 4);
    expect(blocks.whereType<Fence>().map((f) => f.language), ['go', 'clio-chart', 'clio-image', 'clio-file', 'text']);
  });

  test('a table header waits for its delimiter row', () {
    expect(settled('前文\n\n| 日期 | 起读 |'), '前文\n');
    expect(settled('前文\n\n| 日期 | 起读 |\n| --- | ---: |'), '前文\n\n| 日期 | 起读 |\n| --- | ---: |');
    expect(settled('前文\n\n| 日期 | 起读 |\n| --- | ---: |\n| 周一 | 21'), endsWith('| 周一 | 21'));
  });

  testWidgets('a finger held, then dragged over the text, scrolls it', (tester) async {
    await pumpProbe(tester);
    final before = replyScroll(tester).pixels;
    final gesture = await tester.startGesture(const Offset(200, 400));
    await tester.pump(const Duration(milliseconds: 150));
    for (var i = 1; i <= 20; i++) {
      await gesture.moveTo(Offset(200, 400 - i * 12.0));
      await tester.pump(const Duration(milliseconds: 16));
    }
    await gesture.up();
    await tester.pumpAndSettle();
    expect(replyScroll(tester).pixels - before, greaterThan(200));
  });

  testWidgets('a long press on iOS selects a word and offers Copy', (tester) async {
    debugDefaultTargetPlatformOverride = TargetPlatform.iOS;
    try {
      await pumpProbe(tester);
      await tester.longPress(find.textContaining('夜里只开一盏小灯', findRichText: true).first);
      await tester.pumpAndSettle();
      expect(find.text('Copy'), findsOneWidget);
    } finally {
      debugDefaultTargetPlatformOverride = null;
    }
  });

  testWidgets('the steady stream writes the whole reply and follows it', (tester) async {
    await pumpProbe(tester, autoStart: true);
    final state = tester.state<ProbePageState>(find.byType(ProbePage));
    for (var i = 0; i < 400 && state.streaming; i++) {
      await tester.pump(const Duration(milliseconds: 80));
    }
    expect(state.streaming, isFalse);
    await tester.pump(const Duration(seconds: 2));
    expect(find.textContaining('十 · 收笔', findRichText: true), findsOneWidget);
    expect(state.following, isTrue);
    final p = replyScroll(tester);
    expect(p.maxScrollExtent - p.pixels, lessThan(1));
  });

  testWidgets('a drag while streaming stops following, and the chip resumes it', (tester) async {
    await pumpProbe(tester, autoStart: true);
    final state = tester.state<ProbePageState>(find.byType(ProbePage));
    for (var i = 0; i < 60; i++) {
      await tester.pump(const Duration(milliseconds: 80));
    }
    await tester.dragFrom(const Offset(200, 300), const Offset(0, 250));
    await tester.pump();
    expect(state.following, isFalse);
    expect(find.text('跟随出字'), findsOneWidget);
    await tester.tap(find.text('跟随出字'));
    await tester.pump();
    expect(state.following, isTrue);
    for (var i = 0; i < 400 && state.streaming; i++) {
      await tester.pump(const Duration(milliseconds: 80));
    }
    await tester.pump(const Duration(seconds: 2));
  });

  test('frame gaps sort into on time and missed refreshes', () {
    final s = GapSummary.of([8.3, 8.4, 16.6, 8.3, 25.0, 40.0], 1000 / 120);
    expect(s.count, 6);
    expect(s.onTime, closeTo(3 / 6, 1e-9));
    expect(s.missedOne, closeTo(1 / 6, 1e-9));
    expect(s.missedMore, closeTo(2 / 6, 1e-9));
    expect(s.within33, closeTo(5 / 6, 1e-9));
  });
}
