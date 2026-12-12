// Lays out the reply's blocks: headings, paragraphs, code, the wide table
// and Clio's cards. The whole reply sits in one SelectionArea, so text is
// chosen across paragraphs with a long press, while a plain drag scrolls.
import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';

import 'reply.dart';
import 'theme.dart';

/// The reply's blocks, one under the other.
class ReplyBlocks extends StatelessWidget {
  const ReplyBlocks({super.key, required this.blocks, required this.onOpenBoard});

  final List<Block> blocks;
  final void Function(String kind) onOpenBoard;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (final b in blocks)
          Padding(
            padding: EdgeInsets.only(bottom: b is Heading ? 10 : 16, top: b is Heading ? 14 : 0),
            child: _block(b),
          ),
      ],
    );
  }

  Widget _block(Block b) {
    switch (b) {
      case Heading(:final level, :final runs):
        return Text.rich(
          _spans(runs, Taotu.heading(level)),
          textAlign: TextAlign.start,
        );
      case Paragraph(:final runs):
        return Text.rich(_spans(runs, Taotu.body));
      case Fence(isCard: true, :final language, :final code):
        return switch (language) {
          'clio-image' => ImageCard(caption: code.trim(), onOpen: () => onOpenBoard('image')),
          'clio-chart' => ChartCard(onOpen: () => onOpenBoard('chart')),
          'clio-file' => FileCard(lines: code.trim().split('\n')),
          _ => CodeBox(code: code),
        };
      case Fence(:final code):
        return CodeBox(code: code);
      case TableBlock():
        return WideTable(table: b);
    }
  }
}

TextSpan _spans(List<Run> runs, TextStyle base) {
  return TextSpan(
    style: base,
    children: [
      for (final r in runs)
        TextSpan(
          text: r.text,
          style: r.code
              ? Taotu.inlineCode
              : TextStyle(
                  fontWeight: r.bold ? FontWeight.w600 : null,
                  fontStyle: r.italic ? FontStyle.italic : null,
                ),
        ),
    ],
  );
}

class CodeBox extends StatelessWidget {
  const CodeBox({super.key, required this.code});
  final String code;

  @override
  Widget build(BuildContext context) {
    return DecoratedBox(
      decoration: BoxDecoration(color: Taotu.surface, borderRadius: BorderRadius.circular(Taotu.radius)),
      child: SingleChildScrollView(
        scrollDirection: Axis.horizontal,
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
        child: Text(code, style: Taotu.code),
      ),
    );
  }
}

/// The ten-column table: wider than the phone, so it scrolls sideways on
/// its own, and its columns only grow as rows stream in.
class WideTable extends StatelessWidget {
  const WideTable({super.key, required this.table});
  final TableBlock table;

  @override
  Widget build(BuildContext context) {
    final cols = math.max(table.header.length, table.rows.fold(0, (m, r) => math.max(m, r.length)));
    TextAlign align(int i) => switch (i < table.aligns.length ? table.aligns[i] : ColumnAlign.left) {
          ColumnAlign.right => TextAlign.right,
          ColumnAlign.center => TextAlign.center,
          ColumnAlign.left => TextAlign.left,
        };
    Widget cell(List<Run>? runs, int i, {bool head = false}) => Padding(
          padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
          child: Text.rich(
            _spans(runs ?? const [], head ? Taotu.tableHead : Taotu.tableCell),
            textAlign: align(i),
            softWrap: false,
          ),
        );
    return DecoratedBox(
      decoration: BoxDecoration(
        border: Border.all(color: Taotu.line),
        borderRadius: BorderRadius.circular(Taotu.radius),
      ),
      child: ClipRRect(
        borderRadius: BorderRadius.circular(Taotu.radius),
        child: SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          child: Table(
            defaultColumnWidth: const IntrinsicColumnWidth(),
            border: TableBorder(horizontalInside: BorderSide(color: Taotu.line)),
            children: [
              TableRow(
                decoration: BoxDecoration(color: Taotu.surface),
                children: [for (var i = 0; i < cols; i++) cell(i < table.header.length ? table.header[i] : null, i, head: true)],
              ),
              for (final r in table.rows)
                TableRow(children: [for (var i = 0; i < cols; i++) cell(i < r.length ? r[i] : null, i)]),
            ],
          ),
        ),
      ),
    );
  }
}

class _Card extends StatelessWidget {
  const _Card({required this.children});
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(color: Taotu.surface, borderRadius: BorderRadius.circular(Taotu.radius)),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, spacing: 8, children: children),
    );
  }
}

class _CardButton extends StatelessWidget {
  const _CardButton(this.label, this.onTap);
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return SelectionContainer.disabled(
      child: TextButton(
        onPressed: onTap,
        style: TextButton.styleFrom(
          foregroundColor: Taotu.accent,
          padding: const EdgeInsets.symmetric(horizontal: 12),
          minimumSize: const Size(0, 36),
          shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(Taotu.radius - 4)),
          backgroundColor: Taotu.page,
        ),
        child: Text(label),
      ),
    );
  }
}

class ImageCard extends StatelessWidget {
  const ImageCard({super.key, required this.caption, required this.onOpen});
  final String caption;
  final VoidCallback onOpen;

  @override
  Widget build(BuildContext context) {
    return _Card(children: [
      ClipRRect(
        borderRadius: BorderRadius.circular(Taotu.radius - 4),
        child: Container(
          height: 150,
          width: double.infinity,
          color: Taotu.page,
          child: const CustomPaint(painter: DotsPainter()),
        ),
      ),
      Text(caption, style: Taotu.caption),
      _CardButton('展开图卡', onOpen),
    ]);
  }
}

