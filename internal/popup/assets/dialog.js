// Native permission window ("Gate"). Reads one JSON argument and prints one line on
// stdout: first the started marker (the window is up), then the index of the pressed button, "cancel" when the window disappeared, or the
// timeout marker when the wait is over. After the marker the script does not exit: the
// window turns into a reminder ("Waiting in VS Code") that never prints again and exits
// by itself (or, with req.reminder off, the window just closes). No network, no sockets, writes
// nothing; the one file it removes is req.slot_file, its stacking position, when the window ends. It
// reads, in the reminder, two event timestamp files (the session's and the request's own call). The reminder may start the
// programs of req.open_action (prepared by the hook, run without a shell, only after a click or
// Cmd-Return on the armed button; see runOpen). The sound is played by the hook (afplay), not here.
//
// Top to bottom: header band (chip, project, folder and branch, the mark as a badge on the
// right content edge), the action sentence, check lines, the command box, the agent's reason,
// the two verdict buttons, two "for a time" rows, the footer (its sentence counts down, see
// footerText); what the footer shows of the
// brand depends on layout.brand_variant (a: a brand line, b: a band, c: nothing). Dark only. Every colour,
// size, space, radius, duration and curve comes from the request ("tokens", built from
// data/tokens.toml); every string comes from the request (data/messages.toml). This file
// has no colour or style literal; a test enforces it.
//
// Learning (optional): the question may carry one suggestion row (req.learn) under the
// buttons with two small actions; a click on one of them (and only a click, never a key)
// runs the guard (runTool, req.learn_run). A request with kind "review" builds the review
// window instead (held, Esc or Close ends it, no countdown, answers nothing). Debug field
// debug_click ("kind" or "kind:id", dry runs, tests only) makes the self test click once.
//
// Bridge rules: an Objective-C nil argument is written $(), never null (JXA turns a
// JavaScript null into an NSNull object and AppKit crashes). Animations are timer driven
// frame updates in the event loop, not callbacks, so nothing here needs a retained block.
// See "Known pitfalls of the JXA bridge" in docs/design.md.
//
// Debug fields (optional, set only by hand or by tests; the hook never sends them). They
// only change what is drawn or run, never which index is printed:
//   debug_skip: "hover", "cue", "countdown", "keys", "spaces", "layers", "fade",
//               "activate", "level", "nonactivating", "animations".
//   debug_focus: how the window asks for focus, see requestFocus.
//   debug_screen_height: points; the visible screen height the layout and the self test
//   assume, so tests do not depend on the screen of the machine they run on.
//   debug_state: "reminder" builds the reminder state instead of the question; "expanded" opens the
//   review box of a long command from the start.
//   headless: never order the window front (protocol tests without a visible window).
//   auto_close_ms: close after this many milliseconds and print "cancel".
//   render_png: path; dry runs only. Draws the built window into a PNG file.
//   debug_events: true logs the mouse and key events the script receives on stderr as
//                 "zaslon-popup: input {json}" lines (see recordInput): every click, key
//                 and modifier event up to input_log_max lines; pointer moves and scrolls
//                 only as counts and hover changes; one summary line at the end.
// Diagnostics the hook always gets: at each time in probe_ms after the window is ordered
// front, one stderr line "zaslon-popup: probe {json}" with numbers only (see probeLine).
//
// Clicks: the answers are plain views. The loop hit-tests left mouse events itself
// (hitEntry, pointer) instead of using NSButton target and action: a control's target is
// weak, and the JavaScript wrapper of a handler object is garbage collected, after which
// every click went to a nil target and did nothing.
ObjC.import("AppKit");
ObjC.import("QuartzCore");
ObjC.import("stdlib");
ObjC.import("unistd");

// Technical constants only: nothing here describes how the window looks.
const HEX_RADIX = 16;
const BYTE_MAX = 255;
const HEX_RGB_LENGTH = 7;
const ALPHA_CHANNEL = 3;
const THIRD = 3;
const POLL_SECONDS = 0.05;
const FRAME_SECONDS = 0.016;
const LEVEL_FLOATING = 3;
const KEY_ESCAPE = 53;
const KEY_RETURN = 36;
const KEY_ENTER = 76;
const KEY_DIGIT_1 = 18;
const MS_PER_SECOND = 1000;

// The clock of every wait, animation and countdown: the time the Mac has been awake, which a
// wall clock step (the clock is set after a start without a battery, a sync after wake) cannot
// move. A step of the wall clock must never end the wait of a window that just opened. Time
// asleep does not count (the clock stops with the Mac), so a window left open over a night still
// waits when the person returns. The hook's own wait (Go timers, same stopped clock) agrees.
const PROCESS_INFO = $.NSProcessInfo.processInfo;
function uptimeMs() {
  return Number(PROCESS_INFO.systemUptime) * MS_PER_SECOND;
}
const SECONDS_PER_MINUTE = 60;
const SHOWN_LOG_MS = 250;
const EVENT_POLL_MS = 500;
const SCROLL_SLACK = 1;
const ASCII_MAX = 127;
const UNBOUNDED = 100000;
const NO_MODIFIERS = 0;
const BEZIER_STEPS = 24;
const BEZIER_COEFFICIENT = 3;
const CANCEL = "cancel";
const DRY = "dry";
const DEFAULT_FOCUS = "regardless";
const PROBE_PREFIX = "zaslon-popup: probe ";
const INPUT_PREFIX = "zaslon-popup: input ";
const LEARN_PREFIX = "zaslon-popup: learn ";
const OPEN_PREFIX = "zaslon-popup: open ";
const SELF_TEST_PREFIX = "zaslon-popup: selftest ";
const TOOL_POLL_SECONDS = 0.01;
const CLOSED = "closed";
// The event mask of the loop: every event type (all are below bit 53). Never
// $.NSEventMaskAny: JXA hands it over as the string "9223372036854775807", and with it
// nextEventMatchingMask returns no event at all, so no click and no key ever arrives.
const EVENT_MASK_BITS = 53;
const EVENT_MASK_ALL = Math.pow(2, EVENT_MASK_BITS) - 1;
// The subtype of the application-defined event the dry run posts to its own queue (never
// an input event) to prove that the loop's mask dequeues events.
const SELF_TEST_SUBTYPE = 7;
// Decimals of an arming share that count as a change (the share is a 0 to 1 opacity).
const ARMING_DIGITS = 3;
// The bezier search is not exact: a share this close to 0 counts as 0 in the self test.
const ARMING_EPSILON = 0.001;
// The PNG of a dry run: 8 bits of 4 channels per pixel.
const BITS_PER_SAMPLE = 8;
const SAMPLES_PER_PIXEL = 4;

// Filled from the request in run(); read by the helpers below.
const debug = { skip: [], screenHeight: 0 };
let T = null;
let reduced = false;
// Dry runs never start the programs of an action; they only count the runs.
let dryRun = false;

function skipped(name) {
  return debug.skip.indexOf(name) >= 0;
}

// ---------------------------------------------------------------- colours and text

function channel(hex, index) {
  const start = 1 + 2 * index;
  return parseInt(hex.slice(start, start + 2), HEX_RADIX) / BYTE_MAX;
}

function alphaOf(hex) {
  return hex.length > HEX_RGB_LENGTH ? channel(hex, ALPHA_CHANNEL) : 1;
}

function colour(hex) {
  return $.NSColor.colorWithSRGBRedGreenBlueAlpha(channel(hex, 0), channel(hex, 1), channel(hex, 2), alphaOf(hex));
}

// A CGColor for layers. Built from numbers: reading NSColor.CGColor through the
// bridge crashes osascript in a script of this size.
function cg(hex) {
  return $.CGColorCreateSRGB(channel(hex, 0), channel(hex, 1), channel(hex, 2), alphaOf(hex));
}

// The same colour, darkened by a share (pressed state).
function darker(hex, share) {
  const keep = 1 - share;
  return $.CGColorCreateSRGB(channel(hex, 0) * keep, channel(hex, 1) * keep, channel(hex, 2) * keep, alphaOf(hex));
}

function font(styleName) {
  const st = T.typography[styleName];
  const weight = st.weight === "semibold" ? $.NSFontWeightSemibold : $.NSFontWeightRegular;
  return st.family === "mono"
    ? $.NSFont.monospacedSystemFontOfSizeWeight(st.size, weight)
    : $.NSFont.systemFontOfSizeWeight(st.size, weight);
}

function layerBox(frame, fillHex, radius) {
  const view = $.NSView.alloc.initWithFrame(frame);
  view.wantsLayer = true;
  if (fillHex && !skipped("layers")) {
    view.layer.backgroundColor = cg(fillHex);
  }
  view.layer.cornerRadius = radius || 0;
  return view;
}

// An attributed string from runs of one type style: each run has its own colour.
// NSAttributedString initialisers are not callable through the bridge: fill an empty one.
function styledRuns(runs, styleName) {
  const storage = $.NSMutableAttributedString.alloc.init;
  let text = "";
  runs.forEach(function (run) {
    text += run.text;
  });
  storage.mutableString.appendString($(text));
  const whole = $.NSMakeRange(0, text.length);
  const para = $.NSMutableParagraphStyle.alloc.init;
  para.minimumLineHeight = T.typography[styleName].line;
  para.maximumLineHeight = T.typography[styleName].line;
  storage.addAttributeValueRange($.NSParagraphStyleAttributeName, para, whole);
  storage.addAttributeValueRange($.NSFontAttributeName, font(styleName), whole);
  let at = 0;
  runs.forEach(function (run) {
    storage.addAttributeValueRange($.NSForegroundColorAttributeName, colour(run.colour), $.NSMakeRange(at, run.text.length));
    at += run.text.length;
  });
  return storage;
}

function styled(str, styleName, colourHex) {
  return styledRuns([{ text: str, colour: colourHex }], styleName);
}

function wrappedHeight(field, width) {
  return Number(field.cell.cellSizeForBounds($.NSMakeRect(0, 0, width, UNBOUNDED)).height);
}

// A one-line label that truncates in the middle when the room is too small.
function oneLine(str, styleName, colourHex, width, opts) {
  const o = opts || {};
  const field = $.NSTextField.labelWithString($(""));
  field.attributedStringValue = styled(str, styleName, colourHex);
  field.lineBreakMode = $.NSLineBreakByTruncatingMiddle;
  field.selectable = o.selectable === true;
  const natural = Number(field.cell.cellSize.width);
  const use = o.fit ? Math.min(natural, width) : width;
  const height = T.typography[styleName].line;
  field.frame = $.NSMakeRect(0, 0, use, height);
  return { view: field, height: height, width: use };
}

// A wrapping label of at most maxLines lines built from runs. A longer text loses its
// middle, so the start and the end (a file name) both stay; with opts.cut "end" it loses
// its end instead (running prose).
function wrappedRuns(runs, styleName, width, maxLines, ellipsis, opts) {
  const o = opts || {};
  const line = T.typography[styleName].line;
  const make = function (list) {
    const field = $.NSTextField.wrappingLabelWithString($(""));
    field.attributedStringValue = styledRuns(list, styleName);
    field.selectable = o.selectable === true;
    return field;
  };
  let field = make(runs);
  if (wrappedHeight(field, width) > maxLines * line) {
    const whole = runs.map(function (run) {
      return run.text;
    }).join("");
    const colourAt = function (index) {
      let at = 0;
      for (let i = 0; i < runs.length; i += 1) {
        at += runs[i].text.length;
        if (index < at) {
          return runs[i].colour;
        }
      }
      return runs[runs.length - 1].colour;
    };
    const cut = function (keep) {
      if (o.cut === "end") {
        return [
          { text: whole.slice(0, keep), colour: colourAt(0) },
          { text: ellipsis, colour: colourAt(keep) },
        ];
      }
      const head = Math.ceil(keep / 2);
      const tailStart = whole.length - (keep - head);
      return [
        { text: whole.slice(0, head), colour: colourAt(0) },
        { text: ellipsis, colour: colourAt(head) },
        { text: whole.slice(tailStart), colour: colourAt(whole.length - 1) },
      ];
    };
    let low = 0;
    let high = whole.length;
    while (low < high) {
      const keep = Math.ceil((low + high) / 2);
      if (wrappedHeight(make(cut(keep)), width) <= maxLines * line) {
        low = keep;
      } else {
        high = keep - 1;
      }
    }
    field = make(cut(low));
  }
  const height = Math.min(wrappedHeight(field, width), maxLines * line);
  field.frame = $.NSMakeRect(0, 0, width, height);
  return { view: field, height: height };
}

function wrapped(str, styleName, colourHex, width, maxLines, ellipsis, opts) {
  return wrappedRuns([{ text: str, colour: colourHex }], styleName, width, maxLines, ellipsis, opts);
}

// ---------------------------------------------------------------- animation helpers

// A cubic bezier like CSS: the progress for a time fraction t in 0..1.
function bezier(curve, t) {
  const x1 = curve[0];
  const y1 = curve[1];
  const x2 = curve[2];
  const y2 = curve[THIRD];
  const at = function (a, b, u) {
    const v = 1 - u;
    return BEZIER_COEFFICIENT * v * v * u * a + BEZIER_COEFFICIENT * v * u * u * b + u * u * u;
  };
  let low = 0;
  let high = 1;
  for (let i = 0; i < BEZIER_STEPS; i += 1) {
    const mid = (low + high) / 2;
    if (at(x1, x2, mid) < t) {
      low = mid;
    } else {
      high = mid;
    }
  }
  return at(y1, y2, (low + high) / 2);
}

function span(ms) {
  return reduced || skipped("animations") ? 0 : ms;
}

function newTween(value) {
  return { from: value, to: value, start: 0, ms: 0, curve: T.animation.press_curve };
}

function tweenValue(tw, now) {
  if (tw.ms <= 0 || now - tw.start >= tw.ms) {
    return tw.to;
  }
  return tw.from + (tw.to - tw.from) * bezier(tw.curve, (now - tw.start) / tw.ms);
}

function tweenActive(tw, now) {
  return tw.ms > 0 && now - tw.start < tw.ms;
}

// Start moving to a new target; nothing happens when it is the current target already.
function retarget(tw, to, now, ms, curve) {
  if (tw.to === to) {
    return;
  }
  tw.from = tweenValue(tw, now);
  tw.to = to;
  tw.start = now;
  tw.ms = span(ms);
  tw.curve = curve;
}

// ---------------------------------------------------------------- views

// The mark: a list of shapes (rect or polygon, in mark units) from the tokens, each a
// CAShapeLayer: filled, or an outline when it has a stroke width, at its own opacity, optionally
// cut by a named clip (even-odd). The layers of the role "plate" are kept in parts.plates so
// the reminder can let them breathe.
function addSubpath(path, corners, mark, scale) {
  const box = mark.viewbox - 2 * mark.inset;
  corners.forEach(function (point, index) {
    const x = (point[0] - mark.inset) * scale;
    const y = (box - (point[1] - mark.inset)) * scale;
    if (index === 0) {
      $.CGPathMoveToPoint(path, $(), x, y);
    } else {
      $.CGPathAddLineToPoint(path, $(), x, y);
    }
  });
  $.CGPathCloseSubpath(path);
}

function shapePath(shape, mark, scale) {
  const corners =
    shape.kind === "rect"
      ? [[shape.x, shape.y], [shape.x + shape.w, shape.y], [shape.x + shape.w, shape.y + shape.h], [shape.x, shape.y + shape.h]]
      : shape.points;
  const path = $.CGPathCreateMutable();
  addSubpath(path, corners, mark, scale);
  return path;
}

// A clip layer: the whole box, minus the named polygons (even-odd), so a polygon is a hole.
function clipLayer(name, mark, size, scale) {
  const whole = [[0, 0], [mark.viewbox, 0], [mark.viewbox, mark.viewbox], [0, mark.viewbox]];
  const path = $.CGPathCreateMutable();
  addSubpath(path, whole, mark, scale);
  mark.clips[name].forEach(function (polygon) {
    addSubpath(path, polygon, mark, scale);
  });
  const layer = $.CAShapeLayer.layer;
  layer.frame = $.NSMakeRect(0, 0, size, size);
  layer.path = path;
  layer.fillRule = "even-odd";
  return layer;
}

// The mark is drawn into a square of "size" points: the artwork box of the viewbox (the
// viewbox minus the inset on every side), so the edge of the artwork is the edge of the box.
function drawMark(c, size, hex) {
  const mark = T.mark;
  const scale = size / (mark.viewbox - 2 * mark.inset);
  const holder = $.NSView.alloc.initWithFrame($.NSMakeRect(0, 0, size, size));
  holder.wantsLayer = true;
  const parts = { view: holder, plates: [] };
  mark.shapes.forEach(function (shape) {
    const layer = $.CAShapeLayer.layer;
    layer.frame = $.NSMakeRect(0, 0, size, size);
    layer.path = shapePath(shape, mark, scale);
    if (!skipped("layers")) {
      if (shape.stroke > 0) {
        layer.fillColor = $();
        layer.strokeColor = cg(hex);
        layer.lineWidth = shape.stroke * scale;
        layer.lineJoin = "miter";
      } else {
        layer.fillColor = cg(hex);
      }
    }
    layer.opacity = shape.opacity;
    if (shape.clip) {
      layer.mask = clipLayer(shape.clip, mark, size, scale);
    }
    holder.layer.addSublayer(layer);
    if (shape.role === "plate") {
      parts.plates.push({ layer: layer, base: shape.opacity });
    }
  });
  return parts;
}

