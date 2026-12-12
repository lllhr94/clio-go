// Clio reading probe, in Flutter: the same five-thousand-character reply
// as the MyGo probe at the repository's root, streamed in by a mock model,
// so the two can be held side by side on the same iPhone.
//
// What to compare is in README.md: slow drags, a drag that starts on the
// text, long-press selection, Chinese input, and following the stream.
import 'dart:async';
import 'dart:math' as math;

import 'package:flutter/gestures.dart';
import 'package:flutter/scheduler.dart';
import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import 'frame_stats.dart';
import 'reading_view.dart';
import 'reply.dart';
import 'rhythm.dart';
import 'theme.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  // Fingers are sampled at the screen's refresh, not when their events
  // happen to arrive, so a slow drag moves the page every frame.
  GestureBinding.instance.resamplingEnabled = true;
  final sample = await rootBundle.loadString('assets/reading-sample.md');
  runApp(ProbeApp(sample: sample, stats: FrameStats()));
}

class ProbeApp extends StatelessWidget {
  const ProbeApp({super.key, required this.sample, required this.stats, this.autoStart = true});

  final String sample;
  final FrameStats stats;
  final bool autoStart;

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Clio Flutter 小样',
      debugShowCheckedModeBanner: false,
      theme: ThemeData(
        colorScheme: ColorScheme.fromSeed(seedColor: Taotu.accent, surface: Taotu.page),
        scaffoldBackgroundColor: Taotu.page,
        textSelectionTheme: TextSelectionThemeData(
          selectionColor: Taotu.accent.withValues(alpha: 0.22),
          selectionHandleColor: Taotu.accent,
          cursorColor: Taotu.accent,
        ),
      ),
      home: ProbePage(sample: sample, stats: stats, autoStart: autoStart),
    );
  }
}

class ProbePage extends StatefulWidget {
  const ProbePage({super.key, required this.sample, required this.stats, this.autoStart = true});

  final String sample;
  final FrameStats stats;
  final bool autoStart;

  @override
  State<ProbePage> createState() => ProbePageState();
}

class ProbePageState extends State<ProbePage> with SingleTickerProviderStateMixin {
  late final List<int> runes = widget.sample.runes.toList();
  late final int tableAt = () {
    final i = widget.sample.indexOf('\n| 日期');
    return i < 0 ? runes.length ~/ 3 : widget.sample.substring(0, i + 1).runes.length;
  }();

  final scroll = ScrollController();
  final input = TextEditingController();
  late final Ticker follower = createTicker(_follow);

  Rhythm rhythm = Rhythm.steady;
  late Cadence cadence = Cadence(rhythm, tableAt: tableAt);
  Timer? timer;
  int shown = 0;
  String asked = '';

  /// Whether the page glides along with the text as it is written. A
  /// finger dragging the page stops it; scrolling back to the end starts
  /// it again.
  bool following = true;
  Duration _lastTick = Duration.zero;

  int _parsedAt = -1;
  List<Block> _blocks = const [];

  bool get streaming => shown < runes.length;

  @override
  void initState() {
    super.initState();
    if (widget.autoStart) {
      restart();
    } else {
      shown = runes.length;
    }
  }

  @override
  void dispose() {
    timer?.cancel();
    follower.dispose();
    scroll.dispose();
    input.dispose();
    super.dispose();
  }

  void restart() {
    timer?.cancel();
    cadence = Cadence(rhythm, tableAt: tableAt);
    setState(() {
      shown = 0;
      following = true;
    });
    if (scroll.hasClients) scroll.jumpTo(0);
    _schedule(cadence.wait);
  }

  void _schedule(Duration wait) {
    timer = Timer(wait, () {
      if (!mounted) return;
      setState(() => shown = math.min(runes.length, shown + cadence.next(shown)));
      _startFollowing();
      if (streaming) _schedule(cadence.wait);
    });
  }

  void _startFollowing() {
    if (following && !follower.isActive) {
      _lastTick = Duration.zero;
      follower.start();
    }
  }

