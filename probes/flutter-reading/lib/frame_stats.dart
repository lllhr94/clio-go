// Frame pacing, measured the way issue #15 measured MyGo on the iPhone:
// the gap between one frame and the next, split by whether a finger is
// on the screen. A gap of one refresh (8.3 ms at 120 Hz) is a frame on
// time; two refreshes means one was missed.
import 'dart:ui' as ui;

import 'package:flutter/scheduler.dart';

class FrameStats {
  FrameStats() {
    SchedulerBinding.instance.addPersistentFrameCallback(_onFrame);
    SchedulerBinding.instance.addTimingsCallback(_onTimings);
  }

  /// Fingers on the screen now.
  int fingers = 0;

  /// Frame gaps while a finger was down, and while none was, in ms.
  final List<double> dragGaps = [];
  final List<double> freeGaps = [];

  /// Build and raster time of each frame, in ms.
  final List<double> build = [];
  final List<double> raster = [];

  Duration? _last;
  bool _lastDragging = false;

  /// Gaps longer than this are the app standing still, not a dropped frame.
  static const idle = 100.0;

  double get refreshRate {
    final views = ui.PlatformDispatcher.instance.views;
    final rate = views.isEmpty ? 60.0 : views.first.display.refreshRate;
    return rate > 0 ? rate : 60.0;
  }

  double get period => 1000 / refreshRate;

  void _onFrame(Duration stamp) {
    final dragging = fingers > 0;
    final last = _last;
    _last = stamp;
    if (last != null) {
      final gap = (stamp - last).inMicroseconds / 1000;
      if (gap > 0 && gap < idle) {
        // A gap belongs to the drag when the finger was down at either end.
        (dragging || _lastDragging ? dragGaps : freeGaps).add(gap);
      }
    }
    _lastDragging = dragging;
  }

  void _onTimings(List<ui.FrameTiming> timings) {
    for (final t in timings) {
      build.add(t.buildDuration.inMicroseconds / 1000);
      raster.add(t.rasterDuration.inMicroseconds / 1000);
    }
  }

  void reset() {
    dragGaps.clear();
    freeGaps.clear();
    build.clear();
    raster.clear();
    _last = null;
  }

  /// The gaps sorted into: on time, one refresh missed, more missed, and
  /// the share within 33 ms (the bar #15 sets).
  GapSummary summarize(List<double> gaps) => GapSummary.of(gaps, period);

  String report() {
    final d = summarize(dragGaps);
    final f = summarize(freeGaps);
    return [
      'Flutter 小样帧统计',
      '屏幕 ${refreshRate.toStringAsFixed(0)} Hz（一次刷新 ${period.toStringAsFixed(1)} ms）',
      '手指按住时：${d.line()}',
      '手指松开后：${f.line()}',
      '单帧构建：中位数 ${median(build).toStringAsFixed(2)} ms，95% ${pct(build, 0.95).toStringAsFixed(2)} ms',
      '单帧绘制：中位数 ${median(raster).toStringAsFixed(2)} ms，95% ${pct(raster, 0.95).toStringAsFixed(2)} ms',
    ].join('\n');
  }
}

class GapSummary {
  GapSummary(this.count, this.onTime, this.missedOne, this.missedMore, this.within33, this.medianGap);

  factory GapSummary.of(List<double> gaps, double period) {
    if (gaps.isEmpty) return GapSummary(0, 0, 0, 0, 0, 0);
    var onTime = 0, one = 0, more = 0, w33 = 0;
    for (final g in gaps) {
      if (g < period * 1.5) {
        onTime++;
      } else if (g < period * 2.5) {
        one++;
      } else {
        more++;
      }
      if (g <= 33.4) w33++;
    }
    final n = gaps.length;
    return GapSummary(n, onTime / n, one / n, more / n, w33 / n, median(gaps));
  }

  final int count;
  final double onTime;
  final double missedOne;
  final double missedMore;
  final double within33;
  final double medianGap;

  static String p(double v) => '${(v * 100).toStringAsFixed(1)}%';

  String line() => count == 0
      ? '还没有数据'
      : '$count 帧，间隔中位数 ${medianGap.toStringAsFixed(1)} ms，准时 ${p(onTime)}，'
          '漏一次 ${p(missedOne)}，漏更多 ${p(missedMore)}，33 ms 内 ${p(within33)}';
}

double median(List<double> xs) => pct(xs, 0.5);

double pct(List<double> xs, double q) {
  if (xs.isEmpty) return 0;
  final s = [...xs]..sort();
  final i = ((s.length - 1) * q).round();
  return s[i];
}
