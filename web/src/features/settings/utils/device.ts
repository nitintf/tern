// A rough "Chrome on macOS" from a User-Agent string, for the sessions
// list. It only has to tell a user's own devices apart, so a handful of
// patterns is enough; anything else shows as unknown.

const BROWSERS: [RegExp, string][] = [
  [/Edg\//, "Edge"],
  [/OPR\/|Opera/, "Opera"],
  [/Firefox\//, "Firefox"],
  [/Chrome\//, "Chrome"],
  [/Safari\//, "Safari"],
  [/curl\//, "curl"],
];

const SYSTEMS: [RegExp, string][] = [
  [/iPhone|iPad/, "iOS"],
  [/Android/, "Android"],
  [/Mac OS X|Macintosh/, "macOS"],
  [/Windows/, "Windows"],
  [/CrOS/, "ChromeOS"],
  [/Linux/, "Linux"],
];

const match = (ua: string, list: [RegExp, string][]) => list.find(([re]) => re.test(ua))?.[1];

/** { browser, os }, either undefined when not recognised. */
export function describeDevice(userAgent: string) {
  return { browser: match(userAgent, BROWSERS), os: match(userAgent, SYSTEMS) };
}
