// Tern's design tokens for email. Email clients need literal colours
// inline, so these are the only hex values in the package.
export const color = {
  page: '#efeeea', // canvas
  card: '#ffffff',
  line: '#cbcbc8', // hairline
  ink: '#0d110f',
  muted: '#515351',
  faint: '#8a8c8a',
  coral: '#e8553a',
  graphite: '#171a1c',
  onGraphite: '#ffffff',
};

export const font = "'Host Grotesk', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif";

export const mono = "'IBM Plex Mono', 'SFMono-Regular', Menlo, Consolas, monospace";

// Clients that honour prefers-color-scheme (Apple Mail, iOS Mail) get a
// dark version; Gmail ignores it and darkens the light one on its own.
export const css = `
:root { color-scheme: light dark; supported-color-schemes: light dark; }
@media only screen and (max-width: 480px) {
  .tn-card > tbody > tr > td { padding: 24px 20px 8px !important; }
}
@media (prefers-color-scheme: dark) {
  .tn-page { background-color: #0d110f !important; }
  .tn-card { background-color: #171a1c !important; border-color: #383e40 !important; }
  .tn-ink { color: #ffffff !important; }
  .tn-muted { color: #b3babc !important; }
  .tn-faint { color: #8f989b !important; }
  .tn-link { color: #ffffff !important; }
  .tn-code { background-color: #212628 !important; border-color: #383e40 !important; color: #ffffff !important; }
}
`;
