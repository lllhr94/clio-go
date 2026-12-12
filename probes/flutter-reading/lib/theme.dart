// The light Taotu colors and type of the Windows client
// (cmd/clio/theme/taotu.go), so the two probes read alike.
import 'package:material_ui/material_ui.dart';

abstract final class Taotu {
  static const page = Color(0xFFF9F7F1);
  static const surface = Color(0xFFF1EEE5);
  static const elevated = Color(0xFFFFFEFB);
  static const line = Color(0xFFE4DFD4);
  static const prose = Color(0xFF1C1A17);
  static const text = Color(0xFF24211D);
  static const muted = Color(0xFF676158);
  static const accent = Color(0xFFB44A22);
  static const ink = Color(0xFF24211D);

  static const radius = 14.0;
  static const mono = ['Menlo', 'Courier'];

  static const body = TextStyle(fontSize: 16, height: 1.65, color: text);
  static const caption = TextStyle(fontSize: 13, height: 1.35, color: muted);
  static const code = TextStyle(fontSize: 12.5, height: 1.5, color: text, fontFamily: 'Menlo', fontFamilyFallback: mono);
  static const inlineCode = TextStyle(fontSize: 14, fontFamily: 'Menlo', fontFamilyFallback: mono, backgroundColor: surface);
  static const tableHead = TextStyle(fontSize: 14, height: 1.35, color: prose, fontWeight: FontWeight.w600);
  static const tableCell = TextStyle(fontSize: 14, height: 1.35, color: text);

  static TextStyle heading(int level) => TextStyle(
        fontSize: switch (level) { 1 => 22, 2 => 19, _ => 17 },
        height: 1.35,
        fontWeight: FontWeight.w700,
        color: prose,
      );
}
