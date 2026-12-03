import type { Category, Rule, RuleKind, RuleStack } from "./types";

/** Rough token estimate (≈ 4 characters per token for English/code). */
export const tokens = (s: string): number => Math.ceil(s.length / 4);

/** FNV-1a 32-bit, hex. Enough to notice that a generated file was changed. */
export function hash(s: string): string {
  let h = 0x811c9dc5;
  for (let i = 0; i < s.length; i++) {
    h ^= s.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }
  return (h >>> 0).toString(16).padStart(8, "0");
}

export function deepEqual(a: unknown, b: unknown): boolean {
  if (a === b) return true;
  if (typeof a !== typeof b || a === null || b === null || typeof a !== "object") return false;
  if (Array.isArray(a) !== Array.isArray(b)) return false;
  const ka = Object.keys(a as object);
  const kb = Object.keys(b as object);
  if (ka.length !== kb.length) return false;
  return ka.every((k) => deepEqual((a as any)[k], (b as any)[k]));
}

export const normalizeNewlines = (s: string) => s.replace(/\r\n/g, "\n");

// ───────────── Importing a company standards document ─────────────

const FILLERS: RegExp[] = [
  /^(please|kindly)\s+/i,
  /^(you|we|developers?|the developer|engineers?|teams?)\s+(should|must|shall|have to|need to|are required to)\s+(always\s+)?/i,
  /^it is (important|recommended|required|mandatory|essential) (that|to)\s+(you\s+)?/i,
  /^(make sure|ensure|be sure)\s+(that|to)\s+(you\s+)?/i,
  /^(always\s+)?remember to\s+/i,
  /^(note|important|rule|kural|not)\s*[:\-–]\s*/i,
  /^(lütfen|dikkat:?)\s+/i,
  /^(geliştiriciler|yazılımcılar|ekip)\s+/i,
];

/** Turns a sentence from a guideline document into a short, imperative instruction. */
export function compress(raw: string): string {
  let s = raw
    .replace(/^\s*(?:[-*+•▪◦]|\d+[.)]|[a-z][.)])\s+/i, "")
    .replace(/\*\*|__/g, "")
    .replace(/\s+/g, " ")
    .trim();
  for (let i = 0; i < 3; i++) for (const f of FILLERS) s = s.replace(f, "");
  s = s.replace(/\s*\((e\.g\.|for example|örneğin)[^)]*\)/gi, (m) => (m.length > 60 ? "" : m));
  s = s.replace(/[.;]+$/, "").trim();
  if (s) s = s.charAt(0).toUpperCase() + s.slice(1);
  return s ? `${s}.` : "";
}

const STACK_HINTS: [RuleStack, RegExp][] = [
  ["java", /\b(java|spring|jpa|hibernate|maven|gradle|lombok|junit|mockito|jakarta|bean|beans|entity|entities|controller|repository|jdbc|slf4j|bigdecimal|records?)\b|@(service|component|controller|restcontroller|transactional|autowired|entity|repository|value|configuration)\b/i],
  ["react", /\b(react|jsx|tsx|component|components|hook|hooks|use(state|effect|memo|callback|ref|context)|props|redux|next\.?js|testing library)\b/i],
  ["typescript", /\b(typescript|tsconfig|any\b|interface|enum|generics?|type guard|non-null|strict mode)\b|\bts\b/i],
  ["javascript", /\b(javascript|node\.?js|npm|commonjs|es6|es modules?|jsdoc|\bvar\b)\b/i],
];

const MECHANICAL = /\b(indent\w*|tabs?\b|spaces\b|line length|max(imum)? line|characters per line|semicolons?|quotes?|trailing (comma|whitespace)s?|camel ?case|pascal ?case|snake ?case|kebab ?case|naming conventions?|unused (imports?|variables?|parameters?)|import order|wildcard imports?|star imports?|formatt?(ed|ing)|prettier|spotless|curly braces?|blank lines?|whitespace|girinti|boşluk|noktalı virgül|tırnak|isimlendirme|kullanılmayan|satır uzunluğu)\b/i;

const CATEGORY_HINTS: [Category, RegExp][] = [
  ["security", /\b(secur\w*|secret|password|token|credential|injection|xss|csrf|sanitiz\w*|encrypt\w*|güvenlik|şifre|parola)\b/i],
  ["testing", /\b(tests?|testing|junit|jest|vitest|mockito|coverage|assert\w*)\b/i],
  ["errors", /\b(exception|error|catch|throw|null|optional|hata|istisna)\b/i],
  ["api", /\b(rest|endpoint|http|status code|dto|api)\b/i],
  ["architecture", /\b(layer|service|repository|controller|module|package|architecture|dependency|katman|mimari)\b/i],
  ["ui", /\b(ui|component|accessib\w*|a11y|css|style)\b/i],
];