// The wordmark: the letters of the lockup as polygons, filled even-odd (holes in a and o).
// capPt is the height of the capitals in points.
function drawWordmark(c, capPt, hex) {
  const word = T.wordmark;
  const scale = capPt / word.cap;
  let right = 0;
  word.glyphs.forEach(function (glyph) {
    glyph.forEach(function (polygon) {
      polygon.forEach(function (point) {
        right = Math.max(right, point[0]);
      });
    });
  });
  const width = right * scale;
  const holder = $.NSView.alloc.initWithFrame($.NSMakeRect(0, 0, width, capPt));
  holder.wantsLayer = true;
  word.glyphs.forEach(function (glyph) {
    const path = $.CGPathCreateMutable();
    glyph.forEach(function (polygon) {
      polygon.forEach(function (point, index) {
        const x = point[0] * scale;
        const y = (word.cap - point[1]) * scale;
        if (index === 0) {
          $.CGPathMoveToPoint(path, $(), x, y);
        } else {
          $.CGPathAddLineToPoint(path, $(), x, y);
        }
      });
      $.CGPathCloseSubpath(path);
    });
    const layer = $.CAShapeLayer.layer;
    layer.frame = $.NSMakeRect(0, 0, width, capPt);
    layer.path = path;
    layer.fillRule = "even-odd";
    if (!skipped("layers")) {
      layer.fillColor = cg(hex);
    }
    holder.layer.addSublayer(layer);
  });
  return { view: holder, width: width, height: capPt, scale: scale };
}

// The height of the mark's front Z in mark units (the shapes of the role "front").
function frontHeight() {
  let low = T.mark.viewbox;
  let high = 0;
  T.mark.shapes.forEach(function (shape) {
    if (shape.role === "front") {
      shape.points.forEach(function (point) {
        low = Math.min(low, point[1]);
        high = Math.max(high, point[1]);
      });
    }
  });
  return high - low;
}

// Which brand layout is in use (tokens: layout.brand_variant, numbers in brand.<variant>).
function brandSpec() {
  return T.brand[T.layout.brand_variant];
}

// The word "Zaslon" in the one brand style, its capital height centred on the line y = centre
// (view coordinates, y up). The label's own line box is taller than the capitals and the
// capitals sit above its middle, so the offset comes from the font's metrics.
function brandWord(req, hex, x, centre, width) {
  const word = oneLine(req.brand, "brand", hex, width, { fit: true });
  const f = font("brand");
  const line = T.typography.brand.line;
  const natural = Number(f.ascender) - Number(f.descender);
  const baseline = (line - natural) / 2 - Number(f.descender);
  const capCentre = baseline + Number(f.capHeight) / 2;
  word.view.frame = $.NSMakeRect(x, centre - capCentre, word.width, word.height);
  return word;
}

// The mark and the word side by side, centred on the line y = centre, from x. The word is
// text, or (brand.<variant>.word "drawn") the letters of the logo with their capital height
// equal to the mark's front Z and the logo's gap after the mark; either way it is centred on
// the middle of the mark's box, as in the lockup. The mark's corner lies on a whole point.
function brandLockup(c, req, hex, x, centre, size) {
  const mark = drawMark(c, size, hex);
  mark.view.frame = $.NSMakeRect(x, Math.round(centre - size / 2), size, size);
  if (brandSpec().word !== "drawn") {
    const word = brandWord(req, hex, x + size + T.space.s2, centre, T.size.window_width);
    return { mark: mark, word: word, width: size + T.space.s2 + word.width };
  }
  const capPt = (size * frontHeight()) / (T.mark.viewbox - 2 * T.mark.inset);
  const word = drawWordmark(c, capPt, hex);
  const gap = T.wordmark.gap * word.scale;
  word.view.frame = $.NSMakeRect(x + size + gap, centre - capPt / 2, word.width, capPt);
  return { mark: mark, word: word, width: size + gap + word.width };
}

// The plates of the mark breathe: their opacity drops by a share of itself and comes back.
function breatheAt(mark, share) {
  mark.plates.forEach(function (plate) {
    plate.layer.opacity = plate.base * (1 - share);
  });
}

// The "Needs you" chip: Acid fill, Ink text. It is rebuilt when its text changes.
function makeChip(text, c) {
  const pad = T.space.s2;
  const label = oneLine(text, "chip", c.chip_text, T.size.window_width, { fit: true });
  const chipWidth = label.width + 2 * pad;
  const box = layerBox($.NSMakeRect(0, 0, chipWidth, T.size.chip_height), c.chip_fill, T.radius.small);
  label.view.frame = $.NSMakeRect(pad, (T.size.chip_height - label.height) / 2, label.width, label.height);
  box.addSubview(label.view);
  return { view: box, width: chipWidth };
}

// A key cap: a small outlined box with the key name in the key cap style.
function makeCap(text, textHex, lineHex) {
  const label = oneLine(text, "keycap", textHex, T.size.window_width, { fit: true });
  const capHeight = label.height;
  const capWidth = label.width + 2 * T.space.s1;
  const box = layerBox($.NSMakeRect(0, 0, capWidth, capHeight), "", T.radius.small);
  if (!skipped("layers")) {
    box.layer.borderWidth = T.size.border_width;
    box.layer.borderColor = cg(lineHex);
  }
  label.view.frame = $.NSMakeRect(T.space.s1, 0, label.width, label.height);
  box.addSubview(label.view);
  return { view: box, width: capWidth, height: capHeight };
}

// One answer: a container with a chrome layer (fill or outline), the label, an optional
// second line and key caps. The loop hit-tests clicks on the container (hitEntry). Kinds of
// look: "outline" (Deny), "primary" (Allow once, the only filled one), "row" (a plain row,
// quiet or not). The chrome is what shrinks when the button is pressed.
function makeAnswer(spec, look, width, height, c) {
  const primary = look === "primary";
  // Only Allow once plays the arming trace; the reminder's primary button is never muted.
  const arming = primary && spec.kind === "allow_once";
  const row = look === "row" || look === "quiet";
  const pad = row ? T.space.s1 : T.space.s3;
  const box = $.NSView.alloc.initWithFrame($.NSMakeRect(0, 0, width, height));
  const chrome = layerBox($.NSMakeRect(0, 0, width, height), primary ? c.primary_fill : "", T.radius.control);
  if (look === "outline" && !skipped("layers")) {
    chrome.layer.borderWidth = T.size.border_width;
    chrome.layer.borderColor = cg(c.button_border);
  }
  box.addSubview(chrome);
  const caps = [];
  let capsWidth = 0;
  spec.keys.forEach(function (key) {
    const cap = makeCap(key, primary ? c.primary_text_dim : c.text_tertiary, primary ? c.primary_text_dim : c.border);
    caps.push(cap);
    capsWidth += cap.width + (caps.length > 1 ? T.space.s1 : 0);
  });
  let capX = width - pad - capsWidth;
  caps.forEach(function (cap) {
    cap.view.frame = $.NSMakeRect(capX, (height - cap.height) / 2, cap.width, cap.height);
    box.addSubview(cap.view);
    capX += cap.width + T.space.s1;
  });
  const room = width - 2 * pad - (capsWidth > 0 ? capsWidth + T.space.s2 : 0);
  const styleName = primary ? "label_primary" : look === "quiet" ? "row_quiet" : "label";
  const textHex = primary ? c.primary_text : look === "quiet" ? c.text_tertiary : row ? c.text_secondary : c.text;
  const first = oneLine(spec.label, styleName, textHex, room);
  const second = spec.sublabel ? oneLine(spec.sublabel, "sublabel", c.text_tertiary, room) : null;
  const used = first.height + (second ? second.height : 0);
  const top = (height - used) / 2;
  if (second) {
    first.view.frame = $.NSMakeRect(pad, top + second.height, room, first.height);
    second.view.frame = $.NSMakeRect(pad, top, room, second.height);
    box.addSubview(second.view);
  } else {
    first.view.frame = $.NSMakeRect(pad, top, room, first.height);
  }
  box.addSubview(first.view);
  box.toolTip = $(spec.hint || "");
  const made = { view: box, chrome: chrome, height: height, primary: primary, row: row, caps: caps, arming: null };
  if (arming) {
    made.arming = armingLook(box, chrome, first, spec, room, top, c);
  } else {
    box.alphaValue = T.motion.arm_opacity;
  }
  return made;
}

// The muted look of Allow once while the gate is closed: no fill, a muted label drawn over the
// real one (a text colour cannot be tweened, so the two cross-fade), an outline track and the
// Orchid trace on top of it. The button itself stays at full opacity: only these parts move.
function armingLook(box, chrome, label, spec, room, top, c) {
  const muted = oneLine(spec.label, "label_primary", c.text_tertiary, room);
  muted.view.frame = $.NSMakeRect(T.space.s3, top, room, muted.height);
  box.addSubview(muted.view);
  chrome.layer.opacity = 0;
  label.view.alphaValue = 0;
  const look = { label: label.view, muted: muted.view, track: null, trace: null, glow: null };
  if (skipped("layers")) {
    return look;
  }
  box.wantsLayer = true;
  const w = Number(box.frame.size.width);
  const h = Number(box.frame.size.height);
  const inset = T.motion.arm_trace_width / 2;
  const radius = T.radius.control - inset;
  // Clockwise from the top centre (the view is not flipped, so the top is y = h).
  const path = $.CGPathCreateMutable();
  $.CGPathMoveToPoint(path, $(), w / 2, h - inset);
  $.CGPathAddArcToPoint(path, $(), w - inset, h - inset, w - inset, h - inset - radius, radius);
  $.CGPathAddArcToPoint(path, $(), w - inset, inset, w - inset - radius, inset, radius);
  $.CGPathAddArcToPoint(path, $(), inset, inset, inset, inset + radius, radius);
  $.CGPathAddArcToPoint(path, $(), inset, h - inset, inset + radius, h - inset, radius);
  $.CGPathCloseSubpath(path);
  const outline = function (hex, strokeEnd) {
    const layer = $.CAShapeLayer.layer;
    layer.frame = $.NSMakeRect(0, 0, w, h);
    layer.path = path;
    layer.fillColor = $.CGColorCreateSRGB(0, 0, 0, 0);
    layer.strokeColor = cg(hex);
    layer.lineWidth = T.motion.arm_trace_width;
    layer.lineCap = "round";
    layer.strokeEnd = strokeEnd;
    box.layer.addSublayer(layer);
    return layer;
  };
  look.track = outline(c.button_border, 1);
  look.trace = outline(c.primary_fill, 0);
  const glow = $.CALayer.layer;
  glow.frame = $.NSMakeRect(0, 0, w, h);
  glow.cornerRadius = T.radius.control;
  glow.borderWidth = T.size.border_width;
  glow.borderColor = $.CGColorCreateSRGB(1, 1, 1, T.motion.arm_highlight_alpha);
  glow.opacity = 0;
  box.layer.addSublayer(glow);
  look.glow = glow;
  return look;
}

// Marks every non-ASCII character (look-alike letters) of a text with the highlight colour.
function markOdd(storage, str, c, offset) {
  const marker = colour(c.highlight);
  const base = offset || 0;
  let runStart = -1;
  for (let i = 0; i <= str.length; i += 1) {
    const odd = i < str.length && str.charCodeAt(i) > ASCII_MAX;
    if (odd && runStart < 0) {
      runStart = i;
    } else if (!odd && runStart >= 0) {
      storage.addAttributeValueRange($.NSBackgroundColorAttributeName, marker, $.NSMakeRange(base + runStart, i - runStart));
      runStart = -1;
    }
  }
}

// The command box. A long command that came with a review is drawn as the review box.
function codeBox(req, c, width, maxLines) {
  if (req.review) {
    return reviewBox(req, c, width, maxLines);
  }
  const st = T.typography.code;
  const pad = T.space.s3;
  const innerWidth = width - 2 * pad;
  const view = $.NSTextView.alloc.initWithFrame($.NSMakeRect(0, 0, innerWidth, st.line));
  view.editable = false;
  view.selectable = true;
  view.drawsBackground = false;
  view.string = $(req.body);
  const storage = view.textStorage;
  const whole = $.NSMakeRange(0, req.body.length);
  const para = $.NSMutableParagraphStyle.alloc.init;
  para.minimumLineHeight = st.line;
  para.maximumLineHeight = st.line;
  storage.addAttributeValueRange($.NSParagraphStyleAttributeName, para, whole);
  storage.addAttributeValueRange($.NSFontAttributeName, font("code"), whole);
  storage.addAttributeValueRange($.NSForegroundColorAttributeName, colour(c.text), whole);
  // Program and subcommand in semibold, for scanning.
  const lead = req.body.length - req.body.replace(/^\s+/, "").length;
  if (req.body_strong && req.body.startsWith(req.body_strong, lead)) {
    storage.addAttributeValueRange($.NSFontAttributeName, font("code_strong"), $.NSMakeRange(lead, req.body_strong.length));
  }
  markOdd(storage, req.body, c);
  view.textContainerInset = $.NSMakeSize(0, 0);
  view.textContainer.lineFragmentPadding = 0;
  view.horizontallyResizable = false;
  view.verticallyResizable = true;
  view.textContainer.widthTracksTextView = true;
  view.layoutManager.ensureLayoutForTextContainer(view.textContainer);
  const used = Number(view.layoutManager.usedRectForTextContainer(view.textContainer).size.height);
  const inner = Math.max(st.line, Math.min(used, st.line * maxLines));
  const height = inner + 2 * pad;
  view.frame = $.NSMakeRect(0, 0, innerWidth, used);
  const box = layerBox($.NSMakeRect(0, 0, width, height), c.command_bg, T.radius.control);
  const scroll = $.NSScrollView.alloc.initWithFrame($.NSMakeRect(pad, pad, innerWidth, inner));
  scroll.drawsBackground = false;
  scroll.hasVerticalScroller = true;
  scroll.autohidesScrollers = true;
  scroll.borderType = $.NSNoBorder;
  scroll.documentView = view;
  box.addSubview(scroll);
  return { view: box, height: height, scroll: scroll, used: used, inner: inner, line: st.line };
}

// ---------------------------------------------------------------- review box
// A long command is shown as a summary above its lines, and the lines are folded to the ones
// that matter. The summary and the choice of lines come from the hook (req.review); this code
// only draws them. The open box always holds every line of the command, exactly as written.

// Rich text of pieces [{ text, style, colour, plain }] in a text view of the given width. Adjacent
// runs of one style and colour are one piece, so the bridge is called as seldom as possible.
function richView(pieces, lineStyle, width, c) {
  const st = T.typography[lineStyle];
  const view = $.NSTextView.alloc.initWithFrame($.NSMakeRect(0, 0, width, st.line));
  view.editable = false;
  view.selectable = true;
  view.drawsBackground = false;
  let str = "";
  pieces.forEach(function (piece) {
    str += piece.text;
  });
  view.string = $(str);
  const storage = view.textStorage;
  const para = $.NSMutableParagraphStyle.alloc.init;
  para.minimumLineHeight = st.line;
  para.maximumLineHeight = st.line;
  storage.addAttributeValueRange($.NSParagraphStyleAttributeName, para, $.NSMakeRange(0, str.length));
  let at = 0;
  pieces.forEach(function (piece) {
    const range = $.NSMakeRange(at, piece.text.length);
    storage.addAttributeValueRange($.NSFontAttributeName, font(piece.style), range);
    storage.addAttributeValueRange($.NSForegroundColorAttributeName, colour(piece.colour), range);
    at += piece.text.length;
  });
  // Look-alike letters are marked in the text of the command. A piece the window adds itself
  // (the dot between two steps of the summary) is not.
  at = 0;
  pieces.forEach(function (piece) {
    if (!piece.ours) {
      markOdd(storage, piece.text, c, at);
    }
    at += piece.text.length;
  });
  view.textContainerInset = $.NSMakeSize(0, 0);
  view.textContainer.lineFragmentPadding = 0;
  view.horizontallyResizable = false;
  view.verticallyResizable = true;
  view.textContainer.widthTracksTextView = true;
  view.layoutManager.ensureLayoutForTextContainer(view.textContainer);
  const used = Number(view.layoutManager.usedRectForTextContainer(view.textContainer).size.height);
  view.frame = $.NSMakeRect(0, 0, width, used);
  return { view: view, used: used, text: str };
}

// Joins neighbouring pieces that look the same.
function mergePieces(pieces) {
  const out = [];
  pieces.forEach(function (piece) {
    const last = out[out.length - 1];
    if (last && last.style === piece.style && last.colour === piece.colour && last.ours === piece.ours) {
      last.text += piece.text;
    } else {
      out.push({ text: piece.text, style: piece.style, colour: piece.colour, ours: piece.ours });
    }
  });
  return out;
}

