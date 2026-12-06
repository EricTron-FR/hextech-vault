// The JSX runtime of the app: React's own, with the texts put in the chosen language on their way
// to the screen. Text children and the attributes a person reads or hears are translated; the
// rest goes through untouched. In French nothing is looked at.
import * as React from "react/jsx-runtime";
import { tr, uiLang } from "./index";

export type { JSX } from "react/jsx-runtime";
export const Fragment = React.Fragment;

const SPOKEN = ["placeholder", "title", "aria-label", "alt"];

function told(props: Record<string, unknown> | null): Record<string, unknown> | null {
  if (uiLang === "fr" || !props) return props;
  let out = props;
  const set = (name: string, value: unknown) => {
    if (out === props) out = { ...props };
    out[name] = value;
  };
  const c = props.children;
  if (typeof c === "string") set("children", tr(c));
  else if (Array.isArray(c) && c.some((x) => typeof x === "string")) set("children", c.map((x) => (typeof x === "string" ? tr(x) : x)));
  for (const name of SPOKEN) if (typeof props[name] === "string") set(name, tr(props[name] as string));
  return out;
}

type Make = typeof React.jsx;
export const jsx: Make = (type, props, key) => React.jsx(type, told(props as never) as never, key);
export const jsxs: Make = (type, props, key) => React.jsxs(type, told(props as never) as never, key);