class ChartCard extends StatelessWidget {
  const ChartCard({super.key, required this.onOpen});
  final VoidCallback onOpen;

  @override
  Widget build(BuildContext context) {
    return _Card(children: [
      SizedBox(height: 140, width: double.infinity, child: CustomPaint(painter: ChartPainter())),
      Text('一周阅读分钟数：${minutes.join(' / ')}', style: Taotu.caption),
      _CardButton('展开画布', onOpen),
    ]);
  }
}

class FileCard extends StatefulWidget {
  const FileCard({super.key, required this.lines});
  final List<String> lines;

  @override
  State<FileCard> createState() => _FileCardState();
}

class _FileCardState extends State<FileCard> {
  String chosen = '';

  @override
  Widget build(BuildContext context) {
    String line(int i) => i < widget.lines.length ? widget.lines[i] : '';
    return _Card(children: [
      Text(line(0), style: Taotu.code, maxLines: 1, overflow: TextOverflow.ellipsis),
      Text(line(1), style: Taotu.caption),
      Row(spacing: 10, children: [
        _CardButton('选中文件', () => setState(() => chosen = line(0))),
        if (chosen.isNotEmpty) Expanded(child: Text('已选中：$chosen', style: Taotu.caption)),
      ]),
    ]);
  }
}

/// Reading minutes, Monday first, as the MyGo probe's chart card.
const minutes = [15, 24, 18, 32, 48, 37, 42];

class ChartPainter extends CustomPainter {
  @override
  void paint(Canvas canvas, Size size) {
    const days = ['一', '二', '三', '四', '五', '六', '日'];
    final maxV = minutes.reduce(math.max).toDouble();
    final w = size.width / minutes.length;
    final bar = Paint()..color = Taotu.accent.withValues(alpha: 0.75);
    for (var i = 0; i < minutes.length; i++) {
      final h = (size.height - 22) * minutes[i] / maxV;
      final r = RRect.fromRectAndRadius(
        Rect.fromLTWH(i * w + w * 0.22, size.height - 18 - h, w * 0.56, h),
        const Radius.circular(4),
      );
      canvas.drawRRect(r, bar);
      final tp = TextPainter(
        text: TextSpan(text: days[i], style: Taotu.caption),
        textDirection: TextDirection.ltr,
      )..layout();
      tp.paint(canvas, Offset(i * w + (w - tp.width) / 2, size.height - tp.height));
    }
  }

  @override
  bool shouldRepaint(covariant CustomPainter oldDelegate) => false;
}

/// The six ink-dot shapes, two rows of three, about twenty dots each.
class DotsPainter extends CustomPainter {
  const DotsPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final dot = Paint()..color = Taotu.ink;
    final cw = size.width / 3, ch = size.height / 2;
    final r = math.min(cw, ch) * 0.32;
    for (var k = 0; k < 6; k++) {
      final c = Offset(cw * (k % 3) + cw / 2, ch * (k ~/ 3) + ch / 2);
      for (final p in shape(k, 20)) {
        canvas.drawCircle(c + p * r, math.max(1.6, r * 0.07), dot);
      }
    }
  }

  static List<Offset> shape(int k, int n) {
    final pts = <Offset>[];
    for (var i = 0; i < n; i++) {
      final t = i / n;
      final a = t * 2 * math.pi - math.pi / 2;
      switch (k) {
        case 0: // circle
          pts.add(Offset(math.cos(a), math.sin(a)));
        case 1: // filled disc, sunflower spiral
          final rr = math.sqrt((i + 0.5) / n);
          final g = i * 2.39996;
          pts.add(Offset(math.cos(g) * rr, math.sin(g) * rr));
        case 2: // triangle
          pts.add(_polygon(3, t));
        case 3: // square
          pts.add(_polygon(4, t, rotate: math.pi / 4));
        case 4: // star
          final rr = i.isEven ? 1.0 : 0.45;
          pts.add(Offset(math.cos(a) * rr, math.sin(a) * rr));
        default: // wave
          pts.add(Offset(t * 2 - 1, math.sin(t * 4 * math.pi) * 0.5));
      }
    }
    return pts;
  }

  static Offset _polygon(int sides, double t, {double rotate = 0}) {
    final f = t * sides;
    final i = f.floor();
    final u = f - i;
    Offset v(int j) {
      final a = j / sides * 2 * math.pi - math.pi / 2 + rotate;
      return Offset(math.cos(a), math.sin(a));
    }

    return Offset.lerp(v(i), v(i + 1), u)!;
  }

  @override
  bool shouldRepaint(covariant CustomPainter oldDelegate) => false;
}

/// A drawing opened whole: pan with a finger, pinch to zoom, and back to
/// the reply where it was.
class BoardPage extends StatelessWidget {
  const BoardPage({super.key, required this.kind});
  final String kind;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: Taotu.page,
      appBar: AppBar(
        backgroundColor: Taotu.page,
        surfaceTintColor: Colors.transparent,
        title: Text(kind == 'chart' ? '阅读分钟数' : '墨点球的六种形状', style: Taotu.heading(3)),
        leading: IconButton(icon: const Icon(Icons.arrow_back_ios_new), onPressed: () => Navigator.pop(context)),
      ),
      body: InteractiveViewer(
        minScale: 0.6,
        maxScale: 5,
        boundaryMargin: const EdgeInsets.all(120),
        child: Center(
          child: AspectRatio(
            aspectRatio: kind == 'chart' ? 1.4 : 1.5,
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: CustomPaint(painter: kind == 'chart' ? ChartPainter() : const DotsPainter()),
            ),
          ),
        ),
      ),
    );
  }
}
