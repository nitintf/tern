import type { ReactNode } from 'react';
import { Button, Heading as EmailHeading, Link, Section, Text } from 'react-email';

import { color, mono } from './theme';

export function Heading({ children }: { children: ReactNode }) {
  return (
    <EmailHeading
      as="h1"
      className="tn-ink"
      style={{ margin: '0 0 12px', fontSize: '26px', lineHeight: '32px', fontWeight: 400, letterSpacing: '-0.52px', color: color.ink }}
    >
      {children}
    </EmailHeading>
  );
}

export function Paragraph({ children, muted }: { children: ReactNode; muted?: boolean }) {
  return (
    <Text
      className={muted ? 'tn-muted' : 'tn-ink'}
      style={{
        margin: '0 0 16px',
        fontSize: muted ? '14px' : '16px',
        lineHeight: muted ? '21px' : '24px',
        color: muted ? color.muted : color.ink,
      }}
    >
      {children}
    </Text>
  );
}

/** The one action: a square coral button with an uppercase label. */
export function Action({ href, label }: { href: string; label: string }) {
  return (
    <Section style={{ margin: '8px 0 16px' }}>
      <Button
        href={href}
        style={{
          backgroundColor: color.coral,
          color: color.ink,
          padding: '16px 28px',
          fontSize: '14px',
          lineHeight: '20px',
          textTransform: 'uppercase',
          textDecoration: 'none',
          display: 'inline-block',
        }}
      >
        {label}
      </Button>
    </Section>
  );
}

/** The raw link under the button, for clients that block buttons. */
export function FallbackLink({ href }: { href: string }) {
  return (
    <Text data-skip-in-text className="tn-muted" style={{ margin: '0 0 20px', fontSize: '13px', lineHeight: '20px', color: color.muted }}>
      Or open this link:{' '}
      <Link href={href} className="tn-link" style={{ color: color.ink, wordBreak: 'break-all', textDecoration: 'underline' }}>
        {href}
      </Link>
    </Text>
  );
}

/** A one-time code, large and spaced, to type on another device. */
export function Code({ code }: { code: string }) {
  return (
    <Text
      className="tn-code"
      style={{
        margin: '0 0 8px',
        padding: '16px 0 16px 0.3em',
        backgroundColor: color.page,
        border: `1px solid ${color.line}`,
        color: color.ink,
        fontFamily: mono,
        fontSize: '30px',
        lineHeight: '36px',
        letterSpacing: '0.3em',
        textAlign: 'center',
      }}
    >
      {code}
    </Text>
  );
}