// Quiet syntax colouring of one line, for shell and for scripts alike: strings in Paper 64%,
// flags, operators, comments and a here-document's end word in Slate, the rest in Paper.
// Returns [{ text, role }] with the role "text", "dim" or "quiet".
function tokenizeLine(line) {
  if (/^\s*[A-Z_]+\s*$/.test(line)) {
    return [{ text: line, role: "quiet" }];
  }
  const out = [];
  let i = 0;
  const take = function (until, role) {
    out.push({ text: line.slice(i, until), role: role });
    i = until;
  };
  while (i < line.length) {
    const ch = line[i];
    if (ch === "\"" || ch === "'") {
      let end = i + 1;
      while (end < line.length && line[end] !== ch) {
        end += ch === "\"" && line[end] === "\\" ? 2 : 1;
      }
      take(Math.min(end + 1, line.length), "dim");
    } else if (ch === "#" && (i === 0 || /\s/.test(line[i - 1]))) {
      take(line.length, "quiet");
    } else if ("&|;<>".indexOf(ch) >= 0) {
      let end = i;
      while (end < line.length && "&|;<>".indexOf(line[end]) >= 0) {
        end += 1;
      }
      take(end, "quiet");
    } else if (/\s/.test(ch)) {
      let end = i;
      while (end < line.length && /\s/.test(line[end])) {
        end += 1;
      }
      take(end, "text");
    } else {
      let end = i;
      while (end < line.length && !/[\s"'&|;<>]/.test(line[end])) {
        end += 1;
      }
      take(end, ch === "-" && (i === 0 || /\s/.test(line[i - 1])) ? "quiet" : "text");
    }
  }
  return out;
}

// The pieces of one line: the runs the hook set apart are semibold Paper, the rest is coloured
// quietly (or plain when the colouring is off).
function linePieces(line, highlight, c) {
  const pieces = [];
  line.runs.forEach(function (run) {
    if (run.strong) {
      pieces.push({ text: run.text, style: "code_strong", colour: c.text });
    } else if (highlight) {
      tokenizeLine(run.text).forEach(function (token) {
        const colourOf = token.role === "quiet" ? c.text_tertiary : token.role === "dim" ? c.text_secondary : c.text;
        pieces.push({ text: token.text, style: "code", colour: colourOf });
      });
    } else {
      pieces.push({ text: run.text, style: "code", colour: c.text });
    }
  });
  return pieces;
}

// What the box holds: every line when open, else the shown lines with a comment line in place
// of each run of left out lines.
function reviewPieces(rv, c, open) {
  const rows = [];
  let hidden = 0;
  const fold = function () {
    if (hidden > 0) {
      const text = hidden === 1 ? rv.fold_one : rv.fold_many.replace("{n}", String(hidden));
      rows.push([{ text: text, style: "code", colour: c.text_tertiary }]);
      hidden = 0;
    }
  };
  rv.lines.forEach(function (line) {
    if (!open && !line.shown) {
      hidden += 1;
      return;
    }
    fold();
    rows.push(linePieces(line, rv.highlight, c));
  });
  fold();
  const pieces = [];
  rows.forEach(function (row, i) {
    if (i > 0) {
      pieces.push({ text: "\n", style: "code", colour: c.text });
    }
    row.forEach(function (piece) {
      pieces.push(piece);
    });
  });
  return mergePieces(pieces);
}

function reviewHeaderPieces(rv, c) {
  return mergePieces(
    rv.header.map(function (run) {
      return { text: run.text, style: run.strong ? "review_head_strong" : "review_head", colour: run.strong ? c.text : c.text_secondary, ours: run.sep };
    }),
  );
}

function reviewBox(req, c, width, maxLines) {
  const rv = req.review;
  if (state.review.open === null) {
    state.review.open = Boolean(rv.expanded);
  }
  const foldable = rv.show_all !== "";
  const open = state.review.open || !foldable;
  const pad = T.space.s3;
  const edge = T.space.s2;
  const inner = width - 2 * pad;
  const line = T.typography.code.line;
  const head = richView(reviewHeaderPieces(rv, c), "review_head", inner, c);
  const body = richView(reviewPieces(rv, c, open), "code", inner, c);
  const shownHeight = Math.max(line, Math.min(body.used, line * maxLines));
  const headHeight = head.used + 2 * edge;
  const rule = T.size.border_width;
  const height = headHeight + rule + 2 * pad + shownHeight;
  const box = layerBox($.NSMakeRect(0, 0, width, height), c.command_bg, T.radius.control);
  // The header is a plain band: the box clips it to its rounded corners.
  box.layer.masksToBounds = true;
  box.addSubview(layerBox($.NSMakeRect(0, height - headHeight, width, headHeight), c.review_head_bg, 0));
  head.view.frame = $.NSMakeRect(pad, height - edge - head.used, inner, head.used);
  box.addSubview(head.view);
  box.addSubview(layerBox($.NSMakeRect(0, height - headHeight - rule, width, rule), c.border, 0));
  const scroll = $.NSScrollView.alloc.initWithFrame($.NSMakeRect(pad, pad, inner, shownHeight));
  scroll.drawsBackground = false;
  scroll.hasVerticalScroller = true;
  scroll.autohidesScrollers = true;
  scroll.borderType = $.NSNoBorder;
  scroll.documentView = body.view;
  box.addSubview(scroll);
  // The open box starts at the first line that matters, with one line before it.
  if (open && foldable && body.used > shownHeight) {
    const first = rv.lines.findIndex(function (l) {
      return l.shown;
    });
    const top = Math.min(body.used - shownHeight, Math.max(0, (first - 1) * line));
    scroll.contentView.scrollToPoint($.NSMakePoint(0, top));
    scroll.reflectScrolledClipView(scroll.contentView);
  }
  return {
    view: box,
    height: height,
    scroll: scroll,
    used: body.used,
    inner: shownHeight,
    line: line,
    review: { open: open, foldable: foldable, text: body.text, head: head.text },
  };
}

// The link under the box that switches between the folded and the open view, or null when no
// line is left out.
function reviewToggle(req, c, inner, box) {
  if (!box.review || !box.review.foldable) {
    return null;
  }
  const label = box.review.open ? req.review.show_less : req.review.show_all;
  const made = oneLine(label, "caption", c.text_secondary, inner, { fit: true });
  return { view: made.view, height: made.height, width: made.width, label: label, hot: false, kind: "review_toggle", index: -1 };
}

// The link follows the pointer: Paper while it is over the link, Paper 64% otherwise.
function updateToggle(ui) {
  const toggle = ui.laid.toggle;
  if (!toggle || skipped("hover")) {
    return;
  }
  const point = ui.win.mouseLocationOutsideOfEventStream;
  const hot = inFrame(entryFrame(toggle), Number(point.x), Number(point.y));
  if (hot !== toggle.hot) {
    toggle.hot = hot;
    toggle.view.attributedStringValue = styled(toggle.label, "caption", hot ? ui.colours.text : ui.colours.text_secondary);
  }
}

// Switches the box between its folded and its open view. It only changes what is shown of the
// command, so it works at any time, also while the answers are not armed yet.
function toggleReview(ui) {
  state.review.open = !state.review.open;
  relayout(ui);
  keepOnScreen(ui);
}

// A taller window grows downwards from its top edge; it is moved up when that would leave the screen.
function keepOnScreen(ui) {
  const screen = $.NSScreen.mainScreen;
  if (screen.isNil()) {
    return;
  }
  const low = Number(screen.visibleFrame.origin.y);
  const f = ui.win.frame;
  if (Number(f.origin.y) < low) {
    ui.win.setFrameOrigin($.NSMakePoint(Number(f.origin.x), low));
  }
}

// ---------------------------------------------------------------- layout (Gate)
// LAYOUT: layoutMain() and layoutReminder() place every view top to bottom. They are the
// only functions that decide where things go; makeWindow() and setContent() know nothing
// about what is inside. Another layout replaces these two and nothing else.

// The header band: chip, project name, folder and branch on the left, the mark as a
// badge in the top right corner.
function layoutBand(req, c, width) {
  const pad = T.space.s5;
  const inner = width - 2 * pad;
  const chipHeight = T.size.chip_height;
  const nameHeight = T.typography.project.line;
  const pathHeight = T.typography.path.line;
  const height = pad + chipHeight + T.space.s3 + nameHeight + T.space.s1 + pathHeight + pad;
  const band = layerBox($.NSMakeRect(0, 0, width, height), c.band, 0);
  const chip = makeChip(req.chip, c);
  chip.view.frame = $.NSMakeRect(pad, height - pad - chipHeight, chip.width, chipHeight);
  band.addSubview(chip.view);
  const nameY = height - pad - chipHeight - T.space.s3 - nameHeight;
  const project = oneLine(req.project, "project", c.band_text, inner, { selectable: true });
  project.view.frame = $.NSMakeRect(pad, nameY, inner, nameHeight);
  band.addSubview(project.view);
  let branchWidth = 0;
  if (req.branch) {
    const branch = oneLine(req.branch, "branch", c.text_tertiary, inner, { fit: true });
    branchWidth = branch.width + T.space.s3;
    branch.view.frame = $.NSMakeRect(pad + inner - branch.width, nameY - T.space.s1 - pathHeight, branch.width, pathHeight);
    band.addSubview(branch.view);
  }
  const pathField = $.NSTextField.labelWithString($(""));
  pathField.attributedStringValue = styledRuns(
    [
      { text: req.path_parent, colour: c.text_tertiary },
      { text: req.path_name, colour: c.band_text },
    ],
    "path",
  );
  pathField.lineBreakMode = $.NSLineBreakByTruncatingMiddle;
  pathField.selectable = true;
  pathField.toolTip = $(req.path_full);
  pathField.frame = $.NSMakeRect(pad, nameY - T.space.s1 - pathHeight, inner - branchWidth, pathHeight);
  band.addSubview(pathField);
  // The badge: its right edge on the right content edge, its top level with the chip.
  const brand = brandSpec();
  const size = brand.header_mark;
  const mark = drawMark(c, size, c.band_mark);
  const markY = height - pad - size;
  mark.view.frame = $.NSMakeRect(width - pad - size, markY, size, size);
  band.addSubview(mark.view);
  if (brand.header_word) {
    const word = brandWord(req, c.text_tertiary, 0, markY + size / 2, inner);
    word.view.frame = $.NSMakeRect(width - pad - size - T.space.s2 - word.width, Number(word.view.frame.origin.y), word.width, word.height);
    band.addSubview(word.view);
  }
  return { view: band, height: height, chip: chip, mark: mark };
}

// Variant b: the brand strip under the footer. It repeats the header band (same colour, same
// left padding) and holds the horizontal lockup, mark left and word right, at the footer alpha.
function layoutStrip(req, c, width) {
  const brand = brandSpec();
  const height = brand.strip_height;
  const strip = layerBox($.NSMakeRect(0, 0, width, height), c.strip, 0);
  const lockup = brandLockup(c, req, c.strip_brand, T.space.s5, height / 2, brand.footer_mark);
  strip.addSubview(lockup.mark.view);
  strip.addSubview(lockup.word.view);
  return { view: strip, height: height };
}

// Variant a: one brand line under the status line, on the content's left edge: the mark and
// the word in Slate, and the short id of the request (when there is one) at the other end.
function layoutBrandLine(req, c, inner, tag) {
  const brand = brandSpec();
  const height = Math.max(T.typography.brand.line, brand.footer_mark);
  const row = $.NSView.alloc.initWithFrame($.NSMakeRect(0, 0, inner, height));
  const lockup = brandLockup(c, req, c.brand_line, 0, height / 2, brand.footer_mark);
  row.addSubview(lockup.mark.view);
  row.addSubview(lockup.word.view);
  if (tag) {
    const text = oneLine(tag, "caption", c.text_tertiary, inner - lockup.width - T.space.s4, { fit: true });
    text.view.frame = $.NSMakeRect(inner - text.width, (height - text.height) / 2, text.width, text.height);
    row.addSubview(text.view);
  }
  return { view: row, height: height };
}

// Stacks views top to bottom into one holder of the given width. A part is
// { view, height, gap (space above it), x (default 0) }. Returns { view, height }.
function stack(width, parts) {
  let total = 0;
  parts.forEach(function (part) {
    total += part.gap + part.height;
  });
  const holder = $.NSView.alloc.initWithFrame($.NSMakeRect(0, 0, width, total));
  let cursor = 0;
  parts.forEach(function (part) {
    cursor += part.gap;
    const x = part.x === undefined ? 0 : part.x;
    part.view.frame = $.NSMakeRect(x, total - cursor - part.height, part.view.frame.size.width, part.height);
    holder.addSubview(part.view);
    cursor += part.height;
  });
  return { view: holder, height: total };
}

// A hairline across the width.
function rule(width, c) {
  return { view: layerBox($.NSMakeRect(0, 0, width, T.size.border_width), c.border, 0), height: T.size.border_width };
}

// Two small outlined actions side by side from the left edge. specs: [{ label, hint, kind,
// act }]. Returns { view, height, entries } (the entries still need their place in the window).
function actionRow(specs, c, width) {
  const height = T.size.learn_action_height;
  const row = $.NSView.alloc.initWithFrame($.NSMakeRect(0, 0, width, height));
  const entries = [];
  let x = 0;
  specs.forEach(function (spec) {
    const natural = oneLine(spec.label, "label", c.text, UNBOUNDED, { fit: true }).width;
    const wide = natural + 2 * T.space.s3;
    const made = makeAnswer({ label: spec.label, sublabel: "", keys: [], hint: spec.hint }, "outline", wide, height, c);
    made.view.frame = $.NSMakeRect(x, 0, wide, height);
    row.addSubview(made.view);
    entries.push({ view: made.view, hint: spec.hint, kind: spec.kind, index: -1, made: made, act: spec.act });
    x += wide + T.space.s2;
  });
  return { view: row, height: height, entries: entries };
}

// The learning suggestion under the buttons: one calm block with a hairline above, the
// sentence (shape, how often, how long), the project, and two small actions. After a click
// it shows a short note instead. null when there is no suggestion or it is gone.
function learnBlock(req, c, inner) {
  const row = req.learn;
  if (!row || state.learn.phase === "off") {
    return null;
  }
  if (state.learn.phase === "note") {
    const note = wrapped(state.learn.note, "caption", c.text_secondary, inner, 2, req.ellipsis);
    const made = stack(inner, [
      Object.assign(rule(inner, c), { gap: 0 }),
      Object.assign(note, { gap: T.space.s3 }),
    ]);
    made.entries = [];
    return made;
  }
  const text = wrapped(row.text, "caption", c.text_secondary, inner, T.size.learn_max_lines, req.ellipsis, { selectable: true });
  text.view.toolTip = $(row.hint_remember);
  const where = oneLine(row.where, "caption", c.text_tertiary, inner);
  where.view.toolTip = $(row.where_full);
  const actions = actionRow(
    [
      { label: row.remember, hint: row.hint_remember, kind: "learn_remember", act: { type: "apply", id: row.id } },
      { label: row.dismiss, hint: row.hint_dismiss, kind: "learn_dismiss", act: { type: "dismiss", id: row.id } },
    ],
    c,
    inner,
  );
  const made = stack(inner, [
    Object.assign(rule(inner, c), { gap: 0 }),
    Object.assign(text, { gap: T.space.s3 }),
    Object.assign(where, { gap: T.space.s1 }),
    Object.assign(actions, { gap: T.space.s2 }),
  ]);
  made.entries = actions.entries;
  return made;
}

// The time left as m:ss. A whole second counts as elapsed once it started, so a window that
// has just opened shows one second less than the wait ("4:59" for 300).
function clockText(left) {
  const whole = Math.max(0, Math.ceil(left) - 1);
  return Math.floor(whole / SECONDS_PER_MINUTE) + ":" + String(whole % SECONDS_PER_MINUTE).padStart(2, "0");
}

// The footer sentence for a time left (seconds). countdown "always" counts from the start,
// "last" only in the last motion.countdown_visible_s seconds, "off" never; otherwise the fixed
// sentence that names the whole wait. The debug skip "countdown" keeps it fixed.
function footerText(req, left) {
  const counting = req.countdown === "always" || (req.countdown === "last" && left <= T.motion.countdown_visible_s);
  if (!counting || skipped("countdown")) {
    return req.footer_fixed;
  }
  return req.footer_timeout.replace("{time}", clockText(left));
}

function layoutMain(req, c, maxLines, squeeze) {
  const width = T.size.window_width;
  const pad = T.space.s5;
  const inner = width - 2 * pad;
  const items = [];
  let cursor = 0;
  const add = function (made, gapBefore, x) {
    cursor += gapBefore;
    items.push({ view: made.view, top: cursor, height: made.height, x: x === undefined ? pad : x });
    cursor += made.height;
  };
  const band = layoutBand(req, c, width);
  items.push({ view: band.view, top: 0, height: band.height, x: 0 });
  cursor = band.height;

  add(wrapped(req.sentence, "action", c.text, inner, 2, req.ellipsis, { selectable: true }), pad);
  req.checks.forEach(function (text, i) {
    add(wrapped(text, "check", c.text, inner, 2, req.ellipsis), i === 0 ? T.space.s3 : T.space.s1);
  });
  const box = codeBox(req, c, inner, maxLines);
  add(box, req.checks.length > 0 ? T.space.s2 : T.space.s3);
  let cue = null;
  const hidden = box.used - box.inner;
  if (hidden > SCROLL_SLACK) {
    const more = Math.ceil(hidden / box.line);
    const text = more === 1 && req.more_line ? req.more_line : req.more_lines.replace("{n}", String(more));
    cue = oneLine(text, "caption", c.text_tertiary, inner, { fit: true });
  }
  // Under a review box: "Show all (N lines)" on the right, or on the left when the scroll cue
  // takes the right (and in the open box, where "Show less" stands in the same place).
  const toggle = reviewToggle(req, c, inner, box);
  if (toggle !== null || cue !== null) {
    cursor += T.space.s1;
    const room = Math.max(toggle ? toggle.height : 0, cue ? cue.height : 0);
    if (cue !== null) {
      items.push({ view: cue.view, top: cursor, height: cue.height, x: pad + inner - cue.width });
    }
    if (toggle !== null) {
      const left = cue !== null || box.review.open;
      items.push({ view: toggle.view, top: cursor, height: toggle.height, x: left ? pad : pad + inner - toggle.width });
    }
    cursor += room;
  }
  // The agent's reason, its own field right under the box: a label, then the quoted
  // words (dimmed, at most size.reason_max_lines lines, the end cut with an ellipsis), or
  // "No reason given" in the quieter colour.
  add(oneLine(req.reason_label, "caption", c.text_tertiary, inner), T.space.s2);
  add(
    wrapped(
      req.reason,
      "caption",
      req.reason_given ? c.text_secondary : c.text_tertiary,
      inner,
      squeeze ? 1 : T.size.reason_max_lines,
      req.ellipsis,
      { selectable: true, cut: "end" },
    ),
    0,
  );
  if (req.windows_line) {
    add(wrapped(req.windows_line, "caption", c.text_tertiary, inner, squeeze ? 1 : 2, req.ellipsis), T.space.s2);
  }

  // Answers. The verdict row: Deny and Allow once (the only filled button). Under it two
  // plain rows: the kind of request for a time, and everything in the project. A row
  // that is not offered is simply not drawn; nothing is ever disabled.
  const byKind = {};
  req.buttons.forEach(function (spec, index) {
    byKind[spec.kind] = index;
  });
  const entries = [];
  const make = function (kind, look, cellWidth, height) {
    const index = byKind[kind];
    const made = makeAnswer(req.buttons[index], look, cellWidth, height, c);
    entries.push({ view: made.view, hint: req.buttons[index].hint, kind: kind, index: index, made: made });
    return made;
  };
  const gap = T.space.s2;
  const unit = (inner - gap) / (1 + T.size.verdict_ratio);
  const verdict = $.NSView.alloc.initWithFrame($.NSMakeRect(0, 0, inner, T.size.button_height));
  const deny = make("deny", "outline", unit, T.size.button_height);
  const once = make("allow_once", "primary", inner - gap - unit, T.size.button_height);
  deny.view.frame = $.NSMakeRect(0, 0, unit, T.size.button_height);
  once.view.frame = $.NSMakeRect(unit + gap, 0, inner - gap - unit, T.size.button_height);
  verdict.addSubview(deny.view);
  verdict.addSubview(once.view);
  // The window is never shorter than its minimum: the spare room goes above the buttons.
  const rowKinds = ["allow_window", "allow_project"].filter(function (k) {
    return byKind[k] !== undefined;
  });
  const learn = learnBlock(req, c, inner);
  const rowsHeight = rowKinds.length * T.size.row_height + (rowKinds.length > 0 ? T.space.s4 : 0);
  const footerLine = T.typography.caption.line;
  const brand = brandSpec();
  const lineHeight = Math.max(T.typography.brand.line, brand.footer_mark);
  const brandRoom = brand.footer === "line" ? T.space.s2 + lineHeight : 0;
  let fixed = cursor + pad + T.size.button_height + rowsHeight + T.space.s4 + footerLine + brandRoom + pad + brand.strip_height;
  if (req.refusal) {
    fixed += T.space.s2 + T.typography.caption.line;
  }
  if (learn) {
    fixed += T.space.s4 + learn.height;
  }
  const slack = Math.max(0, T.size.window_min_height - fixed);
  add({ view: verdict, height: T.size.button_height }, pad + slack);
  if (rowKinds.length > 0) {
    const rows = $.NSView.alloc.initWithFrame($.NSMakeRect(0, 0, inner, rowKinds.length * T.size.row_height));
    const total = rowKinds.length * T.size.row_height;
    rowKinds.forEach(function (kind, i) {
      const made = make(kind, kind === "allow_project" ? "quiet" : "row", inner, T.size.row_height);
      made.view.frame = $.NSMakeRect(0, total - (i + 1) * T.size.row_height, inner, T.size.row_height);
      rows.addSubview(made.view);
      const rule = layerBox($.NSMakeRect(0, total - i * T.size.row_height - T.size.border_width, inner, T.size.border_width), c.border, 0);
      rows.addSubview(rule);
    });
    add({ view: rows, height: total }, T.space.s4);
  }
  if (req.refusal) {
    add(wrapped(req.refusal, "caption", c.text_tertiary, inner, squeeze ? 1 : 2, req.ellipsis), T.space.s2);
  }
  // The suggestion row, last of the answers; its actions are registered after the others so
  // Deny and Allow once stay the first two entries.
  if (learn) {
    add(learn, T.space.s4);
    learn.entries.forEach(function (entry) {
      entries.push(entry);
    });
  }

  // Footer: the fixed timeout sentence (or, while the window is not key, how to get the
  // keys) at the start, the short id at the end.
  const timeoutText = footerText(req, req.wait_seconds);
  const footer = $.NSView.alloc.initWithFrame($.NSMakeRect(0, 0, inner, footerLine));
  let tagWidth = 0;
  if (req.tag && brand.footer !== "line") {
    const tag = oneLine(req.tag, "caption", c.text_tertiary, inner, { fit: true });
    tagWidth = tag.width + T.space.s2;
    tag.view.frame = $.NSMakeRect(inner - tag.width, 0, tag.width, footerLine);
    footer.addSubview(tag.view);
  }
  const footerLabel = oneLine(timeoutText, "caption", c.text_tertiary, inner - tagWidth);
  footer.addSubview(footerLabel.view);
  add({ view: footer, height: footerLine }, T.space.s4);
  if (brand.footer === "line") {
    add(layoutBrandLine(req, c, inner, req.tag), T.space.s2);
  }
  cursor += pad;
  if (brand.footer === "strip") {
    const strip = layoutStrip(req, c, width);
    items.push({ view: strip.view, top: cursor, height: strip.height, x: 0 });
    cursor += strip.height;
  }
  return {
    items: items,
    total: cursor,
    entries: entries,
    colours: c,
    cue: cue,
    toggle: toggle,
    box: box,
    band: band,
    mark: band.mark,
    footerText: footerLabel,
    footerWidth: inner - tagWidth,
    clickText: req.footer_click_first,
    inner: inner,
  };
}

// The reminder state: the question is open in the host app, no answer buttons, one Close.
function layoutReminder(req, c) {
  const width = T.size.window_width;
  const pad = T.space.s5;
  const inner = width - 2 * pad;
  const items = [];
  let cursor = 0;
  const add = function (made, gapBefore, x) {
    cursor += gapBefore;
    items.push({ view: made.view, top: cursor, height: made.height, x: x === undefined ? pad : x });
    cursor += made.height;
  };
  const band = layoutBand(req, c, width);
  items.push({ view: band.view, top: 0, height: band.height, x: 0 });
  cursor = band.height;
  add(wrapped(req.reminder_title, "action", c.text, inner, 2, req.ellipsis), pad);
  add(wrapped(req.reminder_text, "caption", c.text_secondary, inner, 2, req.ellipsis), T.space.s2);
  const spec = { label: req.close_label, kind: "close", hint: "", keys: req.close_keys, sublabel: "" };
  const entries = [];
  if (req.open_action) {
    // Close (outline) and the primary button that opens the session or the app, in the
    // proportions of the question's verdict row.
    const gap = T.space.s2;
    const unit = (inner - gap) / (1 + T.size.verdict_ratio);
    const row = $.NSView.alloc.initWithFrame($.NSMakeRect(0, 0, inner, T.size.button_height));
    const close = makeAnswer(spec, "outline", unit, T.size.button_height, c);
    const openSpec = { label: req.open_label, kind: "open", hint: req.open_hint, keys: req.open_keys, sublabel: "" };
    const open = makeAnswer(openSpec, "primary", inner - gap - unit, T.size.button_height, c);
    close.view.frame = $.NSMakeRect(0, 0, unit, T.size.button_height);
    open.view.frame = $.NSMakeRect(unit + gap, 0, inner - gap - unit, T.size.button_height);
    row.addSubview(close.view);
    row.addSubview(open.view);
    add({ view: row, height: T.size.button_height }, pad);
    entries.push({ view: close.view, hint: "", kind: "close", index: 0, made: close });
    entries.push({ view: open.view, hint: req.open_hint, kind: "open", index: -1, made: open });
  } else {
    const made = makeAnswer(spec, "outline", inner, T.size.button_height, c);
    add(made, pad);
    entries.push({ view: made.view, hint: "", kind: "close", index: 0, made: made });
  }
  const brand = brandSpec();
  if (brand.footer === "line") {
    add(layoutBrandLine(req, c, inner, ""), pad);
  }
  cursor += pad;
  if (brand.footer === "strip") {
    const strip = layoutStrip(req, c, width);
    items.push({ view: strip.view, top: cursor, height: strip.height, x: 0 });
    cursor += strip.height;
  }
  return {
    items: items,
    total: cursor,
    entries: entries,
    colours: c,
    mark: band.mark,
  };
}

// ---------------------------------------------------------------- window

// The window itself: system chrome with the title bar hidden, flat dark surface, level
// and Spaces. It knows nothing about what is inside.
function makeWindow(c) {
  const width = T.size.window_width;
  const win = $.ZaslonPanel.alloc.initWithContentRectStyleMaskBackingDefer(
    $.NSMakeRect(0, 0, width, T.size.window_min_height),
    $.NSWindowStyleMaskTitled | $.NSWindowStyleMaskFullSizeContentView |
      (skipped("nonactivating") ? 0 : $.NSWindowStyleMaskNonactivatingPanel),
    $.NSBackingStoreBuffered,
    false,
  );
  win.titlebarAppearsTransparent = true;
  win.titleVisibility = $.NSWindowTitleHidden;
  [$.NSWindowCloseButton, $.NSWindowMiniaturizeButton, $.NSWindowZoomButton].forEach(function (kind) {
    win.standardWindowButton(kind).hidden = true;
  });
  win.movableByWindowBackground = true;
  win.hidesOnDeactivate = false;
  // Dark only: the system parts (scroller, shadow edge) match the Void surface.
  win.appearance = $.NSAppearance.appearanceNamed($.NSAppearanceNameDarkAqua);
  if (!skipped("level")) {
    win.level = LEVEL_FLOATING;
  }
  if (!skipped("spaces")) {
    win.collectionBehavior =
      $.NSWindowCollectionBehaviorCanJoinAllSpaces | $.NSWindowCollectionBehaviorFullScreenAuxiliary;
  }
  win.backgroundColor = colour(c.surface);
  win.releasedWhenClosed = false;
  return win;
}

// Puts a laid out content into the window and sizes the window to it, keeping the top edge.
function setContent(win, laid, c) {
  const width = T.size.window_width;
  const total = laid.total;
  const content = layerBox($.NSMakeRect(0, 0, width, total), c.surface, 0);
  if (!skipped("layers")) {
    content.layer.borderWidth = T.size.border_width;
    content.layer.borderColor = cg(c.border);
  }
  laid.items.forEach(function (item) {
    item.view.frame = $.NSMakeRect(item.x, total - item.top - item.height, item.view.frame.size.width, item.height);
    content.addSubview(item.view);
  });
  const before = win.frame;
  win.contentView = content;
  win.setContentSize($.NSMakeSize(width, total));
  const after = win.frame;
  win.setFrameOrigin($.NSMakePoint(Number(before.origin.x), Number(before.origin.y) + Number(before.size.height) - Number(after.size.height)));
}

// The question's layout, with a shorter command box when it would be too tall for the limit
// or the screen.
function fitLayout(req) {
  const c = T.colors;
  const screen = screenRoom();
  const limit = Math.min(T.size.window_max_height, screen);
  // Lays the question out with at most T.size.code_max_lines lines in the box (more when the
  // box needs them), then takes lines away until the window fits the cap, but never below floor.
  const attempt = function (squeeze, floor, cap) {
    let lines = Math.max(T.size.code_max_lines, floor);
    let laid = layoutMain(req, c, lines, squeeze);
    while (laid.total > cap && lines > floor) {
      lines = Math.max(floor, lines - Math.ceil((laid.total - cap) / T.typography.code.line));
      laid = layoutMain(req, c, lines, squeeze);
    }
    return laid;
  };
  const first = attempt(false, 1, limit);
  if (!first.box.review || (first.total <= limit && first.box.used <= first.box.inner + SCROLL_SLACK)) {
    return first;
  }
  // A review box shows what it holds without scrolling when that can be had. A folded box holds
  // the lines that matter, and every dangerous one must be seen, so it comes first: the window
  // may grow past its usual limit up to the screen, and only then do the notes under the box
  // get shorter. An open box holds the whole command, so it only gets what the limit allows.
  const need = Math.ceil(first.box.used / first.box.line);
  const steps = [[false, limit]];
  if (first.box.review.foldable && !first.box.review.open) {
    steps.push([false, screen], [true, screen]);
  }
  for (let i = 0; i < steps.length; i += 1) {
    const laid = attempt(steps[i][0], need, steps[i][1]);
    if (laid.total <= steps[i][1]) {
      return laid;
    }
  }
  return first;
}

// Builds the question window.
function buildFitting(req) {
  const laid = fitLayout(req);
  const win = makeWindow(T.colors);
  setContent(win, laid, T.colors);
  return { win: win, laid: laid, colours: T.colors, width: T.size.window_width, total: laid.total, req: req };
}

// Lays the question out again (the suggestion row changed) and keeps the top edge.
function relayout(ui) {
  const laid = fitLayout(ui.req);
  setContent(ui.win, laid, ui.colours);
  ui.laid = laid;
  ui.total = laid.total;
  ui.hovered = null;
  state.press = null;
}

// The review window ("zaslon-popup learn"): one block per suggestion and per active approval,
// each with its own small actions, then Close and the brand footer. Rows that do not fit
// the window are left out and counted ("N more").
function reviewRow(req, c, inner, row, entries) {
  const lines = T.size.learn_max_lines;
  const shape = wrapped(row.text, "code", c.text, inner, lines - 1, req.ellipsis, { selectable: true });
  shape.view.toolTip = $(row.where_full);
  const meta = wrapped(row.meta, "caption", c.text_secondary, inner, lines - 1, req.ellipsis, { selectable: true });
  const parts = [
    Object.assign(rule(inner, c), { gap: 0 }),
    Object.assign(shape, { gap: T.space.s3 }),
    Object.assign(meta, { gap: T.space.s1 }),
  ];
  const note = state.notes[row.id];
  if (note !== undefined) {
    parts.push(Object.assign(wrapped(note, "caption", c.text_tertiary, inner, 2, req.ellipsis), { gap: T.space.s2 }));
  } else {
    const specs =
      row.kind === "suggestion"
        ? [
            { label: req.remember, hint: row.hint_remember, kind: "review_remember", act: { type: "apply", id: row.id } },
            { label: req.dismiss, hint: req.hint_dismiss, kind: "review_dismiss", act: { type: "dismiss", id: row.id } },
          ]
        : [{ label: req.revoke, hint: req.hint_revoke, kind: "review_revoke", act: { type: "revoke", id: row.id } }];
    const actions = actionRow(specs, c, inner);
    actions.entries.forEach(function (entry) {
      entries.push(entry);
    });
    parts.push(Object.assign(actions, { gap: T.space.s2 }));
  }
  return stack(inner, parts);
}

function layoutReview(req, c, shown) {
  const width = T.size.window_width;
  const pad = T.space.s5;
  const inner = width - 2 * pad;
  const items = [];
  const entries = [];
  let cursor = 0;
  const add = function (made, gapBefore, x) {
    cursor += gapBefore;
    items.push({ view: made.view, top: cursor, height: made.height, x: x === undefined ? pad : x });
    cursor += made.height;
  };
  const band = layoutBand(req, c, width);
  items.push({ view: band.view, top: 0, height: band.height, x: 0 });
  cursor = band.height;
  if (req.notice) {
    add(wrapped(req.notice, "action", c.text, inner, T.size.learn_max_lines, req.ellipsis), pad);
  }
  let previous = "";
  req.rows.slice(0, shown).forEach(function (row) {
    if (row.kind !== previous) {
      const gap = previous === "" ? pad : T.space.s4;
      previous = row.kind;
      add(oneLine(row.kind === "suggestion" ? req.suggestions_label : req.approvals_label, "caption", c.text_tertiary, inner), gap);
    }
    add(reviewRow(req, c, inner, row, entries), T.space.s2);
  });
  const hidden = req.hidden + req.rows.length - Math.min(shown, req.rows.length);
  if (hidden > 0) {
    add(oneLine(req.more.replace("{n}", String(hidden)), "caption", c.text_tertiary, inner), T.space.s3);
  }
  const spec = { label: req.close_label, kind: "close", hint: "", keys: req.close_keys, sublabel: "" };
  const made = makeAnswer(spec, "outline", inner, T.size.button_height, c);
  add(made, pad);
  entries.push({ view: made.view, hint: "", kind: "close", index: 0, made: made });
  const brand = brandSpec();
  if (brand.footer === "line") {
    add(layoutBrandLine(req, c, inner, ""), pad);
  }
  cursor += pad;
  if (brand.footer === "strip") {
    const strip = layoutStrip(req, c, width);
    items.push({ view: strip.view, top: cursor, height: strip.height, x: 0 });
    cursor += strip.height;
  }
  return { items: items, total: cursor, entries: entries, colours: c, mark: band.mark, band: band, shown: shown };
}

function fitReview(req) {
  const c = T.colors;
  const limit = Math.min(T.size.window_max_height, screenRoom());
  let shown = req.rows.length;
  let laid = layoutReview(req, c, shown);
  while (laid.total > limit && shown > 0) {
    shown -= 1;
    laid = layoutReview(req, c, shown);
  }
  return laid;
}

function buildReview(req) {
  const laid = fitReview(req);
  const win = makeWindow(T.colors);
  setContent(win, laid, T.colors);
  return { win: win, laid: laid, colours: T.colors, width: T.size.window_width, total: laid.total, req: req };
}

function relayoutReview(ui) {
  const laid = fitReview(ui.req);
  setContent(ui.win, laid, ui.colours);
  ui.laid = laid;
  ui.total = laid.total;
  ui.hovered = null;
  state.press = null;
}

function screenRoom() {
  if (debug.screenHeight > 0) {
    return debug.screenHeight - 2 * T.space.s5;
  }
  const screen = $.NSScreen.mainScreen;
  return screen.isNil() ? T.size.window_max_height : Number(screen.visibleFrame.size.height) - 2 * T.space.s5;
}

// Centred on the screen, the top edge at one third of the height; never below the
// visible area. Returns the resting origin.
function place(ui, req) {
  const screen = $.NSScreen.mainScreen;
  if (screen.isNil()) {
    ui.win.center;
    return { x: Number(ui.win.frame.origin.x), y: Number(ui.win.frame.origin.y) };
  }
  const area = screen.visibleFrame;
  const left = Number(area.origin.x) + (Number(area.size.width) - ui.width) / 2;
  const topEdge = Number(area.origin.y) + Number(area.size.height) - Number(area.size.height) / T.size.window_top_divisor;
  // A further window of a request that waits at the same time lies down and to the right of
  // the first one (stack_dx/stack_dy come from the hook), but never off the visible area.
  const right = Number(area.origin.x) + Number(area.size.width) - ui.width;
  const x = Math.min(left + Number(req.stack_dx || 0), Math.max(left, right));
  const bottom = Math.max(Number(area.origin.y), topEdge - ui.total - Number(req.stack_dy || 0));
  ui.win.setFrameOrigin($.NSMakePoint(x, bottom));
  return { x: x, y: bottom };
}

// ---------------------------------------------------------------- keys and state

// Keys: Esc denies. Return does nothing (the default), denies or allows once, as
// return_answer says ("none", "deny", "once"); Cmd-Return always allows once; Option-1 allows the kind of request for a time.
// The wide permission has no key. Returns the index of the button a key press stands
// for, or null. Exact modifier match: anything else is ignored.
function keyAnswer(event, ui, returnAnswer) {
  if (skipped("keys")) {
    return null;
  }
  const code = Number(event.keyCode);
  const flags = Number(event.modifierFlags);
  const has = function (flag) {
    return (flags & Number(flag)) !== 0;
  };
  const cmd = has($.NSEventModifierFlagCommand);
  const opt = has($.NSEventModifierFlagOption);
  const shift = has($.NSEventModifierFlagShift);
  const ctrl = has($.NSEventModifierFlagControl);
  let kind = null;
  if (code === KEY_ESCAPE && !cmd && !opt && !shift && !ctrl) {
    kind = "deny";
  } else if ((code === KEY_RETURN || code === KEY_ENTER) && !opt && !shift && !ctrl) {
    kind = cmd ? "allow_once" : returnAnswer === "once" ? "allow_once" : returnAnswer === "deny" ? "deny" : null;
  } else if (code === KEY_DIGIT_1 && opt && !cmd && !shift && !ctrl) {
    kind = "allow_window";
  }
  return byKindIndex(ui, kind);
}

function byKindIndex(ui, kind) {
  const list = ui.laid.entries;
  for (let i = 0; i < list.length; i += 1) {
    if (list[i].kind === kind) {
      return list[i].index;
    }
  }
  return null;
}

// In the reminder Esc (no modifiers) closes it; so does Return when there is no button that
// opens something (then OK carries both keys). It never answers anything.
function closesReminder(event, hasOpen) {
  const code = Number(event.keyCode);
  return Number(event.modifierFlags & Number($.NSEventModifierFlagDeviceIndependentFlagsMask)) === NO_MODIFIERS &&
    (code === KEY_ESCAPE || (!hasOpen && (code === KEY_RETURN || code === KEY_ENTER)));
}

// Cmd-Return (and nothing else) opens the session or the app from the reminder.
function opensReminder(event) {
  const code = Number(event.keyCode);
  const flags = Number(event.modifierFlags & Number($.NSEventModifierFlagDeviceIndependentFlagsMask));
  return (code === KEY_RETURN || code === KEY_ENTER) && flags === Number($.NSEventModifierFlagCommand);
}

// A key in the reminder: what it did, for the input log. Closing needs no arming; opening
// does (keys count only once the arming gate lets them).
function reminderKey(ui, req, event) {
  const hasOpen = Boolean(req.open_action);
  if (closesReminder(event, hasOpen)) {
    state.closeRequested = true;
    return "close";
  }
  if (hasOpen && opensReminder(event)) {
    if (!state.gate.keys) {
      return "unarmed";
    }
    openSession(req);
    return "open";
  }
  return "ignored";
}

// In the review window only Esc (no modifiers) closes it; no key answers or runs anything.
function closesReview(event) {
  return Number(event.keyCode) === KEY_ESCAPE &&
    Number(event.modifierFlags & Number($.NSEventModifierFlagDeviceIndependentFlagsMask)) === NO_MODIFIERS;
}

const state = {
  answer: null,
  // How often the reminder started its action (the dry run only counts; see runOpen).
  openRuns: 0,
  openRequested: false,
  gate: null,
  // The answer a left mouse button went down on, and whether clicks were armed then.
  press: null,
  startedAt: 0,
  mode: "ask",
  leaving: null,
  closeRequested: false,
  // How often the watchdog had to force the window back to full opacity.
  alphaFixes: 0,
  // Mouse and key events received (always counted; logged one by one with debug_events).
  inputSeen: 0,
  // The input log (debug_events): see newInputLog and recordInput.
  inputLog: null,
  // The guard the window may run after a click (path, environment, timeout), or null.
  run: null,
  // How often the guard was started, and with which arguments (self test and probes).
  toolRuns: 0,
  toolLog: [],
  // The suggestion row of the question: "offer" (shown), "note" (a short result) or "off".
  learn: { phase: "offer", note: "" },
  // The review window: a short result per row id, shown in place of its actions.
  notes: {},
  // The review box of a long command: open (every line) or folded; null until it is first drawn.
  review: { open: null },
};

// ---------------------------------------------------------------- arming gate

// Clicks count from motion.arm_ms after the window was ordered front. Keys count from
// motion.arm_ms after that and after the window last became key, so a key typed before
// the window had the focus cannot answer it. Becoming key restarts only the key gate: a
// click on a window that is not key yet still counts (it makes the window key). Pure, so
// the dry run drives it with a simulated clock.
function newGate(shownAt) {
  const at = shownAt + T.motion.arm_ms;
  return { clickAt: at, keyAt: at, wasKey: false, restarts: 0, clicks: false, keys: false };
}

function stepGate(gate, now, isKey) {
  if (isKey && !gate.wasKey) {
    gate.keyAt = Math.max(gate.clickAt, now + T.motion.arm_ms);
    gate.restarts += 1;
  }
  gate.wasKey = isKey;
  gate.clicks = now >= gate.clickAt;
  gate.keys = now >= gate.keyAt;
  return gate;
}

// How long after the window appeared every arming animation has finished: arm_ms plus the
// longest fade, highlight or pulse that follows it.
function armSettleMs() {
  const m = T.motion;
  return m.arm_ms + Math.max(m.arm_fade_ms, m.arm_rest_fade_ms, m.arm_fill_ms, m.arm_trace_fade_ms, m.arm_highlight_ms, m.arm_reduced_fade_ms);
}

function clamp01(x) {
  return Math.min(1, Math.max(0, x));
}

// What Allow once shows at "now", as shares from 0 to 1: how much of the outline the trace has
// drawn (stroke), how visible the trace and its muted track are, the fill and the label, and the
// inner highlight. Pure, so the dry run checks it under a simulated clock. The animation reads
// arm_ms, the same number the gate uses, so the line closes the moment clicks start to count.
// Reduced motion (or the debug skip "animations") has no line and no highlight: the muted state
// lasts arm_ms, then one plain fade.
function armingLook01(gate, now) {
  const m = T.motion;
  const since = now - (gate.clickAt - m.arm_ms);
  const after = since - m.arm_ms;
  if (skipped("fade")) {
    return { stroke: 1, line: 0, fill: 1, glow: 0 };
  }
  if (reduced || skipped("animations")) {
    const fill = after < 0 ? 0 : clamp01(after / m.arm_reduced_fade_ms);
    return { stroke: 0, line: 1 - fill, fill: fill, glow: 0 };
  }
  const stroke = bezier(m.arm_trace_curve, clamp01(since / m.arm_ms));
  if (after < 0) {
    return { stroke: stroke, line: 1, fill: 0, glow: 0 };
  }
  const share = clamp01(after / m.arm_highlight_ms);
  const peak = m.arm_highlight_peak;
  const bump = share < peak ? share / peak : (1 - share) / (1 - peak);
  return { stroke: 1, line: 1 - clamp01(after / m.arm_trace_fade_ms), fill: clamp01(after / m.arm_fill_ms), glow: bump };
}

// How far into its pulse a button is that got an early click or key: 0 at rest, 1 at the peak.
// The button shrinks to arm_pulse_scale by that share; with reduced motion it brightens instead.
function pulseShare(entry, now) {
  const m = T.motion;
  if (entry.nudgeAt === undefined || now - entry.nudgeAt >= m.arm_pulse_ms) {
    return 0;
  }
  const p = clamp01((now - entry.nudgeAt) / m.arm_pulse_ms);
  return p < m.arm_pulse_peak ? p / m.arm_pulse_peak : (1 - p) / (1 - m.arm_pulse_peak);
}

// A gate that is open now (the reminder: its only button closes it, it never answers).
function openGate(now) {
  const gate = newGate(now - armSettleMs());
  gate.wasKey = true;
  return stepGate(gate, now, true);
}

// ---------------------------------------------------------------- the reminder's action

// Runs the programs the hook prepared (req.open_action: argument lists, the first item of each an
// absolute path), one after the other, without a shell, with the environment from the request,
// no input and no output. Failures are counted and never stop the others: the action only brings
// something forward. Only openSession calls it, which only an armed click or key reaches. A dry
// run counts and starts nothing. Never throws.
function runOpen(spec) {
  state.openRuns += 1;
  if (dryRun || !spec || !Array.isArray(spec.steps)) {
    return;
  }
  let ok = 0;
  spec.steps.forEach(function (step) {
    const valid = Array.isArray(step) && step.length > 0 && String(step[0]).charAt(0) === "/" && $.NSFileManager.defaultManager.isExecutableFileAtPath($(String(step[0])));
    if (!valid) {
      return;
    }
    const started = uptimeMs();
    const task = $.NSTask.alloc.init;
    task.launchPath = $(String(step[0]));
    task.arguments = $(step.slice(1).map(String));
    task.environment = $(spec.env || {});
    task.standardInput = $.NSFileHandle.fileHandleWithNullDevice;
    task.standardOutput = $.NSFileHandle.fileHandleWithNullDevice;
    task.standardError = $.NSFileHandle.fileHandleWithNullDevice;
    task.launch;
    while (task.isRunning && uptimeMs() - started < spec.timeout_ms) {
      $.NSRunLoop.currentRunLoop.runUntilDate($.NSDate.dateWithTimeIntervalSinceNow(TOOL_POLL_SECONDS));
    }
    if (task.isRunning) {
      task.terminate;
      return;
    }
    ok += task.terminationStatus === 0 ? 1 : 0;
  });
  console.log(OPEN_PREFIX + JSON.stringify({ ok: ok, steps: spec.steps.length }));
}

// What a click or key on the open button does: start the action, then close the reminder (its
// job is done). Does nothing without an action.
function openSession(req) {
  if (!req.open_action) {
    return;
  }
  runOpen(req.open_action);
  state.openRequested = true;
  state.closeRequested = true;
}

// ---------------------------------------------------------------- the guard (learning)

// The only place that starts the guard binary: no shell, standard input and error from the
// null device, an environment from the request (an allow list made by the hook), a timeout.
// Everything that reaches it goes through learnClick, which only a click on an armed action
// calls (pointer). Returns what happened; never throws.
function runTool(args) {
  state.toolRuns += 1;
  state.toolLog.push(args.join(" "));
  const spec = state.run;
  const out = { launched: false, status: -1, text: "", ms: 0 };
  if (!spec || !spec.path || !$.NSFileManager.defaultManager.isExecutableFileAtPath($(spec.path))) {
    return out;
  }
  const started = uptimeMs();
  const task = $.NSTask.alloc.init;
  task.launchPath = $(spec.path);
  task.arguments = $(args);
  task.environment = $(spec.env);
  task.standardInput = $.NSFileHandle.fileHandleWithNullDevice;
  task.standardError = $.NSFileHandle.fileHandleWithNullDevice;
  const pipe = $.NSPipe.pipe;
  task.standardOutput = pipe;
  task.launch;
  out.launched = true;
  while (task.isRunning && uptimeMs() - started < spec.timeout_ms) {
    $.NSRunLoop.currentRunLoop.runUntilDate($.NSDate.dateWithTimeIntervalSinceNow(TOOL_POLL_SECONDS));
  }
  out.ms = uptimeMs() - started;
  if (task.isRunning) {
    task.terminate;
    out.launched = false;
    return out;
  }
  out.status = Number(task.terminationStatus);
  const data = pipe.fileHandleForReading.readDataToEndOfFile;
  out.text = ObjC.unwrap($.NSString.alloc.initWithDataEncoding(data, $.NSUTF8StringEncoding));
  return out;
}

// The three commands the window can run. "--ui-confirmed" appears here and nowhere else:
// the guard is told a person clicked, so only learnClick (after a real, armed click on the
// Remember action of exactly this suggestion) may call applyArgs.
function applyArgs(id) {
  return ["learn", "--apply", id, "--ui-confirmed", "--format", "json"];
}

function dismissArgs(id) {
  return ["learn", "--dismiss", id, "--format", "json"];
}

function revokeArgs(id) {
  return ["allow", "revoke", id];
}

// ok when the guard exited 0 and, for a JSON command, the document has the expected key.
// Otherwise the guard's error code (a fixed set of words), or "unreachable" for a failed
// start, a timeout or an answer that is not the expected JSON.
function toolOutcome(res, okKey) {
  if (!res.launched) {
    return { ok: false, code: "unreachable" };
  }
  if (okKey === "") {
    return res.status === 0 ? { ok: true, code: "" } : { ok: false, code: "other" };
  }
  let doc = null;
  try {
    doc = JSON.parse(res.text);
  } catch (e) {
    doc = null;
  }
  if (doc === null || typeof doc !== "object" || doc.schema !== 1) {
    return { ok: false, code: "unreachable" };
  }
  if (res.status === 0 && doc[okKey] !== undefined && doc.error === undefined) {
    return { ok: true, code: "" };
  }
  const code = doc.error && typeof doc.error.code === "string" ? doc.error.code : "";
  return { ok: false, code: /^[a-z_]+$/.test(code) ? code : "other" };
}

// What a click on a learning action does. Returns the outcome; the caller shows it.
function doAct(act) {
  const table = {
    apply: { args: applyArgs, key: "approval", name: "remember" },
    dismiss: { args: dismissArgs, key: "dismissed_one", name: "dismiss" },
    revoke: { args: revokeArgs, key: "", name: "revoke" },
  };
  const entry = table[act.type];
  const res = runTool(entry.args(act.id));
  const outcome = toolOutcome(res, entry.key);
  console.log(LEARN_PREFIX + JSON.stringify({ action: entry.name, ok: outcome.ok ? 1 : 0, code: outcome.code, ms: res.ms }));
  outcome.name = entry.name;
  return outcome;
}

function reasonText(table, code, note) {
  return note.replace("{reason}", table[code] || table.other);
}

// ---------------------------------------------------------------- clicks

// The frame of an answer in window coordinates (bottom-left origin, points). The content
// view covers the whole window (full size content view, the title bar is hidden), so
// these are the coordinates of event.locationInWindow. $() is nil (a JavaScript null
// would arrive as NSNull).
function entryFrame(entry) {
  const f = entry.view.convertRectToView(entry.view.bounds, $());
  return { x: Number(f.origin.x), y: Number(f.origin.y), w: Number(f.size.width), h: Number(f.size.height) };
}

function inFrame(f, x, y) {
  return x >= f.x && x < f.x + f.w && y >= f.y && y < f.y + f.h;
}

// The live hit test: the answer under a point in window coordinates, or null.
function hitEntry(ui, x, y) {
  // The link of the review box is hit like an answer, but it is no answer.
  const list = ui.laid.toggle ? ui.laid.entries.concat([ui.laid.toggle]) : ui.laid.entries;
  for (let i = 0; i < list.length; i += 1) {
    if (inFrame(entryFrame(list[i]), x, y)) {
      return list[i];
    }
  }
  return null;
}

// What a left mouse event ("down", "drag", "up") at a window point does. An answer needs
// the button to go down and up on the same answer, with clicks armed at both moments.
// Returns what happened, for the input log; "" means the event is not for an answer and
// goes on to AppKit (text selection, scrolling, moving the window).
function pointer(ui, type, x, y) {
  const hit = hitEntry(ui, x, y);
  if (type === "down") {
    if (hit === null) {
      return "";
    }
    state.press = { entry: hit, armed: state.gate.clicks };
    if (!state.gate.clicks && hit.kind !== "review_toggle") {
      nudge(hit);
    }
    return "press";
  }
  if (state.press === null) {
    return "";
  }
  if (type === "drag") {
    return "drag";
  }
  const press = state.press;
  state.press = null;
  if (hit !== press.entry) {
    return "released";
  }
  if (hit.kind === "close" && state.mode === "reminder") {
    // Closing the reminder is harmless and needs no arming.
    state.closeRequested = true;
    return "close";
  }
  if (hit.kind === "review_toggle") {
    // Showing more of the command is harmless and needs no arming.
    toggleReview(ui);
    return "toggle";
  }
  if (!press.armed || !state.gate.clicks) {
    return "unarmed";
  }
  if (hit.kind === "close") {
    state.closeRequested = true;
    return "close";
  }
  if (hit.kind === "open") {
    openSession(ui.req);
    return "open";
  }
  if (hit.act !== undefined) {
    return learnClick(ui, hit.act);
  }
  state.answer = hit.index;
  return "answer";
}

// An early click or key: the button pulses once and nothing else happens. The input itself is
// dropped exactly as before: nothing is queued to run when the gate opens.
function nudge(entry) {
  entry.nudgeAt = uptimeMs();
}

// A click on a learning action (the guard's commands are run here and nowhere else), after
// the button went down and up on that action with clicks armed. In the question, Remember
// that worked answers this request with "allow once" as well; when it fails the request is
// not answered (the person still chooses) and a short note says why. Not again hides the row.
// In the review window the row shows the result in place of its actions.
function learnClick(ui, act) {
  const outcome = doAct(act);
  if (state.mode === "review") {
    const done = ui.req.notes[outcome.name];
    state.notes[act.id] = outcome.ok ? done : reasonText(ui.req.errors, outcome.code, ui.req.error_note);
    relayoutReview(ui);
    return outcome.ok ? outcome.name : outcome.name + "_failed";
  }
  const row = ui.req.learn;
  if (act.type === "apply" && outcome.ok) {
    const once = byKindIndex(ui, "allow_once");
    if (once !== null) {
      state.answer = once;
    }
    return "remember";
  }
  if (outcome.ok) {
    state.learn = { phase: "note", note: row.dismissed_note };
  } else {
    const template = act.type === "apply" ? row.error_note : row.dismiss_error_note;
    state.learn = { phase: "note", note: reasonText(row.errors, outcome.code, template) };
  }
  relayout(ui);
  return outcome.ok ? "dismissed" : outcome.name + "_failed";
}

// How far the plates dim now (a share of their opacity): the calm breath of the reminder.
// It is 0 whenever the window is not a reminder or motion is reduced.
function breathShare(ui, now) {
  if (state.mode !== "reminder" || state.leaving !== null || reduced || skipped("animations")) {
    return 0;
  }
  const p = ((now - ui.reminderStart) % T.animation.pulse_ms) / T.animation.pulse_ms;
  const triangle = p < 1 / 2 ? p * 2 : (1 - p) * 2;
  return T.animation.pulse_amplitude * bezier(T.animation.pulse_curve, triangle);
}

// Puts Allow once into the state armingLook01 computed. Only values that changed are written:
// every property set is a call over the bridge, and after the animation nothing changes.
function applyArming(look, share, entry, flash) {
  const key = [share.stroke, share.line, share.fill, share.glow, flash].map(function (x) {
    return x.toFixed(ARMING_DIGITS);
  }).join(" ");
  if (entry.armingKey === key) {
    return;
  }
  entry.armingKey = key;
  entry.made.chrome.layer.opacity = share.fill;
  look.label.alphaValue = share.fill;
  look.muted.alphaValue = Math.min(1, 1 - share.fill + flash);
  if (look.trace !== null) {
    look.trace.strokeEnd = share.stroke;
    look.trace.opacity = share.line;
    look.track.opacity = share.line;
    look.glow.opacity = share.glow;
  }
}

// Buttons: hover, press, arming and the colours that go with them.
function updateButtons(ui, now) {
  if (skipped("hover")) {
    return;
  }
  const point = ui.win.mouseLocationOutsideOfEventStream;
  const gate = state.gate;
  const disarmed = skipped("fade") ? 1 : T.motion.arm_opacity;
  const fadeMs = reduced || skipped("animations") ? T.motion.arm_reduced_fade_ms : T.motion.arm_rest_fade_ms;
  const fade = clamp01((now - gate.clickAt) / fadeMs);
  const c = ui.colours;
  ui.hovered = null;
  ui.laid.entries.forEach(function (entry) {
    // The same frame and test as the click hit test.
    const inside = gate.clicks && inFrame(entryFrame(entry), Number(point.x), Number(point.y));
    const pressed = inside && state.press !== null && state.press.entry === entry;
    if (inside) {
      ui.hovered = entry.kind === "close" ? null : entry.kind;
    }
    const pulse = pulseShare(entry, now);
    const flash = reduced || skipped("animations") ? pulse * T.motion.arm_pulse_flash : 0;
    if (entry.made.arming === null) {
      entry.view.alphaValue = Math.min(1, (gate.clicks ? disarmed + (1 - disarmed) * fade : disarmed) + flash);
    } else {
      applyArming(entry.made.arming, armingLook01(gate, now), entry, pulse > 0 ? flash : 0);
    }
    // Key caps show only while keys count.
    entry.made.caps.forEach(function (cap) {
      cap.view.hidden = !gate.keys;
    });
    if (entry.press === undefined) {
      entry.press = newTween(1);
    }
    retarget(entry.press, pressed ? T.animation.press_scale : 1, now, T.animation.press_ms, T.animation.press_curve);
    const scale = tweenValue(entry.press, now) * (reduced || skipped("animations") ? 1 : 1 - (1 - T.motion.arm_pulse_scale) * pulse);
    const bounds = entry.view.bounds;
    const w = Number(bounds.size.width);
    const h = Number(bounds.size.height);
    entry.made.chrome.frame = $.NSMakeRect((w - w * scale) / 2, (h - h * scale) / 2, w * scale, h * scale);
    if (skipped("layers")) {
      return;
    }
    const key = String(entry.kind) + (inside ? "h" : "") + (pressed ? "p" : "");
    if (entry.styleKey === key) {
      return;
    }
    entry.styleKey = key;
    const layer = entry.made.chrome.layer;
    if (entry.made.primary) {
      layer.backgroundColor = pressed ? darker(c.primary_fill, T.animation.press_darken) : cg(c.primary_fill);
    } else if (entry.made.row) {
      layer.backgroundColor = inside ? cg(c.command_bg) : cg(c.surface + "00");
    } else {
      layer.borderColor = cg(inside ? c.button_border_hover : c.button_border);
      layer.backgroundColor = pressed ? cg(c.command_bg) : cg(c.surface + "00");
    }
  });
}

// "N more lines, scroll" disappears when the box is scrolled to the end.
function updateCue(ui) {
  const laid = ui.laid;
  if (laid.cue === null || skipped("cue")) {
    return;
  }
  const top = Number(laid.box.scroll.contentView.bounds.origin.y);
  const remaining = laid.box.used - (top + laid.box.inner);
  laid.cue.view.hidden = remaining <= SCROLL_SLACK;
}

// The footer sentence counts down (footerText). While the window is not key the footer says
// how to get the keys. The chip stays as it is.
function updateTexts(ui, req, now) {
  const laid = ui.laid;
  const left = Math.max(0, req.wait_seconds - (now - state.startedAt) / MS_PER_SECOND);
  const wanted = state.gate.wasKey ? footerText(req, left) : laid.clickText;
  if (ObjC.unwrap(laid.footerText.view.stringValue) !== wanted) {
    laid.footerText.view.attributedStringValue = styled(wanted, "caption", ui.colours.text_tertiary);
  }
}

// The plates' breath and the window's entrance and exit: frame updates driven by the loop.
function animate(ui, now) {
  breatheAt(ui.laid.mark, breathShare(ui, now));
  if (state.leaving !== null) {
    return;
  }
  // The window is fully opaque from its first frame: the entrance moves it, it never
  // fades it. Watchdog: outside the exit any alpha below 1 is forced back and counted.
  if (Number(ui.win.alphaValue) < 1) {
    ui.win.alphaValue = 1;
    state.alphaFixes += 1;
  }
  const ms = span(T.animation.enter_ms);
  const p = ms > 0 ? Math.min(1, (now - state.startedAt) / ms) : 1;
  if (ui.rest && !ui.risen) {
    const eased = p >= 1 ? 1 : bezier(T.animation.enter_curve, p);
    ui.win.setFrameOrigin($.NSMakePoint(ui.rest.x, ui.rest.y - T.animation.enter_rise * (1 - eased)));
    ui.risen = p >= 1;
  }
}

function animating(ui, now) {
  // The arming animation, and with reduced motion its plain fade, also needs frames.
  if (now - state.startedAt < armSettleMs() || ui.laid.entries.some(function (entry) {
    return pulseShare(entry, now) > 0;
  })) {
    return true;
  }
  if (reduced || skipped("animations")) {
    return false;
  }
  if (state.mode === "reminder" || state.leaving !== null) {
    return true;
  }
  if (now - state.startedAt < T.animation.enter_ms) {
    return true;
  }
  return ui.laid.entries.some(function (entry) {
    return entry.press !== undefined && tweenActive(entry.press, now);
  });
}

// Everything the event loop redraws on each pass.
function tick(ui, req, now) {
  updateButtons(ui, now);
  if (state.mode === "ask") {
    updateCue(ui);
    updateToggle(ui);
    updateTexts(ui, req, now);
  }
  animate(ui, now);
}

function keyEvent(code, flags) {
  return $.NSEvent.keyEventWithTypeLocationModifierFlagsTimestampWindowNumberContextCharactersCharactersIgnoringModifiersIsARepeatKeyCode(
    $.NSEventTypeKeyDown,
    $.NSMakePoint(0, 0),
    flags,
    0,
    0,
    $(),
    $(""),
    $(""),
    false,
    code,
  );
}

// One wait for the next event, exactly as the live loop waits.
function nextEvent(app, seconds) {
  return app.nextEventMatchingMaskUntilDateInModeDequeue(
    EVENT_MASK_ALL,
    $.NSDate.dateWithTimeIntervalSinceNow(seconds),
    $.NSDefaultRunLoopMode,
    true,
  );
}

function fail(what) {
  throw new Error("self test: " + what);
}

// The loop must be able to dequeue events at all. An application-defined event (not an
// input event; it stays in this process's own queue and reaches no window) is posted and
// must come back through nextEvent. With $.NSEventMaskAny as the mask it never does.
function checkEventMask(app) {
  const posted = $.NSEvent.otherEventWithTypeLocationModifierFlagsTimestampWindowNumberContextSubtypeData1Data2(
    $.NSEventTypeApplicationDefined,
    $.NSMakePoint(0, 0),
    NO_MODIFIERS,
    0,
    0,
    $(),
    SELF_TEST_SUBTYPE,
    0,
    0,
  );
  app.postEventAtStart(posted, true);
  const got = nextEvent(app, POLL_SECONDS);
  if (got.isNil() || Number(got.type) !== Number($.NSEventTypeApplicationDefined) || Number(got.subtype) !== SELF_TEST_SUBTYPE) {
    fail("the event loop's mask dequeues no event");
  }
}

// Every answer's frame, computed by hand from the view tree, must equal the frame the hit
// test uses; its centre must hit that answer and no other view may cover it; a point in
// the header band must hit nothing. Window coordinates must be content coordinates.
function checkHits(ui, where) {
  const content = ui.win.contentView;
  const cf = content.frame;
  const wf = ui.win.frame;
  if (Number(cf.origin.x) !== 0 || Number(cf.origin.y) !== 0 || Number(cf.size.height) !== Number(wf.size.height)) {
    fail(where + ": the content view does not cover the window");
  }
  ui.laid.entries.forEach(function (entry) {
    let x = 0;
    let y = 0;
    let view = entry.view;
    while (!view.isNil() && !view.isEqual(content)) {
      x += Number(view.frame.origin.x);
      y += Number(view.frame.origin.y);
      view = view.superview;
    }
    const f = entryFrame(entry);
    if (view.isNil() || Math.abs(f.x - x) > SCROLL_SLACK || Math.abs(f.y - y) > SCROLL_SLACK) {
      fail(where + ": frame of " + entry.kind);
    }
    const cx = f.x + f.w / 2;
    const cy = f.y + f.h / 2;
    if (hitEntry(ui, cx, cy) !== entry) {
      fail(where + ": the centre of " + entry.kind + " hits " + (hitEntry(ui, cx, cy) || { kind: "nothing" }).kind);
    }
    const top = content.hitTest($.NSMakePoint(cx, cy));
    if (top.isNil() || !(top.isEqual(entry.view) || top.isDescendantOf(entry.view))) {
      fail(where + ": another view covers " + entry.kind);
    }
  });
  const band = ui.laid.items[0];
  if (hitEntry(ui, ui.width / 2, ui.total - band.height / 2) !== null) {
    fail(where + ": the header band hits an answer");
  }
}

// A click is a press and a release on the same answer while clicks are armed.
function checkClicks(ui, entry, expect) {
  const f = entryFrame(entry);
  const cx = f.x + f.w / 2;
  const cy = f.y + f.h / 2;
  state.answer = null;
  state.closeRequested = false;
  const down = pointer(ui, "down", cx, cy);
  const up = pointer(ui, "up", cx, cy);
  if (down !== "press" || up !== expect) {
    fail("click on " + entry.kind + " gave " + down + "/" + up + ", expected press/" + expect);
  }
}

// The arming gate under a simulated clock: clicks arm after arm_ms and stay armed; keys
// arm arm_ms after the window became key; staying key never restarts it.
function checkGate() {
  const arm = T.motion.arm_ms;
  const t0 = 0;
  const g = newGate(t0);
  stepGate(g, t0, false);
  if (g.clicks || g.keys) {
    fail("gate armed at once");
  }
  stepGate(g, t0 + arm / 2, true);
  stepGate(g, t0 + arm, true);
  if (!g.clicks || g.keys) {
    fail("gate after arm_ms: clicks " + g.clicks + ", keys " + g.keys);
  }
  for (let t = t0 + arm; t <= t0 + arm * BEZIER_STEPS; t += arm / 2) {
    stepGate(g, t, true);
  }
  if (!g.clicks || !g.keys || g.restarts !== 1) {
    fail("gate never ends: clicks " + g.clicks + ", keys " + g.keys + ", restarts " + g.restarts);
  }
  const later = t0 + arm * BEZIER_STEPS;
  stepGate(g, later + 1, false);
  stepGate(g, later + 2, true);
  if (!g.clicks || g.keys) {
    fail("gate after becoming key again");
  }
  stepGate(g, later + 2 + arm, true);
  if (!g.keys || g.restarts !== 2) {
    fail("key gate does not end after becoming key again");
  }
  checkArmingLook();
}

// What Allow once shows during the gate, under a simulated clock: the line is half way drawn
// before arm_ms and closes exactly when clicks start to count (the animation reads the number
// the gate uses), the fill follows, the trace is gone and the button is exactly the enabled
// one afterwards. Reduced motion has no line and a plain fade after arm_ms.
function checkArmingLook() {
  if (skipped("fade")) {
    return;
  }
  const m = T.motion;
  const t0 = uptimeMs();
  const gate = stepGate(newGate(t0), t0, false);
  if (gate.clickAt - t0 !== m.arm_ms) {
    fail("the gate and the arming animation disagree: " + (gate.clickAt - t0) + " ms, arm_ms " + m.arm_ms);
  }
  const was = reduced;
  if (!was && !skipped("animations")) {
    checkTrace(gate, t0);
  }
  reduced = true;
  const plain = armingLook01(gate, t0 + m.arm_ms - 1);
  const fading = armingLook01(gate, t0 + m.arm_ms + m.arm_reduced_fade_ms / 2);
  const over = armingLook01(gate, t0 + m.arm_ms + m.arm_reduced_fade_ms);
  reduced = was;
  if (plain.fill !== 0 || plain.stroke !== 0 || fading.fill <= 0 || fading.fill >= 1 || over.fill !== 1 || over.glow !== 0) {
    fail("arming look with reduced motion: " + JSON.stringify([plain, fading, over]));
  }
  // An open gate (the reminder) is settled at once.
  const open = armingLook01(openGate(t0), t0);
  if (open.fill !== 1 || open.line !== 0) {
    fail("an open gate is not settled: " + JSON.stringify(open));
  }
}

// The animated look (no reduced motion, no debug skip of the animations).
function checkTrace(gate, t0) {
  const m = T.motion;
  const start = armingLook01(gate, t0);
  const mid = armingLook01(gate, t0 + m.arm_ms / 2);
  const justBefore = armingLook01(gate, t0 + m.arm_ms - 1);
  const closed = armingLook01(gate, t0 + m.arm_ms);
  const done = armingLook01(gate, t0 + armSettleMs());
  const fine = start.stroke < ARMING_EPSILON && start.fill === 0 && start.line === 1 &&
    mid.stroke > 0 && mid.stroke < 1 && mid.fill === 0 &&
    justBefore.stroke < 1 && justBefore.fill === 0 &&
    closed.stroke === 1 && closed.fill === 0 &&
    done.fill === 1 && done.line === 0 && done.glow === 0 &&
    armingLook01(gate, t0 + m.arm_ms + m.arm_highlight_ms * m.arm_highlight_peak).glow > 0;
  if (!fine) {
    fail("arming look: " + JSON.stringify([start, mid, justBefore, closed, done]));
  }
}

// Dry run: besides building every view, run the code the live loop runs on each pass
// (buttons, cue, texts, animation) once against the window that is never shown, check the
// event mask, the click hit test (question and reminder), the arming gate and the key
// mapping. A bridge or geometry mistake then fails the dry run, doctor and the tests,
// not a live popup.
// The input log: a thousand pointer moves use up no line, a click after them is logged,
// hover changes are logged, and past the budget one "truncated" line counts the rest.
function checkInputLog() {
  const log = newInputLog(SELF_TEST_SUBTYPE);
  const move = function (i, hit) {
    return recordInput(log, { type: "moved", t_ms: i, x: i, y: i, hit: hit, mode: "ask" });
  };
  for (let i = 0; i < BYTE_MAX * THIRD; i += 1) {
    move(i, "none");
  }
  const hover = move(BYTE_MAX * THIRD, "deny");
  const click = recordInput(log, { type: "left_down", t_ms: 1, hit: "deny", result: "press" });
  if (hover.length !== 1 || hover[0].type !== "hover" || click.length !== 1 || click[0].type !== "left_down") {
    fail("input log: a click after many moves was not logged");
  }
  const sum = inputSummary(log);
  if (sum.moved_count !== BYTE_MAX * THIRD + 1 || sum.lines !== 2 || sum.first_moved[0] !== 0) {
    fail("input log: moves used up lines");
  }
  let marks = 0;
  for (let i = 0; i < SELF_TEST_SUBTYPE * 2; i += 1) {
    recordInput(log, { type: "key_down", t_ms: i, hit: "none", result: "passed" }).forEach(function (r) {
      marks += r.type === "truncated" ? 1 : 0;
    });
  }
  if (marks !== 1 || log.lines !== SELF_TEST_SUBTYPE || log.dropped !== SELF_TEST_SUBTYPE + 2) {
    fail("input log: truncation marker or dropped count");
  }
}

// The footer sentence: the clock format and what each countdown mode shows at the start and in
// the last seconds. The fixed sentence is the one that names the whole wait.
function checkFooter(req) {
  const minute = SECONDS_PER_MINUTE;
  const clocks = [[0, "0:00"], [1, "0:00"], [2, "0:01"], [minute, "0:59"], [minute + 1, "1:00"], [2 * minute, "1:59"]];
  clocks.forEach(function (pair) {
    if (clockText(pair[0]) !== pair[1]) {
      fail("clock " + pair[0] + " gave " + clockText(pair[0]) + ", expected " + pair[1]);
    }
  });
  const visible = T.motion.countdown_visible_s;
  const counted = function (left) {
    return req.footer_timeout.replace("{time}", clockText(left));
  };
  const was = debug.skip;
  debug.skip = [];
  const modes = {
    always: [[req.wait_seconds, counted(req.wait_seconds)], [visible, counted(visible)]],
    // When the countdown is visible for the whole wait (countdown_visible_s >= wait_seconds),
    // "last" counts from the start like "always": there is no time for the fixed sentence.
    last: visible < req.wait_seconds
      ? [[req.wait_seconds, req.footer_fixed], [visible + 1, req.footer_fixed], [visible, counted(visible)]]
      : [[req.wait_seconds, counted(req.wait_seconds)], [visible, counted(visible)]],
    off: [[req.wait_seconds, req.footer_fixed], [visible, req.footer_fixed]],
  };
  Object.keys(modes).forEach(function (mode) {
    modes[mode].forEach(function (pair) {
      const got = footerText({ countdown: mode, footer_timeout: req.footer_timeout, footer_fixed: req.footer_fixed }, pair[0]);
      if (got !== pair[1]) {
        fail("footer in mode " + mode + " with " + pair[0] + " s left: " + got);
      }
    });
  });
  debug.skip = was;
}

// The reminder's keys and its action: Esc closes, Return closes only without an open button, and
// Cmd-Return opens only with keys armed. Nothing starts without an armed click or key. The dry
// run starts no program; openRuns counts what would have run.
function checkReminderKeys(ui, req) {
  const command = Number($.NSEventModifierFlagCommand);
  const esc = keyEvent(KEY_ESCAPE, NO_MODIFIERS);
  const ret = keyEvent(KEY_RETURN, NO_MODIFIERS);
  const cmdRet = keyEvent(KEY_RETURN, command);
  const hasOpen = Boolean(req.open_action);
  if (!closesReminder(esc, hasOpen) || closesReminder(keyEvent(KEY_ESCAPE, command), hasOpen) || closesReminder(ret, hasOpen) === hasOpen) {
    fail("reminder keys");
  }
  const runs = state.openRuns;
  const reset = function () {
    state.closeRequested = false;
    state.openRequested = false;
    state.press = null;
  };
  reset();
  if (!hasOpen) {
    if (opensReminder(cmdRet) && reminderKey(ui, req, cmdRet) !== "ignored") {
      fail("a reminder without an action reacted to Cmd-Return");
    }
    reset();
    return;
  }
  const open = ui.laid.entries.filter(function (entry) {
    return entry.kind === "open";
  })[0];
  const centre = entryFrame(open);
  const x = centre.x + centre.w / 2;
  const y = centre.y + centre.h / 2;
  // Not armed yet: neither a click nor Cmd-Return starts anything.
  state.gate = newGate(uptimeMs());
  pointer(ui, "down", x, y);
  if (pointer(ui, "up", x, y) !== "unarmed" || reminderKey(ui, req, cmdRet) !== "unarmed" || state.openRuns !== runs || state.closeRequested) {
    fail("the reminder's action started before the arming delay ended");
  }
  reset();
  // Armed: Esc and Return do not start it, Cmd-Return and a click do, once each.
  state.gate = openGate(uptimeMs());
  if (reminderKey(ui, req, esc) !== "close" || reminderKey(ui, req, ret) !== "ignored" || state.openRuns !== runs) {
    fail("a reminder key started the action");
  }
  reset();
  if (reminderKey(ui, req, cmdRet) !== "open" || state.openRuns !== runs + 1 || !state.closeRequested || !state.openRequested) {
    fail("Cmd-Return did not open");
  }
  reset();
  pointer(ui, "down", x, y);
  if (pointer(ui, "up", x, y) !== "open" || state.openRuns !== runs + 2) {
    fail("a click did not open");
  }
  state.openRuns = runs;
  reset();
}

function selfTest(app, ui, req) {
  checkEventMask(app);
  checkGate();
  checkInputLog();
  const now = uptimeMs();
  state.startedAt = now;
  state.gate = openGate(now);
  ui.win.alphaValue = 0;
  tick(ui, req, now + 1);
  // Fully opaque from the first frame (a live window was once reported invisible).
  if (Number(ui.win.alphaValue) !== 1) {
    fail("alpha " + Number(ui.win.alphaValue) + " in the first frame");
  }
  tick(ui, req, now + T.animation.enter_ms);
  if (Number(ui.win.alphaValue) !== 1) {
    fail("alpha " + Number(ui.win.alphaValue) + " after the entrance");
  }
  state.leaving = "allow_once";
  tick(ui, req, now + 2);
  state.leaving = null;
  checkHits(ui, "question");
  ui.laid.entries.forEach(function (entry) {
    if (entry.act !== undefined) {
      return;
    }
    checkClicks(ui, entry, "answer");
    if (state.answer !== entry.index) {
      fail("click on " + entry.kind + " answered " + state.answer);
    }
  });
  const deny = ui.laid.entries[0];
  const second = ui.laid.entries[1];
  const fd = entryFrame(deny);
  const fs = entryFrame(second);
  pointer(ui, "down", fd.x + fd.w / 2, fd.y + fd.h / 2);
  if (pointer(ui, "up", fs.x + fs.w / 2, fs.y + fs.h / 2) !== "released") {
    fail("a press on one answer and a release on another answered");
  }
  state.gate = newGate(now);
  stepGate(state.gate, now, true);
  deny.nudgeAt = undefined;
  pointer(ui, "down", fd.x + fd.w / 2, fd.y + fd.h / 2);
  // An early press pulses the button, and a pulse is over after arm_pulse_ms.
  if (pulseShare(deny, uptimeMs()) < 0 || deny.nudgeAt === undefined || pulseShare(deny, deny.nudgeAt + T.motion.arm_pulse_ms) !== 0) {
    fail("an early press did not pulse the button");
  }
  state.gate = openGate(now);
  if (pointer(ui, "up", fd.x + fd.w / 2, fd.y + fd.h / 2) !== "unarmed") {
    fail("a press during the arming delay answered");
  }
  const once = byKindIndex(ui, "allow_once");
  const denyIndex = byKindIndex(ui, "deny");
  const none = skipped("keys");
  const command = Number($.NSEventModifierFlagCommand);
  const option = Number($.NSEventModifierFlagOption);
  const cases = [
    [KEY_ESCAPE, NO_MODIFIERS, none ? null : denyIndex],
    [KEY_RETURN, NO_MODIFIERS, none ? null : req.return_answer === "once" ? once : req.return_answer === "deny" ? denyIndex : null],
    [KEY_RETURN, command, none ? null : once],
    [KEY_RETURN, Number($.NSEventModifierFlagControl), null],
    [KEY_DIGIT_1, NO_MODIFIERS, null],
    [KEY_DIGIT_1, option | command, null],
  ];
  cases.forEach(function (entry) {
    const got = keyAnswer(keyEvent(entry[0], entry[1]), ui, req.return_answer);
    if (got !== entry[2]) {
      fail("key " + entry[0] + " gave " + got + ", expected " + entry[2]);
    }
  });
  checkFooter(req);
  checkReviewBox(ui, req);
  // The reminder: its Close button is hit and closes; then the question comes back.
  const question = ui.laid;
  showReminder(ui, req);
  tick(ui, req, uptimeMs());
  checkHits(ui, "reminder");
  checkClicks(ui, ui.laid.entries[0], "close");
  if (!state.closeRequested || state.answer !== null) {
    fail("the reminder's Close button");
  }
  checkReminderKeys(ui, req);
  setContent(ui.win, question, ui.colours);
  ui.laid = question;
  ui.total = question.total;
  state.mode = "ask";
  state.answer = null;
  state.press = null;
  state.closeRequested = false;
  state.alphaFixes = 0;
  state.gate = openGate(now);
  checkActions(ui, req);
}

// The review box of a long command: its header and lines are the ones the request names, the
// folded box leaves out only lines the request did not mark, and the open box holds every
// line exactly as written. The link under it switches the views by a click at any time, also
// before the answers are armed.
function checkReviewBox(ui, req) {
  const rv = req.review;
  if (!rv) {
    return;
  }
  const exact = rv.lines
    .map(function (line) {
      return line.runs
        .map(function (run) {
          return run.text;
        })
        .join("");
    })
    .join("\n");
  const was = state.review.open;
  state.review.open = true;
  relayout(ui);
  if (ObjC.unwrap(ui.laid.box.scroll.documentView.string) !== exact) {
    fail("review: the open box does not hold the command exactly");
  }
  state.review.open = false;
  relayout(ui);
  const folded = ObjC.unwrap(ui.laid.box.scroll.documentView.string);
  // Every line the folded box keeps is seen without scrolling, and the window fits the screen,
  // whenever the screen has room for that. On a screen too low even for the grown window the
  // layout falls back to a scrolling box within the usual window limit, which is not a fault.
  const shortfall = ui.laid.box.used - ui.laid.box.inner;
  const room = screenRoom();
  const scrolls = shortfall > SCROLL_SLACK && ui.laid.total + shortfall <= room;
  const tooTall = ui.laid.total > Math.max(room, T.size.window_max_height);
  if (ui.laid.box.review.foldable && (scrolls || tooTall)) {
    fail("review: the folded box needs scrolling or the window does not fit the screen");
  }
  if (ui.laid.toggle) {
    const f = entryFrame(ui.laid.toggle);
    const cx = f.x + f.w / 2;
    const cy = f.y + f.h / 2;
    if (hitEntry(ui, cx, cy) !== ui.laid.toggle) {
      fail("review: the centre of the link hits another view");
    }
    state.gate = newGate(uptimeMs());
    state.answer = null;
    const down = pointer(ui, "down", cx, cy);
    const up = pointer(ui, "up", cx, cy);
    if (down !== "press" || up !== "toggle" || state.answer !== null || !state.review.open) {
      fail("review: a click on the link gave " + down + "/" + up);
    }
    if (ObjC.unwrap(ui.laid.box.scroll.documentView.string) !== exact) {
      fail("review: Show all did not open the whole command");
    }
    const g = entryFrame(ui.laid.toggle);
    pointer(ui, "down", g.x + g.w / 2, g.y + g.h / 2);
    if (pointer(ui, "up", g.x + g.w / 2, g.y + g.h / 2) !== "toggle" || state.review.open || ObjC.unwrap(ui.laid.box.scroll.documentView.string) !== folded) {
      fail("review: Show less did not fold the box");
    }
  } else if (folded !== exact) {
    fail("review: a box without a link is not the whole command");
  }
  state.review.open = was;
  relayout(ui);
}

// The review window's dry run: the event mask, the gate, the hit test, Close and Esc, and the
// same guard checks as the question.
function selfTestReview(app, ui, req) {
  checkEventMask(app);
  checkGate();
  const now = uptimeMs();
  state.startedAt = now;
  state.gate = openGate(now);
  state.mode = "review";
  ui.win.alphaValue = 0;
  tick(ui, req, now + 1);
  if (Number(ui.win.alphaValue) !== 1) {
    fail("review alpha " + Number(ui.win.alphaValue));
  }
  checkHits(ui, "review");
  const close = ui.laid.entries.filter(function (entry) {
    return entry.kind === "close";
  })[0];
  checkClicks(ui, close, "close");
  if (!state.closeRequested) {
    fail("the review's Close button");
  }
  state.closeRequested = false;
  const command = Number($.NSEventModifierFlagCommand);
  if (!closesReview(keyEvent(KEY_ESCAPE, NO_MODIFIERS)) || closesReview(keyEvent(KEY_ESCAPE, command)) || closesReview(keyEvent(KEY_RETURN, NO_MODIFIERS))) {
    fail("review keys");
  }
  checkActions(ui, req);
}

function centreOf(entry) {
  const f = entryFrame(entry);
  return { x: f.x + f.w / 2, y: f.y + f.h / 2 };
}

// What may and may not start the guard. Nothing but a press and a release on the same action
// with clicks armed runs it (toolRuns stays 0 for everything else: a press alone, a release on
// something else, a click during the arming delay, every key). With the debug field
// debug_click ("kind" or "kind:id", set by the tests only) that one real click is made and
// the self test line says what the window did.
function checkActions(ui, req) {
  const acts = ui.laid.entries.filter(function (entry) {
    return entry.act !== undefined;
  });
  if (acts.length === 0) {
    return;
  }
  state.toolRuns = 0;
  state.toolLog = [];
  const other = ui.laid.entries.filter(function (entry) {
    return entry.act === undefined;
  })[0];
  acts.forEach(function (entry) {
    const at = centreOf(entry);
    const away = centreOf(other);
    pointer(ui, "down", at.x, at.y);
    if (state.toolRuns !== 0) {
      fail("learn: a press alone ran the guard (" + entry.kind + ")");
    }
    if (pointer(ui, "up", away.x, away.y) !== "released" || state.toolRuns !== 0) {
      fail("learn: a release elsewhere ran the guard (" + entry.kind + ")");
    }
    const now = uptimeMs();
    state.gate = newGate(now);
    stepGate(state.gate, now, true);
    pointer(ui, "down", at.x, at.y);
    state.gate = openGate(now);
    if (pointer(ui, "up", at.x, at.y) !== "unarmed" || state.toolRuns !== 0) {
      fail("learn: a click during the arming delay ran the guard (" + entry.kind + ")");
    }
  });
  const command = Number($.NSEventModifierFlagCommand);
  [[KEY_ESCAPE, NO_MODIFIERS], [KEY_RETURN, NO_MODIFIERS], [KEY_RETURN, command], [KEY_DIGIT_1, Number($.NSEventModifierFlagOption)]].forEach(function (key) {
    keyAnswer(keyEvent(key[0], key[1]), ui, req.return_answer);
  });
  if (state.toolRuns !== 0) {
    fail("learn: a key ran the guard");
  }
  if (!req.debug_click) {
    return;
  }
  const want = String(req.debug_click).split(":");
  const target = acts.filter(function (entry) {
    return entry.kind === want[0] && (want.length < 2 || entry.act.id === want[1]);
  })[0];
  if (target === undefined) {
    fail("learn: no action " + req.debug_click);
  }
  const at = centreOf(target);
  state.answer = null;
  pointer(ui, "down", at.x, at.y);
  const result = pointer(ui, "up", at.x, at.y);
  const confirmed = state.toolLog.filter(function (line) {
    return line.indexOf("--ui-confirmed") >= 0;
  }).length;
  if (state.toolRuns !== 1 || confirmed !== (target.act.type === "apply" ? 1 : 0)) {
    fail("learn: one click ran the guard " + state.toolRuns + " times, " + confirmed + " confirmed");
  }
  console.log(SELF_TEST_PREFIX + JSON.stringify({ click: req.debug_click, result: result, answer: state.answer, runs: state.toolRuns, log: state.toolLog, phase: state.learn.phase, note: state.learn.note, notes: state.notes }));
  state.answer = null;
}

// Draws the built window into a PNG file (dry runs with render_png only).
function renderPng(ui, path, scale) {
  const view = ui.win.contentView;
  const bounds = view.bounds;
  const wide = Math.round(Number(bounds.size.width) * scale);
  const high = Math.round(Number(bounds.size.height) * scale);
  const rep = $.NSBitmapImageRep.alloc.initWithBitmapDataPlanesPixelsWidePixelsHighBitsPerSampleSamplesPerPixelHasAlphaIsPlanarColorSpaceNameBytesPerRowBitsPerPixel(
    $(), wide, high, BITS_PER_SAMPLE, SAMPLES_PER_PIXEL, true, false, $.NSCalibratedRGBColorSpace, 0, 0,
  );
  // The pixel size is scale times the point size, so the view is drawn at that resolution.
  rep.size = bounds.size;
  view.cacheDisplayInRectToBitmapImageRep(bounds, rep);
  const data = rep.representationUsingTypeProperties($.NSBitmapImageFileTypePNG, $());
  data.writeToFileAtomically($(path), true);
}

// One diagnostic line, numbers only: what the window itself says about being seen.
function probeLine(ui, atMs) {
  const win = ui.win;
  const f = win.frame;
  const screen = win.screen;
  const layer = win.contentView.layer;
  const occlusion = Number(win.occlusionState);
  const out = {
    at_ms: atMs,
    alpha: Number(win.alphaValue),
    content_alpha: Number(win.contentView.alphaValue),
    layer_opacity: layer.isNil() ? -1 : Number(layer.opacity),
    frame: [Number(f.origin.x), Number(f.origin.y), Number(f.size.width), Number(f.size.height)],
    screen: screen.isNil()
      ? []
      : [Number(screen.frame.origin.x), Number(screen.frame.origin.y), Number(screen.frame.size.width), Number(screen.frame.size.height)],
    occlusion_visible: (occlusion & Number($.NSWindowOcclusionStateVisible)) !== 0 ? 1 : 0,
    visible: win.visible ? 1 : 0,
    key: win.keyWindow ? 1 : 0,
    on_active_space: win.onActiveSpace ? 1 : 0,
    window_number: Number(win.windowNumber),
    clicks_armed: state.gate.clicks ? 1 : 0,
    keys_armed: state.gate.keys ? 1 : 0,
    gate_restarts: state.gate.restarts,
    alpha_fixes: state.alphaFixes,
    input_seen: state.inputSeen,
  };
  console.log(PROBE_PREFIX + JSON.stringify(out));
}

// A panel that can become key although it does not activate the application.
ObjC.registerSubclass({
  name: "ZaslonPanel",
  superclass: "NSPanel",
  methods: {
    canBecomeKeyWindow: {
      types: ["bool", []],
      implementation: function () {
        return true;
      },
    },
  },
});

// How the window asks for focus: a "+" separated list of steps, run in order.
//   regular: switch to the regular activation policy (shows a Dock icon while open)
//   legacy: activateIgnoringOtherApps; activate: activate (macOS 14 API);
//   running: NSRunningApplication activateWithOptions; regardless: orderFrontRegardless
function requestFocus(app, ui, how) {
  how.split("+").forEach(function (step) {
    if (skipped("activate")) {
      return;
    }
    if (step === "regular") {
      app.setActivationPolicy($.NSApplicationActivationPolicyRegular);
    } else if (step === "legacy") {
      app.activateIgnoringOtherApps(true);
    } else if (step === "activate") {
      app.activate;
    } else if (step === "running") {
      $.NSRunningApplication.currentApplication.activateWithOptions(NO_MODIFIERS);
    } else if (step === "regardless") {
      ui.win.orderFrontRegardless;
    }
  });
  ui.win.makeKeyAndOrderFront($());
}

function printLine(text) {
  // The hook that started this script reads stdout. Once it has ended (the host ended it, or it
  // answered at the timeout and went away) the script has no parent but launchd, and a write
  // to the closed pipe would kill it with SIGPIPE: the reminder must never die of that.
  if (Number($.getppid()) <= 1) {
    return;
  }
  const handle = $.NSFileHandle.fileHandleWithStandardOutput;
  handle.writeData($(text + "\n").dataUsingEncoding($.NSUTF8StringEncoding));
}

// The last moments: the window leaves, before the process prints its answer or exits.
function leave(ui, req, app, kind) {
  state.leaving = kind;
  // The position goes back with the window, also when the hook that made it was ended by the host.
  releaseSlot(req);
  const start = uptimeMs();
  const ms = span(T.animation.exit_ms);
  while (uptimeMs() - start < ms) {
    const now = uptimeMs();
    const p = Math.min(1, (now - start) / ms);
    ui.win.alphaValue = 1 - bezier(T.animation.exit_curve, p);
    animate(ui, now);
    $.NSRunLoop.currentRunLoop.runUntilDate($.NSDate.dateWithTimeIntervalSinceNow(FRAME_SECONDS));
  }
  ui.win.orderOut($());
}

// A reminder outlives the hook, so it gives its stacking position (a file the hook made) back
// itself. Every other state ends with the hook, which gives the position back.
function releaseSlot(req) {
  if (req.slot_file) {
    $.NSFileManager.defaultManager.removeItemAtPathError($(req.slot_file), $());
  }
}

// Reads the session's last event time written by "zaslon-popup event" (read only).
function latestEvent(path) {
  if (!path) {
    return 0;
  }
  const text = $.NSString.stringWithContentsOfFile($(path));
  if (text.isNil()) {
    return 0;
  }
  try {
    const ts = Number(JSON.parse(ObjC.unwrap(text)).ts);
    return isNaN(ts) ? 0 : ts;
  } catch (e) {
    return 0;
  }
}

// The wait is over: print the marker (once, the only line besides the answer) and turn
// into the reminder. The hook returns now and does not wait for this process.
function enterReminder(ui, req) {
  // The reminder is drawn first: the hook may be gone, and nothing that follows may stop it.
  showReminder(ui, req);
  printLine(req.timeout_marker);
}

function showReminder(ui, req) {
  const laid = layoutReminder(req, ui.colours);
  setContent(ui.win, laid, ui.colours);
  ui.laid = laid;
  ui.total = laid.total;
  ui.hovered = null;
  state.mode = "reminder";
  state.press = null;
  // Closing needs no arming, but opening does: a key typed while the reminder appears must not
  // start anything.
  state.gate = newGate(uptimeMs());
  ui.reminderStart = uptimeMs();
  ui.nextEventCheck = ui.reminderStart + EVENT_POLL_MS;
  laid.entries.forEach(function (entry) {
    entry.view.alphaValue = 1;
  });
}

function reminderDone(ui, req, now) {
  if (state.closeRequested) {
    return true;
  }
  // reminder_max_minutes 0: no time limit, the reminder stays until closed or the session moves on.
  if (req.reminder_max_minutes > 0 && now - ui.reminderStart >= req.reminder_max_minutes * SECONDS_PER_MINUTE * MS_PER_SECOND) {
    return true;
  }
  if (now >= ui.nextEventCheck) {
    ui.nextEventCheck = now + EVENT_POLL_MS;
    // Only the end of this request's own tool call, or a session level event (the turn ended),
    // ends the reminder. A call of a parallel request does not: that one still waits.
    return Math.max(latestEvent(req.event_file), latestEvent(req.call_event_file)) > req.event_since;
  }
  return false;
}

// Names of the input events the script logs and counts; everything else (application,
// system and window server events) is neither logged nor counted.
function inputNames() {
  const names = {};
  [
    ["LeftMouseDown", "left_down"],
    ["LeftMouseUp", "left_up"],
    ["LeftMouseDragged", "left_dragged"],
    ["RightMouseDown", "right_down"],
    ["RightMouseUp", "right_up"],
    ["OtherMouseDown", "other_down"],
    ["OtherMouseUp", "other_up"],
    ["MouseMoved", "moved"],
    ["ScrollWheel", "scroll"],
    ["KeyDown", "key_down"],
    ["KeyUp", "key_up"],
    ["FlagsChanged", "flags"],
  ].forEach(function (pair) {
    names[Number($["NSEventType" + pair[0]])] = pair[1];
  });
  return names;
}

// The input log of one window. Pointer moves (about 130 a second) and scrolls are only
// counted, with the first and last move position and a line whenever the answer under
// the pointer changes; they never use up the line budget, which is kept for clicks, keys
// and modifiers (and hover changes). Past the budget lines are counted as dropped and one
// "truncated" line says so. Pure: the dry run feeds it plain records.
function newInputLog(max) {
  return { max: max, lines: 0, dropped: 0, marked: false, moved: 0, scrolled: 0, firstMoved: [], lastMoved: [], hover: "none" };
}

// Returns the records to print for one input record (type, t_ms, x, y, hit, ...).
function recordInput(log, rec) {
  const out = [];
  const take = function (r) {
    if (log.lines < log.max) {
      log.lines += 1;
      out.push(r);
    } else {
      log.dropped += 1;
      if (!log.marked) {
        log.marked = true;
        out.push({ type: "truncated", t_ms: rec.t_ms });
      }
    }
  };
  if (rec.type === "moved" || rec.type === "scroll") {
    if (rec.type === "moved") {
      log.moved += 1;
      log.lastMoved = [rec.x, rec.y];
      if (log.moved === 1) {
        log.firstMoved = [rec.x, rec.y];
      }
    } else {
      log.scrolled += 1;
    }
    if (rec.hit !== log.hover) {
      log.hover = rec.hit;
      take({ type: "hover", t_ms: rec.t_ms, x: rec.x, y: rec.y, hit: rec.hit, mode: rec.mode });
    }
    return out;
  }
  take(rec);
  return out;
}

function inputSummary(log) {
  return {
    type: "summary",
    moved_count: log.moved,
    scroll_count: log.scrolled,
    first_moved: log.firstMoved,
    last_moved: log.lastMoved,
    lines: log.lines,
    dropped: log.dropped,
  };
}

// Prints the summary line once, before the window ends (debug_events only).
function endInputLog(req) {
  if (req.debug_events && state.inputLog !== null && !state.inputLog.ended) {
    state.inputLog.ended = true;
    console.log(INPUT_PREFIX + JSON.stringify(inputSummary(state.inputLog)));
  }
}

// One received mouse or key event: counted always, recorded with debug_events. Numbers
// and fixed names only; no characters of a key press, only its key code.
function logInput(ui, req, event, name, result, now) {
  state.inputSeen += 1;
  if (!req.debug_events || state.inputLog === null) {
    return;
  }
  const mouse = name.indexOf("key") < 0 && name !== "flags";
  const p = mouse ? event.locationInWindow : null;
  const hit = p === null ? null : hitEntry(ui, Number(p.x), Number(p.y));
  const rec = {
    t_ms: now - state.startedAt,
    type: name,
    x: p === null ? -1 : Math.round(Number(p.x)),
    y: p === null ? -1 : Math.round(Number(p.y)),
    ours: Number(event.windowNumber) === Number(ui.win.windowNumber) ? 1 : 0,
    hit: hit === null ? "none" : hit.kind,
    result: result,
    mode: state.mode,
    clicks_armed: state.gate.clicks ? 1 : 0,
    keys_armed: state.gate.keys ? 1 : 0,
    key: ui.win.keyWindow ? 1 : 0,
    key_code: mouse ? -1 : Number(event.keyCode),
    modifiers: Number(event.modifierFlags),
  };
  recordInput(state.inputLog, rec).forEach(function (r) {
    console.log(INPUT_PREFIX + JSON.stringify(r));
  });
}

// One event from the loop: keys, clicks on answers, everything else to AppKit. Returns
// what happened (for the input log).
function handleEvent(app, ui, req, event, kinds) {
  const type = Number(event.type);
  if (type === kinds.keyDown) {
    if (state.mode === "review") {
      if (closesReview(event)) {
        state.closeRequested = true;
        return "close";
      }
      return "ignored";
    }
    if (state.mode === "reminder") {
      return reminderKey(ui, req, event);
    }
    // Keys typed before the key gate is open are dropped, not delivered. The button the key
    // was meant for pulses, so it is clear the key was seen and ignored.
    if (!state.gate.keys) {
      const early = keyAnswer(event, ui, req.return_answer);
      ui.laid.entries.forEach(function (entry) {
        if (early !== null && entry.index === early) {
          nudge(entry);
        }
      });
      return "unarmed";
    }
    const key = keyAnswer(event, ui, req.return_answer);
    if (key !== null) {
      state.answer = key;
      return "answer";
    }
    app.sendEvent(event);
    return "passed";
  }
  const ours = Number(event.windowNumber) === Number(ui.win.windowNumber);
  const which = type === kinds.down ? "down" : type === kinds.up ? "up" : type === kinds.dragged ? "drag" : "";
  if (ours && which !== "") {
    const p = event.locationInWindow;
    const result = pointer(ui, which, Number(p.x), Number(p.y));
    if (result === "press" && !ui.win.keyWindow) {
      // The click counts, and the window takes the keys from now on.
      ui.win.makeKeyWindow;
    }
    if (result !== "") {
      return result;
    }
  }
  app.sendEvent(event);
  return "passed";
}

function run(argv) {
  const req = JSON.parse(argv[0]);
  T = req.tokens;
  dryRun = Boolean(req.dry_run);
  debug.skip = Array.isArray(req.debug_skip) ? req.debug_skip.map(String) : [];
  debug.screenHeight = Number(req.debug_screen_height) > 0 ? Number(req.debug_screen_height) : 0;
  if (req.debug_state === "expanded" && req.review) {
    state.review.open = true;
  }
  const autoCloseMs = Number(req.auto_close_ms) > 0 ? Number(req.auto_close_ms) : 0;
  const app = $.NSApplication.sharedApplication;
  app.setActivationPolicy($.NSApplicationActivationPolicyAccessory);
  // The system "reduce motion" setting turns every animation into an instant change.
  reduced = $.NSWorkspace.sharedWorkspace.accessibilityDisplayShouldReduceMotion;
  const review = req.kind === "review";
  state.run = req.learn_run || null;
  state.mode = review ? "review" : "ask";
  const ui = review ? buildReview(req) : buildFitting(req);
  ui.hovered = null;
  ui.rest = null;
  ui.risen = false;
  if (req.dry_run) {
    if (review) {
      selfTestReview(app, ui, req);
    } else {
      selfTest(app, ui, req);
    }
    if (req.debug_state === "reminder" && !review) {
      showReminder(ui, req);
      state.gate = openGate(uptimeMs());
      tick(ui, req, uptimeMs());
    }
    if (req.render_png) {
      renderPng(ui, req.render_png, Number(req.render_scale) > 0 ? Number(req.render_scale) : 1);
    }
    return DRY;
  }
  ui.rest = place(ui, req);
  // Fully opaque from the first frame; the entrance only moves the window.
  ui.win.alphaValue = 1;
  state.startedAt = uptimeMs();
  state.gate = newGate(state.startedAt);
  if (!req.headless) {
    requestFocus(app, ui, req.debug_focus || DEFAULT_FOCUS);
  }
  // The window exists and the window server answered: tell the hook, which gives up on a
  // script that never gets here (no display after wake, a login screen) after a short wait.
  printLine(req.started_marker);
  const names = inputNames();
  state.inputLog = newInputLog(Number(req.input_log_max) > 0 ? Number(req.input_log_max) : 0);
  const kinds = {
    keyDown: Number($.NSEventTypeKeyDown),
    down: Number($.NSEventTypeLeftMouseDown),
    up: Number($.NSEventTypeLeftMouseUp),
    dragged: Number($.NSEventTypeLeftMouseDragged),
  };
  let reported = false;
  let retried = false;
  const probes = Array.isArray(req.probe_ms) ? req.probe_ms.map(Number) : [];
  let probed = 0;
  let nextCallCheck = 0;
  while (state.answer === null) {
    const busy = animating(ui, uptimeMs());
    const event = nextEvent(app, busy ? FRAME_SECONDS : POLL_SECONDS);
    const now = uptimeMs();
    const isKey = Boolean(ui.win.keyWindow);
    stepGate(state.gate, now, isKey);
    if (state.mode === "ask" || state.mode === "review") {
      if (!isKey && !retried && !req.headless && now - state.startedAt >= POLL_SECONDS * 2 * MS_PER_SECOND) {
        // The window server may only take the key request once the loop has run.
        retried = true;
        ui.win.makeKeyWindow;
      }
    }
    if (!event.isNil()) {
      const name = names[Number(event.type)];
      const result = handleEvent(app, ui, req, event, kinds);
      if (name !== undefined) {
        logInput(ui, req, event, name, result, now);
      }
      if (state.answer !== null) {
        continue;
      }
    }
    tick(ui, req, now);
    if (!reported && now - state.startedAt >= SHOWN_LOG_MS) {
      // One line on stderr, kept in last-run.json: did the window really appear,
      // is it key, is it on the Space the person is looking at?
      reported = true;
      console.log(
        "zaslon-popup: shown visible=" + (ui.win.visible ? 1 : 0) +
          " key=" + (ui.win.keyWindow ? 1 : 0) +
          " on_active_space=" + (ui.win.onActiveSpace ? 1 : 0),
      );
    }
    if (probed < probes.length && now - state.startedAt >= probes[probed]) {
      probed += 1;
      probeLine(ui, now - state.startedAt);
    }
    if (reported && !ui.win.visible && !req.headless) {
      endInputLog(req);
      if (state.mode === "reminder") {
        releaseSlot(req);
        return $.exit(0);
      }
      return CANCEL;
    }
    if (state.mode === "ask" && now >= nextCallCheck) {
      nextCallCheck = now + EVENT_POLL_MS;
      // The tool call of this request ran (the person answered in the host first), or the turn
      // ended (a denied call): the window has no question left, so it closes without an answer.
      // A call that still waits writes no event, so its window stays up until the wait is over
      // and turns into the reminder.
      if (Math.max(latestEvent(req.event_file), latestEvent(req.call_event_file)) > req.event_since) {
        endInputLog(req);
        leave(ui, req, app, "deny");
        return CANCEL;
      }
    }
    if (state.mode === "review") {
      if (state.closeRequested || now - state.startedAt >= req.review_max_minutes * SECONDS_PER_MINUTE * MS_PER_SECOND || (autoCloseMs > 0 && now - state.startedAt >= autoCloseMs)) {
        endInputLog(req);
        leave(ui, req, app, "deny");
        return CLOSED;
      }
      continue;
    }
    if (state.mode === "reminder") {
      if (reminderDone(ui, req, now) || (autoCloseMs > 0 && now - state.startedAt >= autoCloseMs)) {
        endInputLog(req);
        releaseSlot(req);
        leave(ui, req, app, "deny");
        $.exit(0);
      }
      continue;
    }
    if (autoCloseMs > 0 && now - state.startedAt >= autoCloseMs) {
      console.log(
        "zaslon-popup: auto close visible=" + (ui.win.visible ? 1 : 0) +
          " key=" + (ui.win.keyWindow ? 1 : 0) +
          " active=" + (app.active ? 1 : 0),
      );
      endInputLog(req);
      ui.win.orderOut($());
      return CANCEL;
    }
    if (now - state.startedAt >= req.wait_seconds * MS_PER_SECOND) {
      if (!req.reminder) {
        // No reminder: tell the hook the wait is over and close.
        printLine(req.timeout_marker);
        endInputLog(req);
        leave(ui, req, app, "deny");
        $.exit(0);
      }
      enterReminder(ui, req);
    }
  }
  endInputLog(req);
  const answered = req.buttons[state.answer];
  leave(ui, req, app, answered && answered.kind === "deny" ? "deny" : "allow");
  return String(state.answer);
}