const STRONG = /\b(never|must|always|forbidden|prohibited|mandatory|do not|don't|asla|kesinlikle|zorunlu|yasak|mutlaka)\b/i;

export function classify(text: string, headingHint = ""): Pick<Rule, "stack" | "kind" | "priority" | "category"> {
  const hay = `${headingHint} ${text}`;
  let stack: RuleStack = "general";
  // Text wins over heading: check text first, then the heading.
  for (const src of [text, headingHint]) {
    const hit = STACK_HINTS.find(([, re]) => re.test(src));
    if (hit) {
      stack = hit[0];
      break;
    }
  }
  const kind: RuleKind = MECHANICAL.test(text) ? "mechanical" : "design";
  const category = CATEGORY_HINTS.find(([, re]) => re.test(hay))?.[0] ?? "quality";
  const priority: 1 | 2 | 3 = category === "security" || STRONG.test(text) ? 3 : 2;
  return { stack, kind, priority, category };
}

const words = (s: string) =>
  new Set(
    s
      .toLowerCase()
      .replace(/[^\p{L}\p{N}@ ]+/gu, " ")
      .split(/\s+/)
      .filter((w) => w.length > 2)
  );

/** Jaccard similarity of word sets, 0..1. */
export function similarity(a: string, b: string): number {
  const A = words(a);
  const B = words(b);
  if (!A.size || !B.size) return 0;
  let inter = 0;
  for (const w of A) if (B.has(w)) inter++;
  return inter / (A.size + B.size - inter);
}

export interface ImportedRule {
  rule: Rule;
  duplicateOf?: string;
  source: string;
}

/**
 * Splits a guideline document (Markdown, plain text, a wiki page pasted as text) into rules,
 * rewrites them as short instructions, classifies them and flags duplicates.
 */
export function importDocument(doc: string, existing: Rule[]): ImportedRule[] {
  const out: ImportedRule[] = [];
  let heading = "";
  let inFence = false;
  const lines = normalizeNewlines(doc).split("\n");
  const chunks: { text: string; heading: string }[] = [];
  let para: string[] = [];
  const flush = () => {
    if (para.length) chunks.push({ text: para.join(" "), heading });
    para = [];
  };
  for (const line of lines) {
    if (/^\s*(```|~~~)/.test(line)) {
      inFence = !inFence;
      flush();
      continue;
    }
    if (inFence) continue;
    const h = /^\s*#{1,6}\s+(.*)$/.exec(line) || /^\s*(.+?)\s*:\s*$/.exec(line);
    if (h && line.trim().length < 80 && !/^\s*[-*+•]/.test(line)) {
      flush();
      heading = h[1];
      continue;
    }
    if (/^\s*(?:[-*+•▪◦]|\d+[.)])\s+/.test(line)) {
      flush();
      para = [line];
      continue;
    }
    if (!line.trim()) {
      flush();
      continue;
    }
    if (/^\s*\|/.test(line)) continue; // tables
    // An unindented line after a list item starts a new paragraph.
    if (para.length && /^\s*(?:[-*+•▪◦]|\d+[.)])\s+/.test(para[0]) && !/^\s/.test(line)) flush();
    para.push(line.trim());
  }
  flush();

  for (const { text, heading: hd } of chunks) {
    // Long paragraphs: split into sentences.
    const parts = text.length > 220 ? text.split(/(?<=[.!?])\s+(?=[A-ZÇĞİÖŞÜ])/) : [text];
    for (const part of parts) {
      const t = compress(part);
      if (t.length < 12 || t.split(" ").length < 3) continue;
      const c = classify(t, hd);
      const id = `custom.${hash(t)}`;
      if (out.some((o) => o.rule.id === id)) continue;
      const dup =
        existing.find((e) => similarity(e.text, t) >= 0.55) ??
        out.find((o) => similarity(o.rule.text, t) >= 0.55)?.rule;
      out.push({
        rule: { id, text: t, custom: true, defaultOn: true, ...c },
        duplicateOf: dup?.id,
        source: part.trim(),
      });
    }
  }
  return out;
}