  void _follow(Duration elapsed) {
    if (!scroll.hasClients || !following) {
      follower.stop();
      return;
    }
    final dt = _lastTick == Duration.zero ? 16.0 : (elapsed - _lastTick).inMicroseconds / 1000;
    _lastTick = elapsed;
    final p = scroll.position;
    final gap = p.maxScrollExtent - p.pixels;
    if (gap <= 0.5) {
      if (!streaming) follower.stop();
      return;
    }
    // Ease toward the end, so new lines slide in rather than jump.
    final step = gap * (1 - math.exp(-dt / 140));
    scroll.jumpTo(p.pixels + math.max(step, math.min(gap, 0.5)));
  }

  bool get atEnd => !scroll.hasClients || scroll.position.maxScrollExtent - scroll.position.pixels < 48;

  List<Block> get blocks {
    if (_parsedAt != shown) {
      _parsedAt = shown;
      _blocks = parse(settled(String.fromCharCodes(runes, 0, shown)));
    }
    return _blocks;
  }

  void _openBoard(String kind) {
    Navigator.of(context).push(MaterialPageRoute<void>(builder: (_) => BoardPage(kind: kind)));
  }

  void _send() {
    final text = input.text.trim();
    if (text.isEmpty) return;
    input.clear();
    setState(() => asked = text);
    restart();
  }

  @override
  Widget build(BuildContext context) {
    return Listener(
      onPointerDown: (e) => widget.stats.fingers++,
      onPointerUp: (e) => widget.stats.fingers = math.max(0, widget.stats.fingers - 1),
      onPointerCancel: (e) => widget.stats.fingers = math.max(0, widget.stats.fingers - 1),
      child: Scaffold(
        body: SafeArea(
          bottom: false,
          child: Column(
            children: [
              _topBar(),
              Expanded(child: _reply()),
              _composer(),
            ],
          ),
        ),
      ),
    );
  }

  Widget _topBar() {
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 6, 8, 6),
      child: Row(
        children: [
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text('Flutter 小样', style: Taotu.heading(3)),
                Text(
                  streaming ? '正在出字 $shown / ${runes.length} 字' : '已写完 ${runes.length} 字',
                  style: Taotu.caption,
                ),
              ],
            ),
          ),
          for (final r in Rhythm.values)
            Padding(
              padding: const EdgeInsets.only(left: 4),
              child: ChoiceChip(
                label: Text(r.label),
                selected: rhythm == r,
                showCheckmark: false,
                visualDensity: VisualDensity.compact,
                onSelected: (_) {
                  rhythm = r;
                  restart();
                },
              ),
            ),
          IconButton(tooltip: '重新出字', icon: const Icon(Icons.refresh), onPressed: restart),
        ],
      ),
    );
  }

  Widget _reply() {
    return Stack(
      children: [
        NotificationListener<ScrollNotification>(
          onNotification: (n) {
            if (n.depth != 0) return false;
            if (n is ScrollStartNotification && n.dragDetails != null) {
              // The reader took the page: stop gliding along.
              if (following) setState(() => following = false);
            } else if (n is ScrollEndNotification && !following && atEnd && streaming) {
              setState(() => following = true);
              _startFollowing();
            }
            return false;
          },
          child: SelectionArea(
            child: Scrollbar(
              controller: scroll,
              child: SingleChildScrollView(
                key: const Key('reply'),
                controller: scroll,
                padding: const EdgeInsets.fromLTRB(20, 8, 20, 32),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    if (asked.isNotEmpty)
                      Align(
                        alignment: Alignment.centerRight,
                        child: Container(
                          margin: const EdgeInsets.only(bottom: 18, left: 48),
                          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
                          decoration: BoxDecoration(color: Taotu.surface, borderRadius: BorderRadius.circular(20)),
                          child: Text(asked, style: Taotu.body),
                        ),
                      ),
                    ReplyBlocks(blocks: blocks, onOpenBoard: _openBoard),
                  ],
                ),
              ),
            ),
          ),
        ),
        Positioned(top: 4, right: 12, child: StatsPill(stats: widget.stats)),
        if (!following && streaming)
          Positioned(
            bottom: 12,
            left: 0,
            right: 0,
            child: Center(
              child: ActionChip(
                avatar: const Icon(Icons.arrow_downward, size: 16),
                label: const Text('跟随出字'),
                backgroundColor: Taotu.elevated,
                onPressed: () {
                  setState(() => following = true);
                  _startFollowing();
                },
              ),
            ),
          ),
      ],
    );
  }

  Widget _composer() {
    final bottom = MediaQuery.paddingOf(context).bottom;
    return Container(
      padding: EdgeInsets.fromLTRB(12, 8, 12, 8 + bottom),
      decoration: const BoxDecoration(
        color: Taotu.page,
        border: Border(top: BorderSide(color: Taotu.line, width: 0.5)),
      ),
      child: Container(
        padding: const EdgeInsets.only(left: 16, right: 4),
        decoration: BoxDecoration(
          color: Taotu.elevated,
          borderRadius: BorderRadius.circular(28),
          border: Border.all(color: Taotu.line),
        ),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.end,
          children: [
            Expanded(
              child: TextField(
                controller: input,
                minLines: 1,
                maxLines: 6,
                style: Taotu.body,
                decoration: const InputDecoration(
                  hintText: '试试中文输入，发送后重新出字',
                  border: InputBorder.none,
                  isDense: true,
                  contentPadding: EdgeInsets.symmetric(vertical: 12),
                ),
                onSubmitted: (_) => _send(),
              ),
            ),
            IconButton(
              icon: const Icon(Icons.arrow_upward),
              style: IconButton.styleFrom(backgroundColor: Taotu.prose, foregroundColor: Taotu.page),
              onPressed: _send,
            ),
          ],
        ),
      ),
    );
  }
}

