// Same as jsx-runtime.ts, for the development server.
import * as React from "react/jsx-dev-runtime";
import { tr, uiLang } from "./index";

export type { JSX } from "react/jsx-runtime";
export const Fragment = React.Fragment;

const SPOKEN = ["placeholder", "title", "aria-label", "alt"];

export const jsxDEV: typeof React.jsxDEV = (type, props, ...rest) => {
  let out = props as Record<string, unknown>;
  if (uiLang !== "fr" && out) {
    out = { ...out };
    const c = out.children;
    if (typeof c === "string") out.children = tr(c);
    else if (Array.isArray(c)) out.children = c.map((x) => (typeof x === "string" ? tr(x) : x));
    for (const name of SPOKEN) if (typeof out[name] === "string") out[name] = tr(out[name] as string);
  }
  return React.jsxDEV(type, out as never, ...rest);
};
