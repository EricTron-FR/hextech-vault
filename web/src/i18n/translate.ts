// The app is written in French. In English, each text is looked up as it is about to be shown
// (see jsx-runtime.ts): whole texts and pieces of sentences in en.ts, numbers kept as they are.
// A text that is not found stays in French.

const NUMBER = /\d+/g;

/** One text in the other language, or itself when the dictionary does not know it. */
export function translate(text: string, dict: Record<string, string>, rules: [RegExp, string][]): string {
  const m = /^(\s*)([\s\S]*?)(\s*)$/.exec(text);
  if (!m || m[2].length < 2 || !/[A-Za-zÀ-ÿ]/.test(m[2])) return text;
  const core = m[2];
  let out = dict[core];
  if (out === undefined) {
    const numbers = core.match(NUMBER);
    if (numbers) {
      const shaped = dict[core.replace(NUMBER, "#")];
      if (shaped !== undefined) {
        let i = 0;
        out = shaped.replace(/#/g, () => numbers[i++] ?? "");
      }
    }
  }
  if (out === undefined) {
    for (const [pattern, to] of rules) {
      if (pattern.test(core)) {
        out = core.replace(pattern, to);
        break;
      }
    }
  }
  return out === undefined ? text : m[1] + out + m[3];
}
