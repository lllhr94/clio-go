// Turns the reply's Markdown into blocks the reading view lays out.
//
// The parsing is package:markdown's (GitHub-flavoured, with tables); this
// file only maps its tree onto the few kinds of block the probe draws:
// headings, paragraphs, code, tables and Clio's cards.
import 'package:markdown/markdown.dart' as md;

/// A run of inline text, plain, bold or code.
class Run {
  const Run(this.text, {this.bold = false, this.code = false, this.italic = false});
  final String text;
  final bool bold;
  final bool code;
  final bool italic;
}

sealed class Block {
  const Block();
}

class Heading extends Block {
  const Heading(this.level, this.runs);
  final int level;
  final List<Run> runs;
}

class Paragraph extends Block {
  const Paragraph(this.runs);
  final List<Run> runs;
}

/// A fenced block. Clio's cards are fences whose language starts `clio-`.
class Fence extends Block {
  const Fence(this.language, this.code);
  final String language;
  final String code;

  bool get isCard => language.startsWith('clio-');
}

enum ColumnAlign { left, right, center }

class TableBlock extends Block {
  const TableBlock(this.header, this.rows, this.aligns);
  final List<List<Run>> header;
  final List<List<List<Run>>> rows;
  final List<ColumnAlign> aligns;
}

/// The part of [text] that is ready to show while a reply streams in.
///
/// A table's header row arrives before its delimiter row; until the
/// delimiter row is there the header would read as a paragraph, then jump
/// into a table. Lines that may be a table's start are held back until it
/// is clear they are.
String settled(String text) {
  final lines = text.split('\n');
  var keep = lines.length;
  // Walk back over trailing lines that start with a pipe.
  var i = lines.length - 1;
  while (i >= 0 && lines[i].trimLeft().startsWith('|')) {
    i--;
  }
  final first = i + 1;
  if (first < lines.length) {
    final hasDelimiter = first + 1 < lines.length &&
        RegExp(r'^\s*\|?\s*:?-{1,}').hasMatch(lines[first + 1]);
    if (!hasDelimiter) keep = first;
  }
  return lines.take(keep).join('\n');
}

/// Parses [text] into blocks.
List<Block> parse(String text) {
  final doc = md.Document(extensionSet: md.ExtensionSet.gitHubFlavored, encodeHtml: false);
  final nodes = doc.parse(text);
  final blocks = <Block>[];
  for (final node in nodes) {
    if (node is! md.Element) {
      final t = node.textContent.trim();
      if (t.isNotEmpty) blocks.add(Paragraph([Run(t)]));
      continue;
    }
    switch (node.tag) {
      case 'h1' || 'h2' || 'h3' || 'h4' || 'h5' || 'h6':
        blocks.add(Heading(int.parse(node.tag.substring(1)), runs(node)));
      case 'p':
        blocks.add(Paragraph(runs(node)));
      case 'pre':
        var language = '';
        var code = node.textContent;
        final children = node.children;
        if (children != null && children.isNotEmpty && children.first is md.Element) {
          final c = children.first as md.Element;
          final cls = c.attributes['class'] ?? '';
          if (cls.startsWith('language-')) language = cls.substring('language-'.length);
          code = c.textContent;
        }
        if (code.endsWith('\n')) code = code.substring(0, code.length - 1);
        blocks.add(Fence(language, code));
      case 'table':
        blocks.add(table(node));
      default:
        final t = node.textContent.trim();
        if (t.isNotEmpty) blocks.add(Paragraph([Run(t)]));
    }
  }
  return blocks;
}

List<Run> runs(md.Node node, {bool bold = false, bool italic = false}) {
  if (node is md.Text) return [Run(node.text, bold: bold, italic: italic)];
  if (node is! md.Element) return [Run(node.textContent, bold: bold, italic: italic)];
  switch (node.tag) {
    case 'code':
      return [Run(node.textContent, code: true)];
    case 'strong':
      bold = true;
    case 'em':
      italic = true;
    case 'br':
      return [const Run('\n')];
  }
  return [for (final c in node.children ?? const <md.Node>[]) ...runs(c, bold: bold, italic: italic)];
}

TableBlock table(md.Element node) {
  final header = <List<Run>>[];
  final rows = <List<List<Run>>>[];
  final aligns = <ColumnAlign>[];
  void walk(md.Element e) {
    for (final c in e.children ?? const <md.Node>[]) {
      if (c is! md.Element) continue;
      if (c.tag == 'tr') {
        final cells = <List<Run>>[];
        final isHeader = c.children?.any((x) => x is md.Element && x.tag == 'th') ?? false;
        for (final cell in c.children ?? const <md.Node>[]) {
          if (cell is! md.Element) continue;
          cells.add(runs(cell));
          if (isHeader) {
            final a = cell.attributes['align'] ?? cell.attributes['style'] ?? '';
            aligns.add(a.contains('right')
                ? ColumnAlign.right
                : a.contains('center')
                    ? ColumnAlign.center
                    : ColumnAlign.left);
          }
        }
        if (isHeader) {
          header.addAll(cells);
        } else {
          rows.add(cells);
        }
      } else {
        walk(c);
      }
    }
  }

  walk(node);
  return TableBlock(header, rows, aligns);
}
