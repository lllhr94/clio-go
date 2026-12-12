// The paces a model can deliver its reply in, the same three the MyGo
// reading probe uses: steady, in bursts, or steady with one long pause in
// the middle of the wide table.
import 'dart:math';

enum Rhythm {
  steady('稳定'),
  burst('突发'),
  pause('停顿');

  const Rhythm(this.label);
  final String label;
}

/// How a rhythm hands out the reply: [next] says how many characters come
/// now, and [wait] how long until the next chunk.
class Cadence {
  Cadence(this.rhythm, {this.seed = 14, required this.tableAt}) {
    restart();
  }

  final Rhythm rhythm;
  final int seed;

  /// Where the wide table starts, in characters.
  final int tableAt;

  static const chunk = 40;
  static const pace = Duration(milliseconds: 80);

  late Random _rng;
  bool _paused = false;
  Duration wait = pace;

  void restart() {
    _rng = Random(seed);
    _paused = false;
    wait = rhythm == Rhythm.burst ? const Duration(milliseconds: 40) : pace;
  }

  int next(int shown) {
    switch (rhythm) {
      case Rhythm.burst:
        var ms = 60 + _rng.nextInt(420);
        if (_rng.nextInt(6) == 0) ms += 200 + _rng.nextInt(300);
        wait = Duration(milliseconds: ms);
        var n = 80 + _rng.nextInt(420);
        if (_rng.nextInt(5) == 0) n += 400 + _rng.nextInt(600);
        return n;
      case Rhythm.pause:
        if (!_paused && shown >= tableAt + 80) {
          _paused = true;
          wait = const Duration(milliseconds: 1500);
        } else {
          wait = pace;
        }
        return chunk;
      case Rhythm.steady:
        wait = pace;
        return chunk;
    }
  }
}