/// A small live readout of frame pacing; tap it for the full numbers.
class StatsPill extends StatefulWidget {
  const StatsPill({super.key, required this.stats});
  final FrameStats stats;

  @override
  State<StatsPill> createState() => _StatsPillState();
}

class _StatsPillState extends State<StatsPill> {
  Timer? _tick;

  @override
  void initState() {
    super.initState();
    _tick = Timer.periodic(const Duration(milliseconds: 500), (_) {
      if (mounted) setState(() {});
    });
  }

  @override
  void dispose() {
    _tick?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final s = widget.stats;
    final d = s.summarize(s.dragGaps);
    final text = d.count == 0
        ? '${s.refreshRate.toStringAsFixed(0)} Hz · 拖一拖'
        : '拖动准时 ${GapSummary.p(d.onTime)} · ${d.medianGap.toStringAsFixed(1)} ms';
    return SelectionContainer.disabled(
      child: Material(
        color: Taotu.elevated.withValues(alpha: 0.92),
        shape: const StadiumBorder(side: BorderSide(color: Taotu.line)),
        child: InkWell(
          customBorder: const StadiumBorder(),
          onTap: () => showModalBottomSheet<void>(
            context: context,
            backgroundColor: Taotu.elevated,
            builder: (_) => StatsSheet(stats: s),
          ),
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
            child: Text(text, style: Taotu.caption.copyWith(fontFeatures: const [FontFeature.tabularFigures()])),
          ),
        ),
      ),
    );
  }
}

class StatsSheet extends StatefulWidget {
  const StatsSheet({super.key, required this.stats});
  final FrameStats stats;

  @override
  State<StatsSheet> createState() => _StatsSheetState();
}

class _StatsSheetState extends State<StatsSheet> {
  bool copied = false;

  @override
  Widget build(BuildContext context) {
    final report = widget.stats.report();
    return SafeArea(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(20, 20, 20, 12),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          spacing: 12,
          children: [
            SelectableText(report, style: Taotu.body.copyWith(fontSize: 14)),
            const Text(
              '「准时」是两帧相隔一次刷新；「漏一次」是相隔两次刷新，就是 #15 里慢速拖动的那种一顿。超过 100 ms 的间隔算停住，不计入。',
              style: Taotu.caption,
            ),
            Row(spacing: 8, children: [
              FilledButton(
                onPressed: () {
                  Clipboard.setData(ClipboardData(text: report));
                  setState(() => copied = true);
                },
                child: Text(copied ? '已复制' : '复制'),
              ),
              OutlinedButton(
                onPressed: () => setState(widget.stats.reset),
                child: const Text('清零'),
              ),
            ]),
          ],
        ),
      ),
    );
  }
}
